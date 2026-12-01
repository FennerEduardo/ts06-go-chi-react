package httpapi

import (
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const DefaultRateLimit = "120/m"

type bucket struct {
	tokens float64
	last   time.Time
}

// RateLimiter is an in-memory token bucket limiter (GHK_RATE_LIMIT overrides at runtime).
type RateLimiter struct {
	mu      sync.Mutex
	spec    string
	buckets map[string]*bucket
}

func NewRateLimiter(spec string) *RateLimiter {
	if spec == "" {
		spec = DefaultRateLimit
	}
	return &RateLimiter{spec: spec, buckets: map[string]*bucket{}}
}

func parseRateLimit(spec string) (float64, float64) {
	parts := strings.Split(strings.TrimSpace(spec), "/")
	if len(parts) != 2 {
		return 120, 60
	}
	n, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || n < 1 {
		return 120, 60
	}
	switch strings.TrimSpace(parts[1]) {
	case "s":
		return float64(n), 1
	case "h":
		return float64(n), 3600
	default:
		return float64(n), 60
	}
}

func (rl *RateLimiter) Allow(key string) (bool, int) {
	spec := os.Getenv("GHK_RATE_LIMIT")
	if spec == "" {
		spec = rl.spec
	}
	capVal, window := parseRateLimit(spec)
	rate := capVal / window
	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()
	b, ok := rl.buckets[key]
	if !ok {
		b = &bucket{tokens: capVal, last: now}
		rl.buckets[key] = b
	}
	elapsed := now.Sub(b.last).Seconds()
	b.tokens = math.Min(capVal, b.tokens+elapsed*rate)
	b.last = now
	if b.tokens >= 1 {
		b.tokens -= 1
		return true, 0
	}
	retry := int(math.Ceil((1 - b.tokens) / rate))
	if retry < 1 {
		retry = 1
	}
	return false, retry
}
