package safety

import (
	"context"
	"fmt"
	"time"
)

// Report is an accountless complaint queued for the operator (FR-030).
type Report struct {
	ID        int64
	LinkID    int64
	Slug      string
	Reason    string
	Status    string // queued, dismissed, actioned
	CreatedAt time.Time
}

// ReportState mirrors the stored report status.
type ReportState string

const (
	ReportQueued    ReportState = "queued"
	ReportDismissed ReportState = "dismissed"
	ReportActioned  ReportState = "actioned"
)

// ReportsRepo is the persistence capability the report flow needs; owned here
// per Constitution IV, implemented by internal/platform/postgres.
type ReportsRepo interface {
	// QueueReport appends a report against the link identified by slug and
	// returns the new report count and whether the link was suspended in
	// this same transaction (FR-031: reaching the threshold suspends).
	QueueReport(ctx context.Context, slug, reason string, threshold int) (report Report, suspended bool, err error)
	// ListQueued returns reports pending operator review, oldest first.
	ListQueued(ctx context.Context) ([]Report, error)
	// Dismiss marks a single report dismissed and, if the link was
	// suspended solely by report threshold, clears the suspension so the
	// link resumes resolving within the SC-011 bound (FR-032).
	Dismiss(ctx context.Context, reportID int64) error
	// ActionedByLink marks all queued reports against a link actioned
	// (used when the operator permanently disables the link).
	ActionedByLink(ctx context.Context, slug string) error
}

// IntakeResult carries the outcome of a report submission for the caller.
type IntakeResult struct {
	Queued     bool
	Suspended  bool
	RetryAfter time.Duration // when rate-limited
}

// IntakeReport records an accountless report. It is deliberately permissive
// about the target's existence: reports against already-gone or never-existed
// slugs are still accepted (202) so the endpoint is no existence oracle
// (FR-030). Rate limiting is the caller's responsibility (FR-030, R6).
func IntakeReport(ctx context.Context, repo ReportsRepo, slug, reason string, threshold int) (IntakeResult, error) {
	_, suspended, err := repo.QueueReport(ctx, slug, reason, threshold)
	if err != nil {
		return IntakeResult{}, fmt.Errorf("safety: queue report: %w", err)
	}
	return IntakeResult{Queued: true, Suspended: suspended}, nil
}
