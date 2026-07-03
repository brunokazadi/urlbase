package redisx

import (
	"context"
	"testing"
	"time"

	"urlbase/internal/platform/testinfra"
)

// TestIntegrationSessions covers the Redis session store: opaque tokens,
// rolling TTL, single revocation, and revoke-all via the per-account index —
// the capability account deletion and operator bans depend on (ADR-006,
// FR-020, FR-042).
func TestIntegrationSessions(t *testing.T) {
	testinfra.RequireDocker(t)
	rdb := testinfra.StartRedis(t)
	ctx := context.Background()

	ttl := 30 * 24 * time.Hour
	store := NewSessionStore(rdb, ttl)

	token, err := store.Create(ctx, 42)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if len(token) < 32 {
		t.Fatalf("token length %d — too short to be unguessable", len(token))
	}

	accountID, ok, err := store.Get(ctx, token)
	if err != nil || !ok || accountID != 42 {
		t.Fatalf("Get = (%d, %v, %v), want (42, true, nil)", accountID, ok, err)
	}

	// Rolling expiry: a Get refreshes the TTL (FR-042: 30 days of inactivity).
	if ttlLeft := rdb.TTL(ctx, "session:"+token).Val(); ttlLeft < ttl-time.Minute {
		t.Fatalf("session TTL = %v, want rolling ~%v", ttlLeft, ttl)
	}

	// Unknown tokens are simply absent.
	if _, ok, err := store.Get(ctx, "not-a-token"); err != nil || ok {
		t.Fatalf("Get(unknown) = (_, %v, %v), want (false, nil)", ok, err)
	}

	// Revoke one.
	if err := store.Revoke(ctx, token); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if _, ok, _ := store.Get(ctx, token); ok {
		t.Fatal("revoked session still resolves")
	}

	// Revoke-all wipes every session of the account and only that account's.
	t1, _ := store.Create(ctx, 42)
	t2, _ := store.Create(ctx, 42)
	other, _ := store.Create(ctx, 99)
	if err := store.RevokeAll(ctx, 42); err != nil {
		t.Fatalf("RevokeAll: %v", err)
	}
	for _, tok := range []string{t1, t2} {
		if _, ok, _ := store.Get(ctx, tok); ok {
			t.Fatal("session survived RevokeAll (FR-020/FR-032 depend on this)")
		}
	}
	if _, ok, _ := store.Get(ctx, other); !ok {
		t.Fatal("RevokeAll revoked another account's session")
	}
}
