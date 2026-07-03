package safety_test

import (
	"context"
	"testing"

	"urlbase/internal/links"
	"urlbase/internal/platform/obs"
	"urlbase/internal/platform/postgres"
	"urlbase/internal/platform/testinfra"
	"urlbase/internal/safety"
)

// TestIntegrationRecheckWorker verifies FR-028: links marked pending_recheck
// during an outage are re-screened on recovery; a flagged link is suspended
// and its cache would be invalidated (the caller's responsibility).
func TestIntegrationRecheckWorker(t *testing.T) {
	testinfra.RequireDocker(t)
	pool := testinfra.StartPostgres(t)
	ctx := context.Background()

	linksRepo := postgres.NewLinksRepo(pool)
	recheckRepo := postgres.NewRecheckRepo(pool)

	created, err := links.Create(ctx, linksRepo,
		links.CreateParams{Destination: "https://suspicious.example/late-screen"},
		func() (string, error) { return "penchk7", nil })
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := recheckRepo.MarkPendingRecheck(ctx, created.ID); err != nil {
		t.Fatalf("mark pending: %v", err)
	}

	// Source recovered: the screener flags this destination.
	fake := &safety.FakeScreener{Verdicts: map[string]safety.ScreeningResult{
		"https://suspicious.example/late-screen": {Verdict: safety.VerdictFlagged, Reason: "malware"},
	}}
	worker := safety.NewRecheckWorker(recheckRepo, fake, obs.NewLogger("test"), 0)
	worker.TickOnce(ctx)

	link, _ := linksRepo.GetBySlug(ctx, "penchk7")
	if link.Status != links.StatusSuspended {
		t.Fatalf("status = %s, want suspended (FR-028)", link.Status)
	}
	if link.ScreeningStatus != links.ScreeningFlagged {
		t.Fatalf("screening_status = %s, want flagged", link.ScreeningStatus)
	}

	// A passed verdict clears pending without suspending.
	created2, _ := links.Create(ctx, linksRepo,
		links.CreateParams{Destination: "https://clean.example/ok"},
		func() (string, error) { return "cleannn", nil })
	recheckRepo.MarkPendingRecheck(ctx, created2.ID)
	worker.TickOnce(ctx)
	link2, _ := linksRepo.GetBySlug(ctx, "cleannn")
	if link2.ScreeningStatus != links.ScreeningPassed {
		t.Fatalf("screening_status = %s, want passed", link2.ScreeningStatus)
	}
	if link2.Status != links.StatusActive {
		t.Fatalf("status = %s, want active (passed recheck must not suspend)", link2.Status)
	}
}
