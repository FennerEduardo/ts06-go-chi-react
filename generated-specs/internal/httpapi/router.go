// Package httpapi exposes the runtime kernel over HTTP (chi): commands, reads and the sign-in.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"transactional-system-go-chi/internal/domain"
	"transactional-system-go-chi/internal/runtime"
)

// CommandPort is what the HTTP layer needs from the runtime kernel (*runtime.CommandService implements it).
type CommandPort interface {
	Handle(ctx context.Context, req runtime.CommandRequest) (runtime.CommandResult, error)
}

// ReadPort is the list and get reads (the PostgreSQL kernel's CommandService implements it).
type ReadPort interface {
	List(ctx context.Context, tenantID, aggregateType string, filters map[string]string, page, size int, caller runtime.Caller) (runtime.ListResult, error)
	Get(ctx context.Context, tenantID, aggregateType, id string, caller runtime.Caller) (runtime.ReadItem, error)
}

// QueryPort is the named queries of the features (GET <route>/queries/<name>, 3.8.0 PD-05).
type QueryPort interface {
	Query(ctx context.Context, tenantID, aggregateType, name string, filters map[string]string, page, size int, caller runtime.Caller) (runtime.ListResult, error)
}

// AuthPort is the sign-in of the service that hosts the Login feature.
type AuthPort interface {
	Authenticate(ctx context.Context, tenantID, email, password string) (*runtime.Account, error)
	Register(ctx context.Context, tenantID string, input map[string]any, roles, permissions []string) (*runtime.Account, error)
}

var statusCodes = map[string]int{"created": http.StatusAccepted, "replayed": http.StatusOK, "in-progress": http.StatusConflict, "key-reused": http.StatusUnprocessableEntity}

// routes of every aggregate of the service: the command route and its aggregate type.
var routes = map[string]string{"/api/v1/orquestacion-de-saga-idempotente-con-goroutines-en-go122-y-chi": "OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi"}

// NewRouter wires the command route of every aggregate, the reads GET <route> and GET <route>/{id} when the
// kernel has them, and POST /api/v1/auth/login|register when the service hosts the Login feature:
// POST /api/v1/orquestacion-de-saga-idempotente-con-goroutines-en-go122-y-chi/{id}/{command} (process_orquestacion_de_saga_idempotente_con_goroutines_en_go122_y_chi) ghk:implements OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi
func NewRouter(commands CommandPort, jwtSecret string) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	reads, hasReads := commands.(ReadPort)
	for path, aggregateType := range routes {
		r.Post(path+"/{id}/{command}", commandHandler(commands, jwtSecret, aggregateType))
		if hasReads {
			r.Get(path, listHandler(reads, jwtSecret, aggregateType))
			r.Get(path+"/{id}", getHandler(reads, jwtSecret, aggregateType))
		}
		if queries, ok := commands.(QueryPort); ok {
			r.Get(path+"/queries/{name}", queryHandler(queries, jwtSecret, aggregateType))
		}
	}
	return r
}

// caller is the tenant and the caller of a valid token; ok is false without one.
func caller(req *http.Request, jwtSecret string) (string, runtime.Caller, bool) {
	claims := ClaimsFrom(req.Header.Get("Authorization"), jwtSecret)
	tenant, _ := claims[TenantClaim].(string)
	if tenant == "" {
		return "", runtime.Caller{}, false
	}
	subject, _ := claims["sub"].(string)
	return tenant, runtime.Caller{Subject: subject, Roles: claimList(claims, "roles"), Permissions: claimList(claims, "permissions")}, true
}

func unauthorized(w http.ResponseWriter) {
	writeJSON(w, http.StatusUnauthorized, map[string]string{"detail": "A valid bearer token with a tenant is required"})
}

// writeError maps the kernel's errors: unknown command or aggregate 404, missing role 403, taken email 409,
// broken rules 422 (with every field), anything else 500.
func writeError(w http.ResponseWriter, err error) {
	var payload *runtime.PayloadError
	switch {
	case errors.As(err, &payload):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"detail": payload.Error(), "errors": payload.Errors})
	case errors.Is(err, runtime.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"detail": err.Error()})
	case errors.Is(err, runtime.ErrForbidden):
		writeJSON(w, http.StatusForbidden, map[string]string{"detail": err.Error()})
	case errors.Is(err, runtime.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"detail": err.Error()})
	case errors.Is(err, domain.ErrValidation):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"detail": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"detail": "internal error"})
	}
}

func commandHandler(commands CommandPort, jwtSecret, aggregateType string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		tenant, who, ok := caller(req, jwtSecret)
		if !ok {
			unauthorized(w)
			return
		}
		var payload map[string]any
		_ = json.NewDecoder(req.Body).Decode(&payload)
		if payload == nil {
			payload = map[string]any{}
		}
		command := chi.URLParam(req, "command")
		// What the feature declares: the command exists, the caller may run it, the payload meets its rules.
		if err := runtime.CheckCommand(aggregateType, command, payload, who); err != nil {
			writeError(w, err)
			return
		}
		result, err := commands.Handle(req.Context(), runtime.CommandRequest{
			TenantID:       tenant,
			AggregateType:  aggregateType,
			AggregateID:    chi.URLParam(req, "id"),
			Command:        command,
			Payload:        runtime.Stored(aggregateType, payload),
			IdempotencyKey: req.Header.Get("Idempotency-Key"),
			Traceparent:    req.Header.Get("traceparent"),
			Caller:         &who,
		})
		if err != nil {
			writeError(w, err)
			return
		}
		status, ok := statusCodes[result.Status]
		if !ok {
			status = http.StatusOK
		}
		writeJSON(w, status, result)
	}
}

func listHandler(reads ReadPort, jwtSecret, aggregateType string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		tenant, who, ok := caller(req, jwtSecret)
		if !ok {
			unauthorized(w)
			return
		}
		query := req.URL.Query()
		page, _ := strconv.Atoi(query.Get("page"))
		size, _ := strconv.Atoi(query.Get("size"))
		filters := map[string]string{}
		for k := range query {
			if k != "page" && k != "size" {
				filters[k] = query.Get(k)
			}
		}
		result, err := reads.List(req.Context(), tenant, aggregateType, filters, page, size, who)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

// queryHandler serves a named query: the list with the query's roles; a By<Field> query requires that filter.
func queryHandler(queries QueryPort, jwtSecret, aggregateType string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		tenant, who, ok := caller(req, jwtSecret)
		if !ok {
			unauthorized(w)
			return
		}
		query := req.URL.Query()
		page, _ := strconv.Atoi(query.Get("page"))
		size, _ := strconv.Atoi(query.Get("size"))
		filters := map[string]string{}
		for k := range query {
			if k != "page" && k != "size" {
				filters[k] = query.Get(k)
			}
		}
		result, err := queries.Query(req.Context(), tenant, aggregateType, chi.URLParam(req, "name"), filters, page, size, who)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func getHandler(reads ReadPort, jwtSecret, aggregateType string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		tenant, who, ok := caller(req, jwtSecret)
		if !ok {
			unauthorized(w)
			return
		}
		item, err := reads.Get(req.Context(), tenant, aggregateType, chi.URLParam(req, "id"), who)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, item)
	}
}

func tenantOf(body map[string]any) string {
	if t, ok := body["tenant"].(string); ok && t != "" {
		return t
	}
	if t := os.Getenv("GHK_DEFAULT_TENANT"); t != "" {
		return t
	}
	return "default"
}

// tokenTTL is the lifetime of the tokens the sign-in issues (GHK_TOKEN_TTL_SECONDS, default 8 h).
func tokenTTL() int64 {
	if v, err := strconv.ParseInt(os.Getenv("GHK_TOKEN_TTL_SECONDS"), 10, 64); err == nil && v > 0 {
		return v
	}
	return 28800
}

func loginHandler(auth AuthPort, jwtSecret string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(req.Body).Decode(&body)
		email, _ := body["email"].(string)
		password, _ := body["password"].(string)
		account, err := auth.Authenticate(req.Context(), tenantOf(body), email, password)
		if err != nil {
			writeError(w, err)
			return
		}
		if account == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"detail": "Invalid credentials"})
			return
		}
		now := time.Now().Unix()
		ttl := tokenTTL()
		token := SignJWT(map[string]any{"sub": account.ID, TenantClaim: account.TenantID, "email": account.Email, "roles": account.Roles, "permissions": account.Permissions, "iat": now, "exp": now + ttl}, jwtSecret)
		writeJSON(w, http.StatusOK, map[string]any{"token": token, "tokenType": "Bearer", "expiresIn": ttl, "user": account})
	}
}

// registerHandler creates an account with GHK_DEFAULT_ROLES (none by default).
func registerHandler(auth AuthPort) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(req.Body).Decode(&body)
		roles := claimList(map[string]any{"roles": os.Getenv("GHK_DEFAULT_ROLES")}, "roles")
		account, err := auth.Register(req.Context(), tenantOf(body), body, roles, []string{})
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, account)
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
