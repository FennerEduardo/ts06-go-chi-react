package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"transactional-system-go-chi/internal/domain"
)

// FieldRule is a field a command accepts and its rules (required, string, integer, max 255, enum a,b…).
type FieldRule struct {
	Name  string   `json:"name"`
	Rules []string `json:"rules"`
}

// OperationContract is what an operation accepts and who may run it.
type OperationContract struct {
	Fields      []FieldRule `json:"fields"`
	Roles       []string    `json:"roles"`
	Permissions []string    `json:"permissions"`
	Deletes     bool        `json:"deletes"`
	Public      bool        `json:"public"`
}

// AggregateContract is what the feature of an aggregate type declares.
type AggregateContract struct {
	Fields   []string                     `json:"fields"`
	Commands map[string]OperationContract `json:"commands"`
	List     OperationContract            `json:"list"`
	Get      OperationContract            `json:"get"`
	Grants   map[string]string            `json:"grants"`
	Owner    *string                      `json:"owner"`
	// Queries are the named queries (GET <route>/queries/<name>, 3.8.0 PD-05); Schedules the scheduled commands.
	Queries   map[string]QueryContract `json:"queries"`
	Schedules []ScheduleContract       `json:"schedules"`
}

// QueryContract is a named query: its roles, and the field a By<Field> query requires.
type QueryContract struct {
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
	Public      bool     `json:"public"`
	By          *string  `json:"by"`
}

// ScheduleContract is a scheduled command: a five-field cron (UTC) or an interval in ms (scheduler.go).
type ScheduleContract struct {
	Command string  `json:"command"`
	Cron    *string `json:"cron"`
	EveryMs *int64  `json:"everyMs"`
}

// Contracts holds every aggregate type of the service, from its features.
var Contracts = func() map[string]AggregateContract {
	out := map[string]AggregateContract{}
	if err := json.Unmarshal([]byte("{\"Order\":{\"fields\":[\"product_code\",\"quantity\",\"amount\",\"currency\",\"reason\"],\"commands\":{\"confirm_order\":{\"fields\":[{\"name\":\"product_code\",\"rules\":[\"required\"]},{\"name\":\"quantity\",\"rules\":[\"required\",\"integer\",\"min 1\"]},{\"name\":\"amount\",\"rules\":[\"required\",\"money\",\"unsigned\"]},{\"name\":\"currency\",\"rules\":[\"required\",\"currency\"]}],\"roles\":[],\"permissions\":[],\"deletes\":false},\"cancel_order\":{\"fields\":[{\"name\":\"reason\",\"rules\":[\"required\"]}],\"roles\":[],\"permissions\":[],\"deletes\":false}},\"list\":{\"roles\":[],\"permissions\":[],\"public\":false},\"get\":{\"roles\":[],\"permissions\":[],\"public\":false},\"grants\":{},\"owner\":\"customer_id\",\"queries\":{},\"schedules\":[]}}"), &out); err != nil {
		panic(err)
	}
	return out
}()

// Caller is who runs an operation: the subject, roles and permissions of the validated token.
type Caller struct {
	Subject     string
	Roles       []string
	Permissions []string
}

// OwnerBypassRoles are the roles that act on every aggregate of the tenant whoever owns it
// (GHK_OWNER_BYPASS_ROLES, e.g. "teller,backoffice").
func OwnerBypassRoles() []string {
	return strings.FieldsFunc(os.Getenv("GHK_OWNER_BYPASS_ROLES"), func(r rune) bool { return r == ',' || r == ' ' })
}

// OwnerScope is the owner a caller is limited to on an aggregate type with @owner (OWASP API1, BOLA): its subject,
// or "" when its token has none. limited is false when there is no limit: no caller (internal use), no owner on the
// type, or a role of GHK_OWNER_BYPASS_ROLES.
func OwnerScope(aggregateType string, caller *Caller) (scope string, limited bool) {
	owner := Contracts[aggregateType].Owner
	if caller == nil || owner == nil || *owner == "" || hasAny(OwnerBypassRoles(), caller.Roles) {
		return "", false
	}
	return caller.Subject, true
}

// ErrForbidden: the caller lacks a role or permission the operation needs (403).
var ErrForbidden = errors.New("forbidden")

// ErrNotFound: the aggregate type has no such command, or the aggregate does not exist (404).
var ErrNotFound = errors.New("not found")

// ErrConflict: the email of a new account is taken (409).
var ErrConflict = errors.New("conflict")

// FieldError is a field that breaks a rule, as the 422 response lists it.
type FieldError struct {
	Field   string `json:"field"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

// PayloadError lists every field that breaks a rule; it is a domain.ErrValidation (422).
type PayloadError struct{ Errors []FieldError }

func (e *PayloadError) Error() string {
	messages := make([]string, len(e.Errors))
	for i, f := range e.Errors {
		messages[i] = f.Message
	}
	return strings.Join(messages, "; ")
}

func (e *PayloadError) Unwrap() error { return domain.ErrValidation }

// ReadItem is an aggregate as the reads return it: its id, state, version and the fields its commands wrote.
type ReadItem map[string]any

// ListResult is one page of a list read.
type ListResult struct {
	Items []ReadItem `json:"items"`
	Page  int        `json:"page"`
	Size  int        `json:"size"`
	Total int        `json:"total"`
}

// Account is a user of the identity service: what the sign-in returns and the token carries.
type Account struct {
	ID          string   `json:"id"`
	TenantID    string   `json:"tenantId"`
	Email       string   `json:"email"`
	Name        string   `json:"name,omitempty"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
}

func hasAny(want, have []string) bool {
	for _, w := range want {
		for _, h := range have {
			if w == h {
				return true
			}
		}
	}
	return false
}

// QueryKey is the contract key of a named query from its route segment (list-overdue-orders → list_overdue_orders).
func QueryKey(name string) string {
	return strings.ReplaceAll(name, "-", "_")
}

// Authorize fails with ErrForbidden unless the caller has one of the roles and one of the permissions of op.
func Authorize(op OperationContract, caller Caller, what string) error {
	if len(op.Roles) > 0 && !hasAny(op.Roles, caller.Roles) {
		return fmt.Errorf("%w: %s requires the role %s", ErrForbidden, what, strings.Join(op.Roles, " or "))
	}
	if len(op.Permissions) > 0 && !hasAny(op.Permissions, caller.Permissions) {
		return fmt.Errorf("%w: %s requires the permission %s", ErrForbidden, what, strings.Join(op.Permissions, " or "))
	}
	return nil
}

var (
	emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	uuidPattern  = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	moneyPattern = regexp.MustCompile(`^-?\d{1,18}(\.\d+)?$`)
	currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
	secretField  = regexp.MustCompile(`(?i)^(password|password_?confirmation|current_?password|new_?password|passwd|secret|token|api_?key)$`)
	fieldName    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	currencyScales = map[string]int{"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "ISK": 0, "JPY": 0, "KMF": 0, "KRW": 0, "PYG": 0, "RWF": 0, "UGX": 0, "UYI": 0, "VND": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0, "BHD": 3, "IQD": 3, "JOD": 3, "KWD": 3, "LYD": 3, "OMR": 3, "TND": 3, "CLF": 4, "UYW": 4}
	currencyFields = []string{"currency", "moneda", "divisa", "currency_code", "currencyCode", "Currency", "Moneda", "Divisa", "CurrencyCode"}
)

func isEmpty(v any) bool { return v == nil || v == "" }

func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}

func size(v any) float64 {
	switch x := v.(type) {
	case string:
		return float64(len([]rune(x)))
	case []any:
		return float64(len(x))
	}
	n, _ := number(v)
	return n
}

func scaleOf(payload map[string]any) int {
	currency := strings.ToUpper(os.Getenv("GHK_DEFAULT_CURRENCY"))
	for _, k := range currencyFields {
		if s, ok := payload[k].(string); ok && s != "" {
			currency = strings.ToUpper(s)
			break
		}
	}
	if scale, ok := currencyScales[currency]; ok {
		return scale
	}
	return 2
}

func validDate(v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02", "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}

// FieldErrors checks a payload against the fields of an operation (empty when it is valid).
func FieldErrors(op OperationContract, payload map[string]any) []FieldError {
	var errs []FieldError
	for _, f := range op.Fields {
		v := payload[f.Name]
		fail := func(rule, message string) {
			errs = append(errs, FieldError{Field: f.Name, Rule: rule, Message: f.Name + " " + message})
		}
		if isEmpty(v) {
			for _, r := range f.Rules {
				if r == "required" {
					fail("required", "is required")
				}
			}
			continue
		}
		for _, rule := range f.Rules {
			name, param, _ := strings.Cut(rule, " ")
			limit, limitErr := strconv.ParseFloat(param, 64)
			_, isBool := v.(bool)
			switch name {
			case "string":
				if _, ok := v.(string); !ok {
					fail(name, "must be a text")
				}
			case "integer":
				if n, ok := number(v); isBool || !ok || n != math.Trunc(n) {
					fail(name, "must be a whole number")
				}
			case "numeric":
				if _, ok := number(v); isBool || !ok {
					fail(name, "must be a number")
				}
			case "boolean":
				switch v {
				case true, false, float64(0), float64(1), "0", "1", "true", "false":
				default:
					fail(name, "must be true or false")
				}
			case "email":
				if s, ok := v.(string); !ok || !emailPattern.MatchString(s) {
					fail(name, "must be a valid email")
				}
			case "uuid":
				if s, ok := v.(string); !ok || !uuidPattern.MatchString(s) {
					fail(name, "must be a valid identifier")
				}
			case "date":
				if !validDate(v) {
					fail(name, "must be a valid date")
				}
			case "array":
				if _, ok := v.([]any); !ok {
					fail(name, "must be a list")
				}
			case "max":
				if limitErr == nil && size(v) > limit {
					fail(name, "must be at most "+param)
				}
			case "min":
				if limitErr == nil && size(v) < limit {
					fail(name, "must be at least "+param)
				}
			case "enum":
				allowed := false
				for _, a := range strings.Split(param, ",") {
					if strings.TrimSpace(a) == fmt.Sprint(v) {
						allowed = true
					}
				}
				if !allowed {
					fail(name, "must be one of "+param)
				}
			case "money":
				s, ok := v.(string)
				_, decimals, _ := strings.Cut(s, ".")
				if !ok || !moneyPattern.MatchString(s) || len(decimals) > scaleOf(payload) {
					fail(name, fmt.Sprintf("must be an amount as text with at most %d decimals, e.g. \"1250.00\"", scaleOf(payload)))
				}
			case "unsigned":
				if strings.HasPrefix(strings.TrimSpace(fmt.Sprint(v)), "-") {
					fail(name, "must not be negative")
				}
			case "currency":
				if s, ok := v.(string); !ok || !currencyCode.MatchString(s) {
					fail(name, "must be an ISO 4217 currency code, e.g. \"COP\"")
				}
			}
		}
	}
	return errs
}

// CheckCommand is what the HTTP layer runs before a command: the command exists (404), the caller may run it (403)
// and the payload meets its rules (422).
func CheckCommand(aggregateType, command string, payload map[string]any, caller Caller) error {
	op, ok := Contracts[aggregateType].Commands[command]
	if !ok {
		return fmt.Errorf("%w: %s has no command %s", ErrNotFound, aggregateType, command)
	}
	if err := Authorize(op, caller, aggregateType+"."+command); err != nil {
		return err
	}
	if errs := FieldErrors(op, payload); len(errs) > 0 {
		return &PayloadError{Errors: errs}
	}
	return nil
}

func fieldRules(aggregateType, field string) []string {
	var rules []string
	for _, op := range Contracts[aggregateType].Commands {
		for _, f := range op.Fields {
			if f.Name == field {
				rules = append(rules, f.Rules...)
			}
		}
	}
	return rules
}

func hasRule(rules []string, rule string) bool {
	for _, r := range rules {
		if r == rule {
			return true
		}
	}
	return false
}

// Stored is what a command keeps of its payload: no secret (a password), no sensitive field and no field of the
// service's own (starting with _). It is what the event carries and the read model stores.
func Stored(aggregateType string, payload map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range payload {
		if strings.HasPrefix(k, "_") || secretField.MatchString(k) || hasRule(fieldRules(aggregateType, k), "sensitive") {
			continue
		}
		out[k] = v
	}
	return out
}

// Masked is what the reads return of the fields with mask:last4 ("************1234") or mask:email ("j***@example.com").
func Masked(aggregateType string, data map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range data {
		if strings.HasPrefix(k, "_") {
			continue
		}
		s, isText := v.(string)
		rules := fieldRules(aggregateType, k)
		switch {
		case isText && s != "" && hasRule(rules, "mask:last4"):
			r := []rune(s)
			if len(r) <= 4 {
				v = strings.Repeat("*", len(r))
			} else {
				v = strings.Repeat("*", len(r)-4) + string(r[len(r)-4:])
			}
		case isText && s != "" && hasRule(rules, "mask:email"):
			if user, host, ok := strings.Cut(s, "@"); ok && user != "" {
				v = user[:1] + "***@" + host
			} else {
				v = "***"
			}
		}
		out[k] = v
	}
	return out
}

// ValidFilter says whether a query parameter may filter a list read (a field name, not one of the service's own).
func ValidFilter(name string) bool { return fieldName.MatchString(name) && !strings.HasPrefix(name, "_") }

// DeclaredRoles and DeclaredPermissions are every role and permission the contracts name: the bootstrap
// administrator gets them all, so it can run every operation of the service it signs in to.
func DeclaredRoles() []string { return declared(func(op OperationContract) []string { return op.Roles }) }

func DeclaredPermissions() []string {
	return declared(func(op OperationContract) []string { return op.Permissions })
}

func declared(of func(OperationContract) []string) []string {
	seen := map[string]bool{}
	for _, c := range Contracts {
		ops := []OperationContract{c.List, c.Get}
		for _, op := range c.Commands {
			ops = append(ops, op)
		}
		for _, op := range ops {
			for _, v := range of(op) {
				seen[v] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
