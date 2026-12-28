package domain

import (
	"errors"
	"testing"
)

func TestOrderStartsInTheInitialStateWithNoEvents(t *testing.T) {
	a, err := NewOrderAggregate("agg-1")
	if err != nil {
		t.Fatal(err)
	}
	if a.State != OrderStatePending || a.Version != 0 || len(a.PendingEvents()) != 0 {
		t.Fatalf("unexpected initial aggregate: %+v", a)
	}
}

func TestOrderRejectsAnAggregateWithoutID(t *testing.T) {
	if _, err := NewOrderAggregate(""); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation, got %v", err)
	}
}

func TestOrderConfirmOrderRecordsEventAndBumpsTheVersion(t *testing.T) {
	a, _ := NewOrderAggregate("agg-1")
	event, err := a.ConfirmOrder(Command{ID: "agg-1"})
	if err != nil {
		t.Fatal(err)
	}
	if event.Type != OrderEventOrderConfirmed || event.Version != 1 || a.Version != 1 || len(a.PendingEvents()) != 1 {
		t.Fatalf("unexpected result: %+v / %+v", event, a)
	}
}

func TestOrderConfirmOrderRejectsACommandWithoutID(t *testing.T) {
	a, _ := NewOrderAggregate("agg-1")
	if _, err := a.ConfirmOrder(Command{}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation, got %v", err)
	}
	if len(a.PendingEvents()) != 0 {
		t.Fatal("no event must be recorded on failure")
	}
}

func TestOrderCancelOrderRecordsEventAndBumpsTheVersion(t *testing.T) {
	a, _ := NewOrderAggregate("agg-1")
	event, err := a.CancelOrder(Command{ID: "agg-1"})
	if err != nil {
		t.Fatal(err)
	}
	if event.Type != OrderEventOrderCancelled || event.Version != 1 || a.Version != 1 || len(a.PendingEvents()) != 1 {
		t.Fatalf("unexpected result: %+v / %+v", event, a)
	}
}

func TestOrderCancelOrderRejectsACommandWithoutID(t *testing.T) {
	a, _ := NewOrderAggregate("agg-1")
	if _, err := a.CancelOrder(Command{}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation, got %v", err)
	}
	if len(a.PendingEvents()) != 0 {
		t.Fatal("no event must be recorded on failure")
	}
}
