package runtime

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"transactional-system-go-chi/internal/domain"
)

func TestCronMatchesFiveFieldCronsInUTC(t *testing.T) {
	at := func(iso string) time.Time {
		v, err := time.Parse(time.RFC3339, iso)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	cases := []struct {
		cron, at string
		want     bool
	}{
		{"0 0 * * *", "2026-03-02T00:00:00Z", true},
		{"0 0 * * *", "2026-03-02T00:01:00Z", false},
		{"*/15 9-17 * * 1-5", "2026-03-02T09:45:00Z", true},
		{"*/15 9-17 * * 1-5", "2026-03-01T09:45:00Z", false},
		{"30 2 1 1,7 *", "2026-07-01T02:30:00Z", true},
		// Sunday is 0 or 7; day of month or day of week when both are set.
		{"0 12 * * 7", "2026-03-01T12:00:00Z", true},
		{"0 12 15 * 1", "2026-03-02T12:00:00Z", true},
		{"0 12 15 * 1", "2026-03-03T12:00:00Z", false},
	}
	for _, c := range cases {
		if got := CronMatches(c.cron, at(c.at)); got != c.want {
			t.Errorf("CronMatches(%q, %s) = %v, want %v", c.cron, c.at, got, c.want)
		}
	}
}

type fakeSchedulerPort struct{ calls []string }

func (f *fakeSchedulerPort) Targets(context.Context, string) ([][2]string, error) {
	return [][2]string{{"t1", "a"}, {"t2", "b"}}, nil
}

func (f *fakeSchedulerPort) Run(_ context.Context, tenantID, _, aggregateID, command, idempotencyKey string) error {
	f.calls = append(f.calls, tenantID+"/"+aggregateID+"/"+command+"/"+idempotencyKey)
	if aggregateID == "b" {
		return fmt.Errorf("%w: not in that state", domain.ErrValidation)
	}
	return nil
}

func TestRunScheduledSkipsTheAggregatesTheDomainRejects(t *testing.T) {
	port := &fakeSchedulerPort{}
	ran, skipped, err := RunScheduled(context.Background(), port, "Order", "expire_order", "cron-1")
	if err != nil || ran != 1 || skipped != 1 {
		t.Fatalf("ran %d, skipped %d, err %v", ran, skipped, err)
	}
	want := []string{"t1/a/expire_order/ghk-schedule:cron-1", "t2/b/expire_order/ghk-schedule:cron-1"}
	if !reflect.DeepEqual(port.calls, want) {
		t.Fatalf("calls %v, want %v", port.calls, want)
	}
}

