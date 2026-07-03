package safety_test

import (
	"context"
	"testing"

	"urlbase/internal/links"
	"urlbase/internal/platform/postgres"
	"urlbase/internal/platform/testinfra"
	"urlbase/internal/safety"
)

// TestIntegrationReportIntakeSuspension verifies FR-030/031: accountless
// reports are queued, the 5th report suspends the link transactionally, and
// reports against already-gone links are still accepted (no oracle).
func TestIntegrationReportIntakeSuspension(t *testing.T) {
	testinfra.RequireDocker(t)
	pool := testinfra.StartPostgres(t)
	ctx := context.Background()

	linksRepo := postgres.NewLinksRepo(pool)
	reportsRepo := postgres.NewReportsRepo(pool)

	// Active link owned by no one (anonymous-style row, but with a slug).
	created, err := links.Create(ctx, linksRepo,
		links.CreateParams{Destination: "https://example.com/report-me"},
		func() (string, error) { return "repfrt7", nil })
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// 5 reports: only the 5th suspends.
	for i := 1; i <= 5; i++ {
		result, err := safety.IntakeReport(ctx, reportsRepo, "repfrt7", "looks phishy", 5)
		if err != nil {
			t.Fatalf("report %d: %v", i, err)
		}
		if result.Suspended != (i == 5) {
			t.Fatalf("report %d: suspended = %v, want %v", i, result.Suspended, i == 5)
		}
	}

	// The link is now suspended.
	link, _ := linksRepo.GetBySlug(ctx, "repfrt7")
	if link.Status != links.StatusSuspended {
		t.Fatalf("status = %s, want suspended", link.Status)
	}
	if link.ReportCount != 5 {
		t.Fatalf("report_count = %d, want 5", link.ReportCount)
	}

	// Reports against a never-existed slug are still accepted (202, no oracle).
	result, err := safety.IntakeReport(ctx, reportsRepo, "zzzzzzz", "fake", 5)
	if err != nil || !result.Queued {
		t.Fatalf("report against unknown slug = (%+v, %v); want accepted", result, err)
	}

	// Operator dismisses a report: suspension clears, link resumes (FR-032).
	queued, _ := reportsRepo.ListQueued(ctx)
	if len(queued) == 0 {
		t.Fatal("no queued reports to dismiss")
	}
	if err := reportsRepo.Dismiss(ctx, queued[0].ID); err != nil {
		t.Fatalf("dismiss: %v", err)
	}
	link, _ = linksRepo.GetBySlug(ctx, "repfrt7")
	if link.Status != links.StatusActive {
		t.Fatalf("after dismiss, status = %s, want active (FR-032 restore)", link.Status)
	}
	if link.ReportCount != 0 {
		t.Fatalf("after dismiss, report_count = %d, want 0", link.ReportCount)
	}
	_ = created
}
