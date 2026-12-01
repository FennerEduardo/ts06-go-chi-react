package httpapi

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

const (
	ErrorStyle         = "legacy"
	ProblemContentType = "application/problem+json"
	ProblemTypeBase    = ""
)

var traceparentRe = regexp.MustCompile("(?i)^[0-9a-f]{2}-([0-9a-f]{32})-[0-9a-f]{16}-[0-9a-f]{2}$")

// WriteProblem writes an RFC 9457 Problem Details response (or legacy {detail} when ErrorStyle == "legacy").
func WriteProblem(w http.ResponseWriter, r *http.Request, status int, detail, code string, fieldErrors any) {
	if ErrorStyle != "problem" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		body := map[string]any{"detail": detail}
		if fieldErrors != nil {
			body["errors"] = fieldErrors
		}
		_ = json.NewEncoder(w).Encode(body)
		return
	}
	if code == "" {
		if status >= 500 {
			code = "INTERNAL"
		} else {
			code = "BAD_REQUEST"
		}
	}
	typeURI := "about:blank"
	if ProblemTypeBase != "" {
		typeURI = strings.TrimRight(ProblemTypeBase, "/") + "/" + strings.ReplaceAll(strings.ToLower(code), "_", "-")
	}
	body := map[string]any{
		"type":     typeURI,
		"title":    http.StatusText(status),
		"status":   status,
		"detail":   detail,
		"instance": r.URL.Path,
		"code":     code,
	}
	if m := traceparentRe.FindStringSubmatch(strings.TrimSpace(r.Header.Get("traceparent"))); len(m) == 2 {
		body["traceId"] = strings.ToLower(m[1])
	}
	if fieldErrors != nil {
		body["errors"] = fieldErrors
	}
	w.Header().Set("Content-Type", ProblemContentType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
