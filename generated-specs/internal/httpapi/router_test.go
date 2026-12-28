package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"transactional-system-go-chi/internal/runtime"
)

const secret = "unit-test-secret-with-at-least-32-chars"

type fakeCommands struct{ last runtime.CommandRequest }

func (f *fakeCommands) Handle(_ context.Context, req runtime.CommandRequest) (runtime.CommandResult, error) {
	f.last = req
	status := "created"
	if req.IdempotencyKey == "seen" {
		status = "replayed"
	}
	return runtime.CommandResult{Status: status, AggregateID: req.AggregateID, EventType: "OrderConfirmed", Version: 1}, nil
}

// sample meets the rules of confirm_order; the token of signedIn carries every role and permission of the service.
const sample = "{\"source\":\"api-test\",\"product_code\":\"sample text value\",\"quantity\":1,\"amount\":\"1250.00\",\"currency\":\"USD\"}"

func signedIn() string {
	return bearer(map[string]any{TenantClaim: "acme", "sub": "u1", "roles": []any{}, "permissions": []any{}}, secret)
}

func post(h http.Handler, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func bearer(claims map[string]any, key string) string { return "Bearer " + SignJWT(claims, key) }

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	NewRouter(&fakeCommands{}, secret).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestRunsACommandForTheTokenTenant(t *testing.T) {
	fake := &fakeCommands{}
	rec := post(NewRouter(fake, secret), "/api/v1/order/agg-api/confirm_order", sample, map[string]string{"Authorization": signedIn(), "X-Tenant-Id": "someone-else"})
	if rec.Code != http.StatusAccepted || fake.last.TenantID != "acme" || fake.last.Payload["source"] != "api-test" {
		t.Fatalf("status %d, request %+v, body %s", rec.Code, fake.last, rec.Body.String())
	}
}

func TestIdempotentReplayReturns200(t *testing.T) {
	rec := post(NewRouter(&fakeCommands{}, secret), "/api/v1/order/agg-api/confirm_order", sample, map[string]string{"Authorization": signedIn(), "Idempotency-Key": "seen"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestRejectsMissingOrInvalidTokensAndXTenantID(t *testing.T) {
	h := NewRouter(&fakeCommands{}, secret)
	path := "/api/v1/order/agg-api/confirm_order"
	for _, headers := range []map[string]string{
		{},
		{"X-Tenant-Id": "acme"},
		{"Authorization": bearer(map[string]any{"sub": "u1"}, secret)},
		{"Authorization": bearer(map[string]any{TenantClaim: "acme"}, "wrong")},
	} {
		if rec := post(h, path, sample, headers); rec.Code != http.StatusUnauthorized {
			t.Fatalf("headers %v: status %d", headers, rec.Code)
		}
	}
}

func TestUnknownCommandIs404(t *testing.T) {
	fake := &fakeCommands{}
	rec := post(NewRouter(fake, secret), "/api/v1/order/agg-api/does_not_exist", "{}", map[string]string{"Authorization": signedIn()})
	if rec.Code != http.StatusNotFound || fake.last.Command != "" {
		t.Fatalf("status %d, request %+v", rec.Code, fake.last)
	}
}

func TestPayloadThatBreaksTheRulesIs422(t *testing.T) {
	fake := &fakeCommands{}
	rec := post(NewRouter(fake, secret), "/api/v1/order/agg-api/confirm_order", "{}", map[string]string{"Authorization": signedIn()})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "product_code is required") || fake.last.Command != "" {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
}
