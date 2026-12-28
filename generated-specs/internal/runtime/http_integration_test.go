//go:build integration

// HTTP contract of the application layer against PostgreSQL (needs DATABASE_URL).
package runtime_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"transactional-system-go-chi/internal/httpapi"
	"transactional-system-go-chi/internal/runtime"
)

const httpSecret = "integration-test-secret-with-32-chars!"

func TestHTTPCommandReachesTheOutboxForTheTokenTenant(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := runtime.Migrate(ctx, pool, "public"); err != nil {
		t.Fatal(err)
	}
	commands, err := runtime.NewCommandService(pool, "public")
	if err != nil {
		t.Fatal(err)
	}
	router := httpapi.NewRouter(commands, httpSecret)
	tenant := "tenant-" + uuid.NewString()
	id := uuid.NewString()
	key := uuid.NewString()
	send := func(headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/order/"+id+"/confirm_order", strings.NewReader("{\"source\":\"api-test\",\"product_code\":\"sample text value\",\"quantity\":1,\"amount\":\"1250.00\",\"currency\":\"USD\"}"))
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	if rec := send(map[string]string{"X-Tenant-Id": tenant}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("X-Tenant-Id alone: status %d", rec.Code)
	}
	token := "Bearer " + httpapi.SignJWT(map[string]any{httpapi.TenantClaim: tenant, "sub": "u1", "roles": []any{}, "permissions": []any{}}, httpSecret)
	headers := map[string]string{"Authorization": token, "Idempotency-Key": key, "X-Tenant-Id": "someone-else"}
	if rec := send(headers); rec.Code != http.StatusAccepted {
		t.Fatalf("first: status %d: %s", rec.Code, rec.Body.String())
	}
	replay := send(headers)
	var body map[string]any
	_ = json.Unmarshal(replay.Body.Bytes(), &body)
	if replay.Code != http.StatusOK || body["status"] != "replayed" {
		t.Fatalf("replay: status %d body %v", replay.Code, body)
	}
	var stored string
	if err := pool.QueryRow(ctx, "SELECT tenant_id FROM ghk_outbox WHERE aggregate_id = $1", id).Scan(&stored); err != nil || stored != tenant {
		t.Fatalf("outbox tenant %q, err %v", stored, err)
	}
	// The read returns what the command wrote (3.8.0: the Go kernel stored {} and answered no read).
	read := httptest.NewRequest(http.MethodGet, "/api/v1/order/"+id, nil)
	read.Header.Set("Authorization", token)
	got := httptest.NewRecorder()
	router.ServeHTTP(got, read)
	var item map[string]any
	_ = json.Unmarshal(got.Body.Bytes(), &item)
	if got.Code != http.StatusOK || item["id"] != id || item["source"] != "api-test" {
		t.Fatalf("read: status %d body %s", got.Code, got.Body.String())
	}
}

// IT8 (OWASP API1, BOLA): customer B neither reads nor runs commands on customer A's aggregate (404, not 403), lists
// only its own, and a role of GHK_OWNER_BYPASS_ROLES sees every one.
func TestOwnersSeeAndChangeOnlyTheirOwn(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := runtime.Migrate(ctx, pool, "public"); err != nil {
		t.Fatal(err)
	}
	commands, err := runtime.NewCommandService(pool, "public")
	if err != nil {
		t.Fatal(err)
	}
	router := httpapi.NewRouter(commands, httpSecret)
	tenant := "tenant-" + uuid.NewString()
	id := uuid.NewString()
	as := func(sub string, extra ...any) string {
		return "Bearer " + httpapi.SignJWT(map[string]any{httpapi.TenantClaim: tenant, "sub": sub, "roles": append([]any{}, extra...), "permissions": []any{}}, httpSecret)
	}
	send := func(method, path, token, body string) *httptest.ResponseRecorder {
		var req *http.Request
		if body == "" {
			req = httptest.NewRequest(method, path, nil)
		} else {
			req = httptest.NewRequest(method, path, strings.NewReader(body))
		}
		req.Header.Set("Authorization", token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	ids := func(token string) map[string]bool {
		var page struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		_ = json.Unmarshal(send(http.MethodGet, "/api/v1/order?size=200", token, "").Body.Bytes(), &page)
		seen := map[string]bool{}
		for _, item := range page.Items {
			seen[item.ID] = true
		}
		return seen
	}
	a, b := as("customer-a-"+id), as("customer-b-"+id)
	command := "/api/v1/order/" + id + "/confirm_order"
	if rec := send(http.MethodPost, command, a, "{\"source\":\"api-test\",\"product_code\":\"sample text value\",\"quantity\":1,\"amount\":\"1250.00\",\"currency\":\"USD\"}"); rec.Code != http.StatusAccepted {
		t.Fatalf("A runs the command: status %d: %s", rec.Code, rec.Body.String())
	}
	if rec := send(http.MethodGet, "/api/v1/order/"+id, a, ""); rec.Code != http.StatusOK {
		t.Fatalf("A reads its own: status %d", rec.Code)
	}
	if rec := send(http.MethodGet, "/api/v1/order/"+id, b, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("B reads A's: status %d, want 404", rec.Code)
	}
	if rec := send(http.MethodPost, command, b, "{\"source\":\"api-test\",\"product_code\":\"sample text value\",\"quantity\":1,\"amount\":\"1250.00\",\"currency\":\"USD\"}"); rec.Code != http.StatusNotFound {
		t.Fatalf("B runs a command on A's: status %d, want 404", rec.Code)
	}
	if !ids(a)[id] || ids(b)[id] {
		t.Fatalf("lists: A sees %v, B sees %v", ids(a)[id], ids(b)[id])
	}
	t.Setenv("GHK_OWNER_BYPASS_ROLES", "teller")
	if rec := send(http.MethodGet, "/api/v1/order/"+id, as("teller-1", "teller"), ""); rec.Code != http.StatusOK {
		t.Fatalf("a bypass role reads every one: status %d", rec.Code)
	}
}
