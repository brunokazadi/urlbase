package links_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"urlbase/internal/identity"
	"urlbase/internal/links"
	"urlbase/internal/platform/postgres"
	"urlbase/internal/platform/testinfra"
)

func code(t *testing.T, err error) links.Code {
	t.Helper()
	var derr *links.DomainError
	if !errors.As(err, &derr) {
		t.Fatalf("error = %v, want a DomainError", err)
	}
	return derr.Code
}

func mkGen(slug string) func() (string, error) {
	return func() (string, error) { return slug, nil }
}

// TestIntegrationMutationRules covers FR-025 (last write wins; deletion is
// terminal; safety overrides owner changes), FR-009 (expired links accept no
// changes), and FR-043 (anonymous links have no creator-facing management).
func TestIntegrationMutationRules(t *testing.T) {
	testinfra.RequireDocker(t)
	pool := testinfra.StartPostgres(t)
	ctx := context.Background()

	repo := postgres.NewLinksRepo(pool)
	accounts := postgres.NewAccountsRepo(pool)

	owner, _, err := identity.SignIn(ctx, accounts, identity.ProviderIdentity{
		Provider: identity.ProviderGoogle, Subject: "g-own", Email: "owner@example.com", EmailVerified: true})
	if err != nil {
		t.Fatalf("owner sign-in: %v", err)
	}
	stranger, _, err := identity.SignIn(ctx, accounts, identity.ProviderIdentity{
		Provider: identity.ProviderGitHub, Subject: "gh-str", Email: "stranger@example.com", EmailVerified: true})
	if err != nil {
		t.Fatalf("stranger sign-in: %v", err)
	}

	now := time.Now().UTC()
	create := func(slug string, ownerID *int64, expiresAt *time.Time) links.Link {
		l, err := links.Create(ctx, repo, links.CreateParams{
			Destination: "https://example.com/" + slug, OwnerAccountID: ownerID, ExpiresAt: expiresAt,
		}, mkGen(slug))
		if err != nil {
			t.Fatalf("create %s: %v", slug, err)
		}
		return l
	}

	t.Run("deactivate and reactivate round-trip", func(t *testing.T) {
		create("dcycle7", &owner.ID, nil)
		l, err := links.Deactivate(ctx, repo, owner.ID, "dcycle7", now)
		if err != nil || l.Status != links.StatusDeactivated {
			t.Fatalf("deactivate = (%+v, %v)", l, err)
		}
		l, err = links.Reactivate(ctx, repo, owner.ID, "dcycle7", now)
		if err != nil || l.Status != links.StatusActive {
			t.Fatalf("reactivate = (%+v, %v)", l, err)
		}
	})

	t.Run("last write wins on concurrent expiry edits (FR-025)", func(t *testing.T) {
		create("racedt7", &owner.ID, nil)
		dates := []string{"2030-01-01", "2031-06-30"}
		var wg sync.WaitGroup
		errs := make([]error, len(dates))
		for i, d := range dates {
			wg.Add(1)
			go func() {
				defer wg.Done()
				date := d
				_, errs[i] = links.SetExpiry(ctx, repo, owner.ID, "racedt7", &date, now)
			}()
		}
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("concurrent edit %d failed: %v (last-write-wins means both succeed)", i, err)
			}
		}
		l, _ := repo.GetBySlug(ctx, "racedt7")
		if l.ExpiresAt == nil {
			t.Fatal("expiry missing after concurrent edits")
		}
		final := l.ExpiresAt.UTC().Format("2006-01-02")
		if final != "2030-01-02" && final != "2031-07-01" {
			t.Fatalf("final expiry instant %v matches neither write", l.ExpiresAt)
		}
	})

	t.Run("deletion is terminal and prevails over a racing edit (FR-025)", func(t *testing.T) {
		create("termnat", &owner.ID, nil)
		if err := links.Delete(ctx, repo, owner.ID, "termnat"); err != nil {
			t.Fatalf("delete: %v", err)
		}
		date := "2030-01-01"
		_, err := links.SetExpiry(ctx, repo, owner.ID, "termnat", &date, now)
		if got := code(t, err); got != links.CodeLinkDeleted {
			t.Fatalf("edit after delete code = %s, want link_deleted", got)
		}
		if _, err := links.Reactivate(ctx, repo, owner.ID, "termnat", now); err == nil {
			t.Fatal("reactivate succeeded on a tombstone")
		}
		// Idempotent second delete.
		if err := links.Delete(ctx, repo, owner.ID, "termnat"); err != nil {
			t.Fatalf("second delete not idempotent: %v", err)
		}
	})

	t.Run("safety suspension overrides owner changes until resolved (FR-025)", func(t *testing.T) {
		create("suspwn7", &owner.ID, nil)
		if _, err := pool.Exec(ctx, `UPDATE links SET status = 'suspended' WHERE slug = 'suspwn7'`); err != nil {
			t.Fatalf("force suspend: %v", err)
		}
		if _, err := links.Reactivate(ctx, repo, owner.ID, "suspwn7", now); code(t, err) != links.CodeLinkSuspended {
			t.Fatalf("reactivate on suspended: %v, want link_suspended", err)
		}
		if _, err := links.Deactivate(ctx, repo, owner.ID, "suspwn7", now); code(t, err) != links.CodeLinkSuspended {
			t.Fatalf("deactivate on suspended: %v, want link_suspended", err)
		}
		if err := links.Delete(ctx, repo, owner.ID, "suspwn7"); code(t, err) != links.CodeLinkSuspended {
			t.Fatalf("delete on suspended: %v, want link_suspended", err)
		}
	})

	t.Run("expired links accept no changes (FR-009: expired stays expired)", func(t *testing.T) {
		past := now.Add(-time.Hour)
		create("expmut7", &owner.ID, &past)
		date := "2030-01-01"
		if _, err := links.SetExpiry(ctx, repo, owner.ID, "expmut7", &date, now); code(t, err) != links.CodeLinkExpired {
			t.Fatal("expiry edit on expired link was not refused")
		}
		if _, err := links.Reactivate(ctx, repo, owner.ID, "expmut7", now); code(t, err) != links.CodeLinkExpired {
			t.Fatal("reactivate on expired link was not refused")
		}
		// Deletion of an expired link is allowed (tombstoning is always legal).
		if err := links.Delete(ctx, repo, owner.ID, "expmut7"); err != nil {
			t.Fatalf("delete expired: %v", err)
		}
	})

	t.Run("anonymous links refuse all creator-facing management (FR-043)", func(t *testing.T) {
		create("guest77", nil, nil)
		if _, err := links.Deactivate(ctx, repo, owner.ID, "guest77", now); code(t, err) != links.CodeLinkNotFound {
			t.Fatal("deactivating an anonymous link was not refused as not-found")
		}
		if err := links.Delete(ctx, repo, stranger.ID, "guest77"); code(t, err) != links.CodeLinkNotFound {
			t.Fatal("deleting an anonymous link was not refused as not-found")
		}
	})

	t.Run("non-owners see not-found, not forbidden (no existence oracle)", func(t *testing.T) {
		create("strangr", &owner.ID, nil)
		if _, err := links.Deactivate(ctx, repo, stranger.ID, "strangr", now); code(t, err) != links.CodeLinkNotFound {
			t.Fatal("stranger mutation not refused as not-found")
		}
	})

	t.Run("removing an expiry makes the link permanent (FR-009)", func(t *testing.T) {
		future := now.Add(48 * time.Hour)
		create("rmexpy7", &owner.ID, &future)
		l, err := links.SetExpiry(ctx, repo, owner.ID, "rmexpy7", nil, now)
		if err != nil || l.ExpiresAt != nil {
			t.Fatalf("remove expiry = (%+v, %v), want nil expiry", l.ExpiresAt, err)
		}
	})
}
