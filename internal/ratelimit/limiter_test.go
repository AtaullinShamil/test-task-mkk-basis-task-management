package ratelimit

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	limiter := New(2)
	limiter.now = func() time.Time { return now }
	if !limiter.Allow("u1") || !limiter.Allow("u1") || limiter.Allow("u1") {
		t.Fatal("limit must allow two requests")
	}
	if !limiter.Allow("u2") {
		t.Fatal("keys must have separate limits")
	}

	now = now.Add(time.Minute)
	if !limiter.Allow("u1") {
		t.Fatal("new window must reset the limit")
	}
	if _, ok := limiter.windows["u2"]; ok {
		t.Fatal("expired inactive key must be removed")
	}
}

func TestLimiterUsesDefault(t *testing.T) {
	limiter := New(0)
	if limiter.limit != 100 || !limiter.Allow("key") {
		t.Fatalf("default limiter=%+v", limiter)
	}
}
