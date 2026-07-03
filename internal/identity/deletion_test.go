package identity_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"urlbase/internal/identity"
	"urlbase/internal/links"
	"urlbase/internal/platform/postgres"
	"urlbase/internal/platform/redisx"
	"urlbase/internal/platform/testinfra"
)

// TestIntegrationAccountDeletion verifies FR-020 end to end: owned links are
// tombstoned and scrubbed, every session is revoked, personal data is erased
// (the account row is gone) — while slug retirement survives (ADR-001).
func TestIntegrationAccountDeletion(t *testing.T) {
	testinfra.RequireDocker(t)
	pool := testinfra.StartPostgres(t)
	rdb := testinfra.StartRedis(t)
	ctx := context.Background()

	accounts := postgres.NewAccountsRepo(pool)
	linksRepo := postgres.NewLinksRepo(pool)
	sessions := redisx.NewSessionStore(rdb, time.Hour)

	acct, _, err := identity.SignIn(ctx, accounts, identity.ProviderIdentity{
		Provider: identity.ProviderGoogle, Subject: "g-del", Email: "del@example.com",
		EmailVerified: true, DisplayName: "Deleter",
	})
	if err != nil {
		t.Fatalf("sign in: %v", err)
	}

	// Two owned links, one anonymous bystander.
	owned1, err := links.Create(ctx, linksRepo,
		links.CreateParams{Destination: "https://example.com/1", OwnerAccountID: &acct.ID}, fixed("wnedaa7"))
	if err != nil {
		t.Fatalf("create owned1: %v", err)
	}
	owned2, err := links.Create(ctx, linksRepo,
		links.CreateParams{Destination: "https://example.com/2", OwnerAccountID: &acct.ID}, fixed("wnedbb7"))
	if err != nil {
		t.Fatalf("create owned2: %v", err)
	}
	if _, err := links.Create(ctx, linksRepo,
		links.CreateParams{Destination: "https://example.com/anon"}, fixed("anndccc")); err != nil {
		t.Fatalf("create anon: %v", err)
	}

	token, err := sessions.Create(ctx, acct.ID)
	if err != nil {
		t.Fatalf("session: %v", err)
	}

	var mu sync.Mutex
	var invalidated []string
	invalidate := func(_ context.Context, slug string) error {
		mu.Lock()
		defer mu.Unlock()
		invalidated = append(invalidated, slug)
		return nil
	}

	if err := identity.DeleteAccount(ctx, accounts, sessions, invalidate, acct.ID); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}

	// Owned links: tombstoned, scrubbed, slugs retained (deleted page + FR-007).
	for _, slug := range []string{owned1.Slug, owned2.Slug} {
		l, err := linksRepo.GetBySlug(ctx, slug)
		if err != nil || l == nil {
			t.Fatalf("tombstone row for %s missing: (%v, %v)", slug, l, err)
		}
		if l.Status != links.StatusDeleted {
			t.Errorf("%s status = %s, want deleted", slug, l.Status)
		}
		if l.Destination != "" {
			t.Errorf("%s destination survived scrubbing: %q", slug, l.Destination)
		}
		if l.OwnerAccountID != nil {
			t.Errorf("%s still carries creator identity after scrub", slug)
		}
	}

	// The anonymous link is untouched.
	anon, err := linksRepo.GetBySlug(ctx, "anndccc")
	if err != nil || anon == nil || anon.Status != links.StatusActive {
		t.Fatalf("bystander link affected: (%+v, %v)", anon, err)
	}

	// Sessions revoked, account row gone.
	if _, ok, _ := sessions.Get(ctx, token); ok {
		t.Fatal("session survived account deletion (FR-020)")
	}
	if found, err := accounts.FindByEmail(ctx, "del@example.com"); err != nil || found != nil {
		t.Fatalf("account row still present: (%+v, %v)", found, err)
	}

	// Caches invalidated for every owned slug.
	mu.Lock()
	got := map[string]bool{}
	for _, s := range invalidated {
		got[s] = true
	}
	mu.Unlock()
	if !got[owned1.Slug] || !got[owned2.Slug] {
		t.Fatalf("cache invalidation missed slugs: %v", invalidated)
	}

	// Retired slugs are never reissued (FR-007).
	_, err = linksRepo.InsertLink(ctx, owned1.Slug, links.CreateParams{Destination: "https://example.com/new"})
	if !errors.Is(err, links.ErrSlugTaken) {
		t.Fatalf("reissuing tombstoned slug: err = %v, want ErrSlugTaken", err)
	}
}

func fixed(slug string) func() (string, error) {
	used := false
	return func() (string, error) {
		if used {
			return "", errors.New("generator exhausted")
		}
		used = true
		return slug, nil
	}
}
