package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"

	"urlbase/internal/links"
	"urlbase/internal/platform/testinfra"
)

// TestIntegrationSlugCollisionRetry exercises the spec edge case: two links
// generated at the same moment colliding on a slug — exactly one is kept and
// generation retries invisibly (FR-006), with the UNIQUE constraint as the
// only authority (ADR-002).
func TestIntegrationSlugCollisionRetry(t *testing.T) {
	testinfra.RequireDocker(t)
	pool := testinfra.StartPostgres(t)
	repo := NewLinksRepo(pool)
	ctx := context.Background()

	// Occupy a slug directly.
	taken, err := links.Create(ctx, repo, links.CreateParams{Destination: "https://example.com/first"},
		fixedThen("collide1", "unused1"))
	if err != nil {
		t.Fatalf("seed create: %v", err)
	}
	if taken.Slug != "collide1" {
		t.Fatalf("seed slug = %q, want collide1", taken.Slug)
	}

	// A second create whose generator collides first must succeed invisibly.
	got, err := links.Create(ctx, repo, links.CreateParams{Destination: "https://example.com/second"},
		fixedThen("collide1", "fresh222"))
	if err != nil {
		t.Fatalf("colliding create surfaced an error (FR-006 forbids): %v", err)
	}
	if got.Slug != "fresh222" {
		t.Fatalf("retried slug = %q, want fresh222", got.Slug)
	}

	// Simultaneous creates racing on the same first candidate: exactly one
	// keeps it, the other lands on its fallback — no failures.
	var wg sync.WaitGroup
	results := make([]string, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l, err := links.Create(ctx, repo,
				links.CreateParams{Destination: "https://example.com/race"},
				fixedThen("racecand", "fallbak"+string(rune('2'+i))))
			results[i], errs[i] = l.Slug, err
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("racer %d failed (FR-006 forbids creator-visible failure): %v", i, err)
		}
	}
	if results[0] == results[1] {
		t.Fatalf("both racers got slug %q; exactly one may keep the contested slug", results[0])
	}

	// Tombstoned slugs stay taken (FR-007): retire fresh222, then a
	// generator proposing it must fall through to the next candidate.
	if err := repo.Tombstone(ctx, got.ID); err != nil {
		t.Fatalf("tombstone: %v", err)
	}
	after, err := links.Create(ctx, repo, links.CreateParams{Destination: "https://example.com/third"},
		fixedThen("fresh222", "nextnext"))
	if err != nil {
		t.Fatalf("create after tombstone: %v", err)
	}
	if after.Slug != "nextnext" {
		t.Fatalf("slug = %q — tombstoned slug was reissued (FR-007 violation)", after.Slug)
	}
}

// TestIntegrationGetBySlug covers the read path used by redirectd.
func TestIntegrationGetBySlug(t *testing.T) {
	testinfra.RequireDocker(t)
	pool := testinfra.StartPostgres(t)
	repo := NewLinksRepo(pool)
	ctx := context.Background()

	created, err := links.Create(ctx, repo, links.CreateParams{Destination: "https://example.com/x"},
		fixedThen("getslug1"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.GetBySlug(ctx, "getslug1")
	if err != nil {
		t.Fatalf("GetBySlug: %v", err)
	}
	if got == nil || got.ID != created.ID || got.Destination != "https://example.com/x" {
		t.Fatalf("GetBySlug = %+v, want the created link", got)
	}

	missing, err := repo.GetBySlug(ctx, "nothere")
	if err != nil {
		t.Fatalf("GetBySlug(missing): %v", err)
	}
	if missing != nil {
		t.Fatalf("GetBySlug(missing) = %+v, want nil", missing)
	}
}

// fixedThen returns a generator that yields the given slugs in order and
// errors if exhausted.
func fixedThen(slugs ...string) func() (string, error) {
	i := 0
	return func() (string, error) {
		if i >= len(slugs) {
			return "", errors.New("generator exhausted")
		}
		s := slugs[i]
		i++
		return s, nil
	}
}
