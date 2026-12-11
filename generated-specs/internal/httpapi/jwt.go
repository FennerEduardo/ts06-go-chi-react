package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
)

// TenantClaim is the JWT claim that carries the tenant. The tenant never comes from a header such as
// X-Tenant-Id, and there is no default tenant.
const TenantClaim = "tenant_id"

// TenantFrom returns the tenant claim of a valid HS256 bearer token (signature, exp, nbf checked), or "".
func TenantFrom(authorization, secret string) string {
	tenant, _ := ClaimsFrom(authorization, secret)[TenantClaim].(string)
	return strings.TrimSpace(tenant)
}

// ClaimsFrom returns the claims of a valid HS256 bearer token (signature, exp, nbf checked), or nil.
func ClaimsFrom(authorization, secret string) map[string]any {
	if secret == "" || len(authorization) < 7 || !strings.EqualFold(authorization[:7], "Bearer ") {
		return nil
	}
	parts := strings.Split(strings.TrimSpace(authorization[7:]), ".")
	if len(parts) != 3 {
		return nil
	}
	var header struct {
		Alg string `json:"alg"`
	}
	if raw, err := base64.RawURLEncoding.DecodeString(parts[0]); err != nil || json.Unmarshal(raw, &header) != nil || header.Alg != "HS256" {
		return nil
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return nil
	}
	var claims map[string]any
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(raw, &claims) != nil {
		return nil
	}
	now := float64(time.Now().Unix())
	if exp, ok := claims["exp"].(float64); ok && now >= exp {
		return nil
	}
	if nbf, ok := claims["nbf"].(float64); ok && now < nbf {
		return nil
	}
	return claims
}

// strings of a claim that is a list ("roles": ["admin"]) or a comma-separated text.
func claimList(claims map[string]any, name string) []string {
	out := []string{}
	switch v := claims[name].(type) {
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	case string:
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" {
				out = append(out, x)
			}
		}
	}
	return out
}

// SignJWT signs an HS256 token (tests and local tooling; production tokens come from your identity provider).
func SignJWT(claims map[string]any, secret string) string {
	head := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	body, _ := json.Marshal(claims)
	payload := head + "." + base64.RawURLEncoding.EncodeToString(body)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
