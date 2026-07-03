package cache

import (
	"context"
	"sync"
	"testing"
	"time"

	"urlbase/internal/links"
	"urlbase/internal/platform/testinfra"
)

type mutableSource struct {
	mu      sync.Mutex
	entries map[string]*Entry
	loads   int
}

func (m *mutableSource) load(_ context.Context, slug string) (*Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loads++
	if e, ok := m.entries[slug]; ok {
		copied := *e
		return &copied, nil
	}
	return nil, nil
}

func (m *mutableSource) set(slug string, e *Entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[slug] = e
}

// TestIntegrationInvalidationPropagation verifies ADR-003's event-based
// invalidation: a deactivation propagates to every instance within the
// 10-second SC-011 budget (explicit Redis DEL + LRU TTL ageout).
func TestIntegrationInvalidationPropagation(t *testing.T) {
	testinfra.RequireDocker(t)
	rdb := testinfra.StartRedis(t)
	ctx := context.Background()

	src := &mutableSource{entries: map[string]*Entry{
		"propag77": {Destination: "https://example.com/x", Status: links.StatusActive},
	}}

	instanceA := New(rdb, src.load)
	instanceB := New(rdb, src.load)

	// A fills both shared tiers; B warms its local LRU from Redis.
	if e, tier, err := instanceA.Resolve(ctx, "propag77"); err != nil || e == nil || tier != TierDB {
		t.Fatalf("A first resolve = (%v, %s, %v), want db-tier hit", e, tier, err)
	}
	if e, tier, err := instanceB.Resolve(ctx, "propag77"); err != nil || e == nil || tier != TierRedis {
		t.Fatalf("B first resolve = (%v, %s, %v), want redis-tier hit", e, tier, err)
	}

	// Owner deactivates: source of truth changes, then the event invalidates.
	src.set("propag77", &Entry{Destination: "https://example.com/x", Status: links.StatusDeactivated})
	deactivatedAt := time.Now()
	if err := instanceA.Invalidate(ctx, "propag77"); err != nil {
		t.Fatalf("Invalidate: %v", err)
	}

	// The invalidating instance sees the change immediately.
	if e, _, err := instanceA.Resolve(ctx, "propag77"); err != nil || e == nil || e.Status != links.StatusDeactivated {
		t.Fatalf("A post-invalidate = (%+v, %v), want deactivated immediately", e, err)
	}

	// The other instance may serve its LRU entry briefly, but must converge
	// within the SC-011 bound (10s): its LRU TTL ages out, Redis was purged.
	deadline := deactivatedAt.Add(10 * time.Second)
	for {
		e, _, err := instanceB.Resolve(ctx, "propag77")
		if err != nil {
			t.Fatalf("B resolve: %v", err)
		}
		if e != nil && e.Status == links.StatusDeactivated {
			break // converged in time
		}
		if time.Now().After(deadline) {
			t.Fatalf("instance B still serves stale status %v after 10s (SC-011 violation)", e.Status)
		}
		time.Sleep(200 * time.Millisecond)
	}

	// Cached entries carry expiry so passing the instant needs NO event:
	// a link that expires while cached flips by timestamp comparison alone.
	nearExpiry := time.Now().UTC().Add(1500 * time.Millisecond)
	src.set("expsoon7", &Entry{Destination: "https://example.com/e", Status: links.StatusActive, ExpiresAt: &nearExpiry})
	if e, _, err := instanceA.Resolve(ctx, "expsoon7"); err != nil || e == nil {
		t.Fatalf("prefill expsoon7: (%v, %v)", e, err)
	}
	loadsBefore := func() int { src.mu.Lock(); defer src.mu.Unlock(); return src.loads }()
	time.Sleep(1600 * time.Millisecond)
	e, _, err := instanceA.Resolve(ctx, "expsoon7")
	if err != nil || e == nil {
		t.Fatalf("resolve near-expiry: (%v, %v)", e, err)
	}
	if links.Effective(e.Status, e.ExpiresAt, time.Now().UTC()) != links.StateExpired {
		t.Fatal("cached entry did not evaluate as expired after the instant (FR-014)")
	}
	if got := func() int { src.mu.Lock(); defer src.mu.Unlock(); return src.loads }(); got != loadsBefore {
		// The LRU TTL may legitimately have lapsed; what matters is that no
		// *invalidation* was needed. A reload via TTL is acceptable.
		t.Logf("note: %d extra load(s) via TTL ageout — acceptable, no event was required", got-loadsBefore)
	}
}
