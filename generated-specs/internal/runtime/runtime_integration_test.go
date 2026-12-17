//go:build integration

// Runtime integration tests (docs/RUNTIME-KERNEL.md, IT1-IT7) against PostgreSQL and RabbitMQ.
// Requires DATABASE_URL and AMQP_URL. Run with: go test -tags integration ./internal/runtime/...
package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

const (
	command = "process_orquestacion_de_saga_idempotente_con_goroutines_en_go122_y_chi"
	event   = "ProcessOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiCompleted"
)

var exporter = tracetest.NewInMemoryExporter()

func init() {
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter)))
}

type env struct {
	ctx    context.Context
	pool   *pgxpool.Pool
	broker Broker
	schema string
	topo   Topology
}

func uid() string { return strings.ReplaceAll(uuid.NewString(), "-", "")[:12] }

// setup connects to PostgreSQL and the selected broker (GHK_BROKER: rabbitmq with AMQP_URL, pubsub with
// PUBSUB_PROJECT_ID [+ PUBSUB_EMULATOR_HOST], servicebus).
func setup(t *testing.T) *env {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" || !BrokerConfigured() {
		t.Fatal("integration tests need DATABASE_URL and the broker variables (see docs/RUNTIME-KERNEL.md)")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	must(t, err)
	broker, err := ConnectBroker(ctx)
	must(t, err)
	e := &env{ctx: ctx, pool: pool, broker: broker, schema: "it_" + uid()}
	// Brokers with fixed entities (Service Bus emulator) share one topology, emptied before each test.
	if broker.DynamicTopology() {
		e.topo = TopologyFor("it-" + uid())
	} else {
		e.topo = TopologyFor("it")
	}
	must(t, Migrate(ctx, pool, e.schema))
	must(t, broker.Declare(ctx, e.topo))
	if !broker.DynamicTopology() {
		e.receive(t, e.topo.Queue, 0)
		e.receive(t, e.topo.DLQ, 0)
	}
	exporter.Reset()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+e.schema+" CASCADE")
		_ = broker.Close()
		pool.Close()
	})
	return e
}

// receive acknowledges messages until expected arrived and the source stays quiet for 500 ms (10 s at most).
func (e *env) receive(t *testing.T, source string, expected int) []BrokerMessage {
	t.Helper()
	sub, err := e.broker.Subscribe(e.ctx, source, e.topo)
	must(t, err)
	defer sub.Close()
	var out []BrokerMessage
	deadline := time.Now().Add(10 * time.Second)
	quietSince := time.Now()
	for time.Now().Before(deadline) && (len(out) < expected || time.Since(quietSince) < 500*time.Millisecond) {
		d, err := sub.Poll(e.ctx)
		must(t, err)
		if d == nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		out = append(out, d.Message)
		must(t, d.Ack(e.ctx))
		quietSince = time.Now()
	}
	return out
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (e *env) count(t *testing.T, table, where string, args ...any) int {
	t.Helper()
	var n int
	must(t, e.pool.QueryRow(e.ctx, fmt.Sprintf("SELECT count(*) FROM %s.%s WHERE %s", e.schema, table, where), args...).Scan(&n))
	return n
}

func (e *env) service(t *testing.T) *CommandService {
	svc, err := NewCommandService(e.pool, e.schema)
	must(t, err)
	return svc
}


func TestIT1AtomicWriteAndRollback(t *testing.T) {
	e := setup(t)
	svc := e.service(t)
	res, err := svc.Handle(e.ctx, CommandRequest{TenantID: "t1", AggregateID: "agg-1", Command: command})
	must(t, err)
	if res.Status != "created" || res.EventType != event || res.Version != 1 {
		t.Fatalf("unexpected result %+v", res)
	}
	if snap, _ := svc.Load(e.ctx, "t1", "agg-1"); snap == nil || snap.Version != 1 {
		t.Fatalf("aggregate not persisted: %+v", snap)
	}
	if n := e.count(t, "ghk_outbox", "aggregate_id = $1", "agg-1"); n != 1 {
		t.Fatalf("outbox rows = %d", n)
	}
	_, err = svc.Handle(e.ctx, CommandRequest{TenantID: "t1", AggregateID: "agg-2", Command: "no_such_command", IdempotencyKey: "k-fail"})
	if err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("expected unknown command error, got %v", err)
	}
	if snap, _ := svc.Load(e.ctx, "t1", "agg-2"); snap != nil {
		t.Fatal("aggregate persisted despite domain error")
	}
	if e.count(t, "ghk_outbox", "aggregate_id = $1", "agg-2") != 0 || e.count(t, "ghk_idempotency", "key = $1", "k-fail") != 0 {
		t.Fatal("rollback incomplete")
	}
}

func TestIT2ConcurrentIdempotentRequests(t *testing.T) {
	e := setup(t)
	svc := e.service(t)
	results := make([]CommandResult, 5)
	var wg sync.WaitGroup
	errs := make(chan error, 5)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r, err := svc.Handle(e.ctx, CommandRequest{TenantID: "t1", AggregateID: "agg-1", Command: command, IdempotencyKey: "key-1"})
			results[i] = r
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		must(t, err)
	}
	if n := e.count(t, "ghk_outbox", "true"); n != 1 {
		t.Fatalf("outbox rows = %d, want 1", n)
	}
	created := 0
	for _, r := range results {
		if r.Status == "created" {
			created++
		}
		if r.EventType != event || r.Version != 1 {
			t.Fatalf("divergent response %+v", r)
		}
	}
	if created != 1 {
		t.Fatalf("created = %d, want 1", created)
	}
}

// TestIT2bSameKeyWithAnotherBodyIsRefused (3.8.0 PD-02): a key replays only its own body.
func TestIT2bSameKeyWithAnotherBodyIsRefused(t *testing.T) {
	e := setup(t)
	svc := e.service(t)
	send := func(body string) CommandResult {
		r, err := svc.Handle(e.ctx, CommandRequest{TenantID: "t1", AggregateID: "agg-r", Command: command, Payload: map[string]any{"ghk_probe": body}, IdempotencyKey: "key-r"})
		must(t, err)
		return r
	}
	send("first body")
	if r := send("first body"); r.Status != "replayed" {
		t.Fatalf("same body: %+v, want replayed", r)
	}
	if r := send("another body"); r.Status != "key-reused" {
		t.Fatalf("another body: %+v, want key-reused", r)
	}
	if n := e.count(t, "ghk_outbox", "aggregate_id = $1", "agg-r"); n != 1 {
		t.Fatalf("outbox rows = %d, want 1", n)
	}
}

func TestIT3ConcurrentRelaysPublishExactlyOnce(t *testing.T) {
	e := setup(t)
	svc := e.service(t)
	for i := 0; i < 20; i++ {
		_, err := svc.Handle(e.ctx, CommandRequest{TenantID: "t1", AggregateID: fmt.Sprintf("agg-%d", i), Command: command})
		must(t, err)
	}
	totals := make([]int, 2)
	var wg sync.WaitGroup
	for i, worker := range []string{"relay-a", "relay-b"} {
		wg.Add(1)
		go func(i int, worker string) {
			defer wg.Done()
			publisher, err := e.broker.Publisher(e.ctx, e.topo.Exchange)
			if err != nil {
				t.Error(err)
				return
			}
			defer publisher.Close()
			relay, err := NewOutboxRelay(e.pool, publisher, e.schema)
			if err != nil {
				t.Error(err)
				return
			}
			for {
				n, err := relay.PublishBatch(e.ctx, worker, 3)
				if err != nil {
					t.Error(err)
					return
				}
				if n == 0 {
					return
				}
				totals[i] += n
			}
		}(i, worker)
	}
	wg.Wait()
	if totals[0]+totals[1] != 20 {
		t.Fatalf("published %v, want 20 in total", totals)
	}
	if n := e.count(t, "ghk_outbox", "published_at IS NULL"); n != 0 {
		t.Fatalf("%d rows unpublished", n)
	}
	received := e.receive(t, e.topo.Queue, 20)
	ids := map[string]bool{}
	for _, m := range received {
		ids[m.MessageID] = true
	}
	if len(received) != 20 || len(ids) != 20 {
		t.Fatalf("received %d messages, %d unique, want 20", len(received), len(ids))
	}
}

func TestIT4TenantIsolation(t *testing.T) {
	e := setup(t)
	svc := e.service(t)
	_, err := svc.Handle(e.ctx, CommandRequest{TenantID: "tenant-a", AggregateID: "shared-id", Command: command})
	must(t, err)
	if snap, _ := svc.Load(e.ctx, "tenant-b", "shared-id"); snap != nil {
		t.Fatal("tenant-b can read tenant-a's aggregate")
	}
	_, err = svc.Handle(e.ctx, CommandRequest{TenantID: "tenant-b", AggregateID: "shared-id", Command: command})
	must(t, err)
	a, _ := svc.Load(e.ctx, "tenant-a", "shared-id")
	b, _ := svc.Load(e.ctx, "tenant-b", "shared-id")
	if a == nil || b == nil || a.Version != 1 || b.Version != 1 {
		t.Fatalf("tenant aggregates not isolated: a=%+v b=%+v", a, b)
	}
	if n := e.count(t, "ghk_outbox", "tenant_id = $1", "tenant-a"); n != 1 {
		t.Fatalf("tenant-a outbox rows = %d", n)
	}
}

func TestIT5SagaCompensatesInReverseOrder(t *testing.T) {
	e := setup(t)
	saga, err := NewSagaOrchestrator(e.pool, e.schema)
	must(t, err)
	var log []string
	step := func(name string, fail bool) SagaStep {
		return SagaStep{
			Name: name,
			Action: func(context.Context) error {
				if fail {
					return errors.New(name + " failed")
				}
				log = append(log, "do:"+name)
				return nil
			},
			Compensate: func(context.Context) error { log = append(log, "undo:"+name); return nil },
		}
	}
	status, err := saga.Run(e.ctx, "saga-1", "t1", []SagaStep{step("reserve", false), step("charge", false), step("ship", true)})
	must(t, err)
	if status != "COMPENSATED" || !reflect.DeepEqual(log, []string{"do:reserve", "do:charge", "undo:charge", "undo:reserve"}) {
		t.Fatalf("status=%s log=%v", status, log)
	}
	persisted, completed, err := saga.Status(e.ctx, "saga-1")
	must(t, err)
	if persisted != "COMPENSATED" || len(completed) != 0 {
		t.Fatalf("persisted %s %v", persisted, completed)
	}
	if status, err := saga.Run(e.ctx, "saga-2", "t1", []SagaStep{step("reserve", false), step("charge", false)}); err != nil || status != "COMPLETED" {
		t.Fatalf("status=%s err=%v", status, err)
	}
}

func TestIT6InboxDeduplicatesAndDeadLetters(t *testing.T) {
	e := setup(t)
	publisher, err := e.broker.Publisher(e.ctx, e.topo.Exchange)
	must(t, err)
	sub, err := e.broker.Subscribe(e.ctx, e.topo.Queue, e.topo)
	must(t, err)
	var handled []string
	consumer, err := NewInboxConsumer(e.pool, sub, "it-consumer", func(_ context.Context, event map[string]any, meta Meta) error {
		if event["poison"] == true {
			return errors.New("cannot process")
		}
		handled = append(handled, meta.MessageID)
		return nil
	}, e.schema)
	must(t, err)
	publish := func(id, body string) {
		must(t, publisher.Publish(e.ctx, BrokerMessage{MessageID: id, EventType: "Test", TenantID: "t1", Body: []byte(body)}))
	}
	publish("m-1", `{"ok": true}`)
	publish("m-1", `{"ok": true}`)
	publish("m-poison", `{"poison": true}`)
	_, err = consumer.Drain(e.ctx, time.Second)
	must(t, err)
	_ = sub.Close()
	_ = publisher.Close()
	if !reflect.DeepEqual(handled, []string{"m-1"}) {
		t.Fatalf("handled %v", handled)
	}
	if n := e.count(t, "ghk_inbox", "consumer = $1", "it-consumer"); n != 1 {
		t.Fatalf("inbox rows = %d", n)
	}
	dead := e.receive(t, e.topo.DLQ, 1)
	if len(dead) != 1 || dead[0].MessageID != "m-poison" {
		t.Fatalf("dead-lettered %v", dead)
	}
}

func TestIT7TraceContextPropagation(t *testing.T) {
	e := setup(t)
	svc := e.service(t)
	_, err := svc.Handle(e.ctx, CommandRequest{TenantID: "t1", AggregateID: "agg-1", Command: command, Traceparent: "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"})
	must(t, err)
	var stored string
	must(t, e.pool.QueryRow(e.ctx, "SELECT traceparent FROM "+e.schema+".ghk_outbox").Scan(&stored))
	if !strings.Contains(stored, "4bf92f3577b34da6a3ce929d0e0e4736") {
		t.Fatalf("outbox traceparent %q", stored)
	}
	publisher, err := e.broker.Publisher(e.ctx, e.topo.Exchange)
	must(t, err)
	relay, err := NewOutboxRelay(e.pool, publisher, e.schema)
	must(t, err)
	if n, err := relay.PublishBatch(e.ctx, "relay", 10); err != nil || n != 1 {
		t.Fatalf("published %d err=%v", n, err)
	}
	_ = publisher.Close()
	received := 0
	sub, err := e.broker.Subscribe(e.ctx, e.topo.Queue, e.topo)
	must(t, err)
	consumer, err := NewInboxConsumer(e.pool, sub, "trace-consumer", func(context.Context, map[string]any, Meta) error { received++; return nil }, e.schema)
	must(t, err)
	_, err = consumer.Drain(e.ctx, time.Second)
	must(t, err)
	_ = sub.Close()
	if received != 1 {
		t.Fatalf("received %d", received)
	}
	byKind := map[trace.SpanKind]tracetest.SpanStub{}
	for _, s := range exporter.GetSpans() {
		byKind[s.SpanKind] = s
	}
	command, producer, consumerSpan := byKind[trace.SpanKindInternal], byKind[trace.SpanKindProducer], byKind[trace.SpanKindConsumer]
	for name, s := range map[string]tracetest.SpanStub{"command": command, "publish": producer, "consume": consumerSpan} {
		if got := s.SpanContext.TraceID().String(); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
			t.Fatalf("%s span trace id = %s", name, got)
		}
	}
	if got := command.Parent.SpanID().String(); got != "00f067aa0ba902b7" {
		t.Fatalf("command span parent = %s", got)
	}
	if consumerSpan.Parent.SpanID() != producer.SpanContext.SpanID() {
		t.Fatal("consume span is not a child of the publish span")
	}
	_ = json.Valid // keep encoding/json for handlers that decode payloads
}
