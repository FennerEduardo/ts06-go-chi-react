package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"transactional-system-go-chi/internal/domain"
)

// DefaultAggregate is the aggregate type used when a request does not name one.
const DefaultAggregate = "OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi"

// applied is an aggregate's new state after a command and the recorded event.
type applied struct {
	state   string
	version int64
	event   domain.DomainEvent
}

type aggregateFunc func(id string, state *string, version int64, command string, cmd domain.Command) (applied, error)

// aggregates holds every aggregate of the service, by aggregate type.
var aggregates = map[string]aggregateFunc{
	"OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi": func(id string, state *string, version int64, command string, cmd domain.Command) (applied, error) {
		var aggregate *domain.OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiAggregate
		var err error
		if state == nil {
			aggregate, err = domain.NewOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiAggregate(id)
		} else {
			aggregate, err = domain.RestoreOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiAggregate(id, domain.State(*state), version)
		}
		if err != nil {
			return applied{}, err
		}
		var event domain.DomainEvent
		switch command {
		case "process_orquestacion_de_saga_idempotente_con_goroutines_en_go122_y_chi":
			event, err = aggregate.ProcessOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi(cmd)
		default:
			return applied{}, fmt.Errorf("%w: unknown command %s", domain.ErrValidation, command)
		}
		if err != nil {
			return applied{}, err
		}
		return applied{state: string(aggregate.State), version: aggregate.Version, event: event}, nil
	},
}

type CommandRequest struct {
	TenantID string
	// AggregateType is the feature's aggregate (e.g. "OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi"); empty means DefaultAggregate.
	AggregateType  string
	AggregateID    string
	Command        string
	Payload        map[string]any
	IdempotencyKey string
	// Traceparent is the incoming W3C trace context (e.g. from the HTTP request).
	Traceparent string
	// Caller is who runs the command (the validated token); nil for internal use. On a feature with @owner it limits
	// the command to the caller's own aggregates (3.8.0, PostgreSQL kernel).
	Caller *Caller
}

type CommandResult struct {
	Status      string `json:"status"`
	AggregateID string `json:"aggregateId"`
	EventType   string `json:"eventType,omitempty"`
	Version     int64  `json:"version,omitempty"`
}

// bodyFingerprint (3.8.0 PD-02) is the fingerprint of a command's body (json.Marshal sorts the keys), kept with its
// Idempotency-Key: the same key with another body is refused (key-reused, 422) instead of replayed.
func bodyFingerprint(payload map[string]any) string {
	if payload == nil {
		payload = map[string]any{}
	}
	canonical, _ := json.Marshal(payload)
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])[:32]
}

// CommandService executes a command in one transaction: idempotency claim, aggregate load
// (FOR UPDATE), domain logic, aggregate save and outbox insert. A domain error rolls back everything.
type CommandService struct {
	pool *pgxpool.Pool
	s    string
}

func NewCommandService(pool *pgxpool.Pool, schema string) (*CommandService, error) {
	s, err := SchemaName(schema)
	if err != nil {
		return nil, err
	}
	return &CommandService{pool: pool, s: s}, nil
}

func (svc *CommandService) Handle(ctx context.Context, req CommandRequest) (result CommandResult, err error) {
	if req.TenantID == "" {
		return result, fmt.Errorf("%w: tenant id is required", domain.ErrValidation)
	}
	aggregateType := req.AggregateType
	if aggregateType == "" {
		aggregateType = DefaultAggregate
	}
	apply, ok := aggregates[aggregateType]
	if !ok {
		return result, fmt.Errorf("%w: unknown aggregate type %s", domain.ErrValidation, aggregateType)
	}
	// 3.8.0 S-07: an Idempotency-Key replays only the same command on the same aggregate.
	if req.IdempotencyKey != "" {
		req.IdempotencyKey = aggregateType + "|" + req.AggregateID + "|" + req.Command + "|" + req.IdempotencyKey
	}
	ctx, span := Tracer().Start(ContextFrom(ctx, req.Traceparent), aggregateType+"."+req.Command,
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(attribute.String("tenant.id", req.TenantID), attribute.String("aggregate.id", req.AggregateID)))
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()

	tx, err := svc.pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	if req.IdempotencyKey != "" {
		// 3.8.0 PD-02: the body's fingerprint goes in a row of its own (<key>#body); the response keeps its shape.
		body := bodyFingerprint(req.Payload)
		tag, err := tx.Exec(ctx, "INSERT INTO "+svc.s+".ghk_idempotency (tenant_id, key, status) VALUES ($1, $2, 'PROCESSING') ON CONFLICT DO NOTHING", req.TenantID, req.IdempotencyKey)
		if err != nil {
			return result, err
		}
		if tag.RowsAffected() == 0 {
			var status string
			var response *string
			if err := tx.QueryRow(ctx, "SELECT status, response FROM "+svc.s+".ghk_idempotency WHERE tenant_id = $1 AND key = $2", req.TenantID, req.IdempotencyKey).Scan(&status, &response); err != nil {
				return result, err
			}
			var seen string
			var unused *string
			seenErr := tx.QueryRow(ctx, "SELECT status, response FROM "+svc.s+".ghk_idempotency WHERE tenant_id = $1 AND key = $2", req.TenantID, req.IdempotencyKey+"#body").Scan(&seen, &unused)
			if seenErr != nil && !errors.Is(seenErr, pgx.ErrNoRows) {
				return result, seenErr
			}
			if err := tx.Commit(ctx); err != nil {
				return result, err
			}
			if seenErr == nil && seen != body {
				return CommandResult{Status: "key-reused", AggregateID: req.AggregateID}, nil
			}
			if status == "COMPLETED" && response != nil {
				if err := json.Unmarshal([]byte(*response), &result); err != nil {
					return result, err
				}
				result.Status = "replayed"
				return result, nil
			}
			return CommandResult{Status: "in-progress", AggregateID: req.AggregateID}, nil
		}
		if _, err := tx.Exec(ctx, "INSERT INTO "+svc.s+".ghk_idempotency (tenant_id, key, status) VALUES ($1, $2, $3)", req.TenantID, req.IdempotencyKey+"#body", body); err != nil {
			return result, err
		}
	}

	var state string
	var version int64
	var loaded *string
	var ownerID *string
	err = tx.QueryRow(ctx, "SELECT state, version, owner_id FROM "+svc.s+".ghk_aggregates WHERE tenant_id = $1 AND aggregate_type = $2 AND id = $3 FOR UPDATE", req.TenantID, aggregateType, req.AggregateID).Scan(&state, &version, &ownerID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		err = nil
	case err == nil:
		loaded = &state
	}
	if err != nil {
		return result, err
	}
	// BOLA: another owner's aggregate does not exist for this caller (404, not 403: its existence is not revealed).
	scope, limited := OwnerScope(aggregateType, req.Caller)
	if loaded != nil && limited && (scope == "" || ownerID == nil || *ownerID != scope) {
		return result, fmt.Errorf("%w: %s %s was not found", ErrNotFound, aggregateType, req.AggregateID)
	}
	if loaded == nil && limited && scope == "" {
		return result, fmt.Errorf("%w: %s needs a token with a subject (sub) to own what it creates", ErrForbidden, aggregateType)
	}
	done, err := apply(req.AggregateID, loaded, version, req.Command, domain.Command{ID: req.AggregateID, Payload: req.Payload})
	if err != nil {
		return result, err
	}
	event := done.event
	if _, err = tx.Exec(ctx, "INSERT INTO "+svc.s+".ghk_aggregates (tenant_id, aggregate_type, id, state, version) VALUES ($1, $2, $3, $4, $5) "+
		"ON CONFLICT (tenant_id, aggregate_type, id) DO UPDATE SET state = EXCLUDED.state, version = EXCLUDED.version, updated_at = now()",
		req.TenantID, aggregateType, req.AggregateID, done.state, done.version); err != nil {
		return result, err
	}
	// The read model (3.8.0): the fields the command wrote, without secrets; a deleting command hides it from the reads.
	if err = keepReadModel(ctx, tx, svc.s, req.TenantID, aggregateType, req.AggregateID, req.Payload, Contracts[aggregateType].Commands[req.Command].Deletes); err != nil {
		return result, err
	}
	if err = keepOwner(ctx, tx, svc.s, req, aggregateType, ownerID, scope, limited); err != nil {
		return result, err
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return result, err
	}
	var traceparent *string
	if tp := TraceparentOf(ctx); tp != "" {
		traceparent = &tp
	}
	if _, err = tx.Exec(ctx, "INSERT INTO "+svc.s+".ghk_outbox (id, tenant_id, aggregate_id, event_type, payload, traceparent) VALUES ($1, $2, $3, $4, $5, $6)",
		uuid.NewString(), req.TenantID, req.AggregateID, string(event.Type), string(payload), traceparent); err != nil {
		return result, err
	}
	result = CommandResult{Status: "created", AggregateID: req.AggregateID, EventType: string(event.Type), Version: event.Version}
	if req.IdempotencyKey != "" {
		response, _ := json.Marshal(result)
		if _, err = tx.Exec(ctx, "UPDATE "+svc.s+".ghk_idempotency SET status = 'COMPLETED', response = $3 WHERE tenant_id = $1 AND key = $2", req.TenantID, req.IdempotencyKey, string(response)); err != nil {
			return result, err
		}
	}
	return result, tx.Commit(ctx)
}

// Snapshot is an aggregate as stored for a tenant.
type Snapshot struct {
	State   string
	Version int64
}

// Load returns the aggregate as tenantID sees it (nil for other tenants' aggregates).
func (svc *CommandService) Load(ctx context.Context, tenantID, aggregateID string) (*Snapshot, error) {
	return svc.LoadType(ctx, DefaultAggregate, tenantID, aggregateID)
}

// LoadType is Load for a given aggregate type.
func (svc *CommandService) LoadType(ctx context.Context, aggregateType, tenantID, aggregateID string) (*Snapshot, error) {
	var snap Snapshot
	err := svc.pool.QueryRow(ctx, "SELECT state, version FROM "+svc.s+".ghk_aggregates WHERE tenant_id = $1 AND aggregate_type = $2 AND id = $3", tenantID, aggregateType, aggregateID).Scan(&snap.State, &snap.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &snap, err
}

// keepReadModel merges the fields a command wrote into the read model and marks a deleting command.
func keepReadModel(ctx context.Context, tx pgx.Tx, s, tenant, aggregateType, id string, payload map[string]any, deletes bool) error {
	data, err := json.Marshal(Stored(aggregateType, payload))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE "+s+".ghk_aggregates SET data = (COALESCE(NULLIF(data, ''), '{}')::jsonb || $4::jsonb)::text, deleted = $5 WHERE tenant_id = $1 AND aggregate_type = $2 AND id = $3",
		tenant, aggregateType, id, string(data), deletes)
	return err
}

// keepOwner sets who owns the aggregate (OWASP API1, BOLA) once, when it is created: the caller, or the payload's
// owner field when a bypass role (a teller) creates it for a customer. Its field in the read model always names it.
func keepOwner(ctx context.Context, tx pgx.Tx, s string, req CommandRequest, aggregateType string, current *string, scope string, limited bool) error {
	field := Contracts[aggregateType].Owner
	if field == nil || *field == "" {
		return nil
	}
	owner := ""
	switch {
	case current != nil:
		owner = *current
	case limited:
		owner = scope
	default:
		if v, ok := req.Payload[*field]; ok && v != nil && fmt.Sprint(v) != "" {
			owner = fmt.Sprint(v)
		} else if req.Caller != nil {
			owner = req.Caller.Subject
		}
	}
	if owner == "" {
		return nil
	}
	named, err := json.Marshal(map[string]string{*field: owner})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE "+s+".ghk_aggregates SET owner_id = $4, data = (COALESCE(NULLIF(data, ''), '{}')::jsonb || $5::jsonb)::text WHERE tenant_id = $1 AND aggregate_type = $2 AND id = $3",
		req.TenantID, aggregateType, req.AggregateID, owner, string(named))
	return err
}

func readItem(aggregateType, id, state string, version int64, raw string) ReadItem {
	data := map[string]any{}
	_ = json.Unmarshal([]byte(raw), &data)
	item := ReadItem(Masked(aggregateType, data))
	item["id"], item["state"], item["version"] = id, state, version
	return item
}

// List returns the tenant's aggregates of a type that no command deleted, newest first; filters keep those whose
// field equals the value (?editorial_id=7: the ListXByEditorial reads of the features).
func (svc *CommandService) List(ctx context.Context, tenantID, aggregateType string, filters map[string]string, page, size int, caller Caller) (ListResult, error) {
	if err := Authorize(Contracts[aggregateType].List, caller, aggregateType+".list"); err != nil {
		return ListResult{}, err
	}
	return svc.items(ctx, tenantID, aggregateType, filters, page, size, caller)
}

// Query runs a named query of the features (3.8.0 PD-05), GET <route>/queries/<name>: the list with the query's own
// roles. A By<Field> query requires that filter (422); an unknown name is ErrNotFound.
func (svc *CommandService) Query(ctx context.Context, tenantID, aggregateType, name string, filters map[string]string, page, size int, caller Caller) (ListResult, error) {
	key := QueryKey(name)
	query, ok := Contracts[aggregateType].Queries[key]
	if !ok {
		return ListResult{}, fmt.Errorf("%w: %s has no query %s", ErrNotFound, aggregateType, name)
	}
	if err := Authorize(OperationContract{Roles: query.Roles, Permissions: query.Permissions}, caller, aggregateType+"."+key); err != nil {
		return ListResult{}, err
	}
	if query.By != nil && *query.By != "" && filters[*query.By] == "" {
		return ListResult{}, &PayloadError{Errors: []FieldError{{Field: *query.By, Rule: "required", Message: *query.By + " is required"}}}
	}
	return svc.items(ctx, tenantID, aggregateType, filters, page, size, caller)
}

// ScheduledTargets lists every live aggregate of a type, in every tenant: what a scheduled command runs on.
func (svc *CommandService) ScheduledTargets(ctx context.Context, aggregateType string) ([][2]string, error) {
	rows, err := svc.pool.Query(ctx, "SELECT tenant_id, id FROM "+svc.s+".ghk_aggregates WHERE aggregate_type = $1 AND NOT deleted ORDER BY tenant_id, id", aggregateType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	targets := [][2]string{}
	for rows.Next() {
		var tenant, id string
		if err := rows.Scan(&tenant, &id); err != nil {
			return nil, err
		}
		targets = append(targets, [2]string{tenant, id})
	}
	return targets, rows.Err()
}

func (svc *CommandService) items(ctx context.Context, tenantID, aggregateType string, filters map[string]string, page, size int, caller Caller) (ListResult, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 20
	}
	where := "tenant_id = $1 AND aggregate_type = $2 AND NOT deleted"
	params := []any{tenantID, aggregateType}
	// BOLA: a caller limited to its own aggregates lists only those.
	if scope, limited := OwnerScope(aggregateType, &caller); limited {
		if scope == "" {
			return ListResult{Items: []ReadItem{}, Page: page, Size: size}, nil
		}
		params = append(params, scope)
		where += fmt.Sprintf(" AND owner_id = $%d", len(params))
	}
	keys := make([]string, 0, len(filters))
	for k := range filters {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !ValidFilter(k) {
			continue
		}
		params = append(params, k, filters[k])
		where += fmt.Sprintf(" AND (data::jsonb ->> $%d) = $%d", len(params)-1, len(params))
	}
	from := " FROM " + svc.s + ".ghk_aggregates WHERE " + where
	result := ListResult{Items: []ReadItem{}, Page: page, Size: size}
	if err := svc.pool.QueryRow(ctx, "SELECT count(*)"+from, params...).Scan(&result.Total); err != nil {
		return result, err
	}
	rows, err := svc.pool.Query(ctx, fmt.Sprintf("SELECT id, state, version, data%s ORDER BY updated_at DESC, id LIMIT %d OFFSET %d", from, size, (page-1)*size), params...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, state, data string
		var version int64
		if err := rows.Scan(&id, &state, &version, &data); err != nil {
			return result, err
		}
		result.Items = append(result.Items, readItem(aggregateType, id, state, version, data))
	}
	return result, rows.Err()
}

// Get returns one aggregate of the tenant; ErrNotFound when it does not exist, belongs to another tenant or was deleted.
func (svc *CommandService) Get(ctx context.Context, tenantID, aggregateType, id string, caller Caller) (ReadItem, error) {
	if err := Authorize(Contracts[aggregateType].Get, caller, aggregateType+".get"); err != nil {
		return nil, err
	}
	var state, data string
	var version int64
	var owner *string
	err := svc.pool.QueryRow(ctx, "SELECT state, version, data, owner_id FROM "+svc.s+".ghk_aggregates WHERE tenant_id = $1 AND aggregate_type = $2 AND id = $3 AND NOT deleted",
		tenantID, aggregateType, id).Scan(&state, &version, &data, &owner)
	// BOLA: another owner's aggregate is not found (404, not 403: its existence is not revealed).
	if scope, limited := OwnerScope(aggregateType, &caller); err == nil && limited && (scope == "" || owner == nil || *owner != scope) {
		err = pgx.ErrNoRows
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s %s", ErrNotFound, aggregateType, id)
	}
	if err != nil {
		return nil, err
	}
	return readItem(aggregateType, id, state, version, data), nil
}
