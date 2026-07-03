package redisx

import (
	"context"
	"testing"
	"time"

	"urlbase/internal/platform/testinfra"
)

// TestIntegrationSlidingWindowRateLimit verifies FR-010: 5 per rolling hour
// per visitor, and an exact "retry after X" once exceeded (R5).
func TestIntegrationSlidingWindowRateLimit(t *testing.T) {
	testinfra.RequireDocker(t)
	rdb := testinfra.StartRedis(t)
	ctx := context.Background()

	limiter := NewSlidingWindow(rdb, "test:create", 5, time.Hour)
	t0 := time.Date(2026, 7, 3, 10, 0, 0, 0, time.UTC)

	// First five in the hour are allowed.
	for i := range 5 {
		allowed, _, err := limiter.Allow(ctx, "203.0.113.7", t0.Add(time.Duration(i)*time.Minute))
		if err != nil {
			t.Fatalf("Allow #%d: %v", i+1, err)
		}
		if !allowed {
			t.Fatalf("request %d/5 was denied; limit is 5 per rolling hour", i+1)
		}
	}

	// The sixth is denied with a concrete retry-after: the window frees up
	// when the oldest event (t0) ages out at t0+1h, so from t0+5m the wait
	// is 55 minutes.
	now := t0.Add(5 * time.Minute)
	allowed, retryAfter, err := limiter.Allow(ctx, "203.0.113.7", now)
	if err != nil {
		t.Fatalf("Allow #6: %v", err)
	}
	if allowed {
		t.Fatal("6th request in the hour was allowed (FR-010 violation)")
	}
	want := 55 * time.Minute
	if retryAfter < want-time.Second || retryAfter > want+time.Second {
		t.Fatalf("retryAfter = %v, want ~%v (honest, concrete wait — FR-010)", retryAfter, want)
	}

	// A different visitor is unaffected.
	allowed, _, err = limiter.Allow(ctx, "198.51.100.9", now)
	if err != nil || !allowed {
		t.Fatalf("independent visitor denied (allowed=%v err=%v)", allowed, err)
	}

	// Once the oldest event leaves the rolling window, creation resumes.
	later := t0.Add(61 * time.Minute)
	allowed, _, err = limiter.Allow(ctx, "203.0.113.7", later)
	if err != nil || !allowed {
		t.Fatalf("request after window rollover denied (allowed=%v err=%v)", allowed, err)
	}

	// Counter keys carry a TTL so visitor addresses are transient (FR-010).
	ttl := rdb.TTL(ctx, "test:create:203.0.113.7").Val()
	if ttl <= 0 || ttl > time.Hour+time.Minute {
		t.Fatalf("rate-limit key TTL = %v, want (0, ~1h] so addresses age out", ttl)
	}
}
