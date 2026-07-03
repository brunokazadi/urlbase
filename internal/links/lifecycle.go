package links

import (
	"context"
	"errors"
	"time"
)

// Status is the stored link status (data-model.md). Expiry is deliberately
// NOT a stored status: it is derived from the expiry instant at read time so
// no sweeper or invalidation event exists and the boundary click resolves
// consistently (FR-014, ADR-001/ADR-003).
type Status string

const (
	StatusActive      Status = "active"
	StatusDeactivated Status = "deactivated"
	StatusSuspended   Status = "suspended"
	StatusDisabled    Status = "disabled"
	StatusDeleted     Status = "deleted"
)

// EffectiveState is what a visitor experiences; it folds stored status and
// expiry together and maps one-to-one onto the distinct pages (FR-013).
type EffectiveState string

const (
	StateActive      EffectiveState = "active"
	StateExpired     EffectiveState = "expired"
	StateDeactivated EffectiveState = "deactivated"
	StateDeleted     EffectiveState = "deleted"
	// StateUnavailable covers suspended (pending review) and
	// operator-disabled links; the page reveals neither destination nor
	// review detail (FR-013).
	StateUnavailable EffectiveState = "unavailable"
)

// Effective computes the visitor-facing state. The expiry rule is
// deterministic at the boundary: now >= expiresAt is expired (FR-014).
func Effective(status Status, expiresAt *time.Time, now time.Time) EffectiveState {
	switch status {
	case StatusDeleted:
		return StateDeleted
	case StatusDeactivated:
		return StateDeactivated
	case StatusSuspended, StatusDisabled:
		return StateUnavailable
	}
	if expiresAt != nil && !now.Before(*expiresAt) {
		return StateExpired
	}
	return StateActive
}

// AnonymousExpiry is exactly 30 days from creation (FR-008).
func AnonymousExpiry(createdAt time.Time) time.Time {
	return createdAt.Add(30 * 24 * time.Hour)
}

// CreatorExpiry converts a creator's chosen date (YYYY-MM-DD) to the single
// stored instant: the end of that calendar day in UTC, i.e. midnight of the
// following day — the link resolves through the whole chosen day (FR-009).
func CreatorExpiry(date string, now time.Time) (time.Time, error) {
	day, err := time.ParseInLocation("2006-01-02", date, time.UTC)
	if err != nil {
		return time.Time{}, Errf(CodeExpiryInPast,
			"Expiry must be a date like 2026-12-31.")
	}
	instant := day.AddDate(0, 0, 1)
	if !instant.After(now) {
		return time.Time{}, Errf(CodeExpiryInPast,
			"The expiry date must be today or later.")
	}
	return instant, nil
}

// ScreeningStatus mirrors the stored screening state (FR-026–028).
type ScreeningStatus string

const (
	ScreeningPassed         ScreeningStatus = "passed"
	ScreeningPendingRecheck ScreeningStatus = "pending_recheck"
	ScreeningFlagged        ScreeningStatus = "flagged"
)

// Link is the domain view of a link row.
type Link struct {
	ID              int64
	Slug            string
	Destination     string
	OwnerAccountID  *int64
	Status          Status
	ExpiresAt       *time.Time
	ScreeningStatus ScreeningStatus
	ReportCount     int
	TotalClicks     int64
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// CreateParams carries everything needed to insert a new link. The slug is
// generated, never supplied (custom slugs are out of scope).
type CreateParams struct {
	Destination     string
	OwnerAccountID  *int64
	ExpiresAt       *time.Time
	ScreeningStatus ScreeningStatus
}

// ErrSlugTaken is returned by repositories when the UNIQUE constraint
// rejects an insert — the retry signal for Create (FR-006).
var ErrSlugTaken = errors.New("links: slug already taken")

// SlugInserter is the repository capability Create needs; owned here per
// Constitution IV, implemented by internal/platform/postgres.
type SlugInserter interface {
	InsertLink(ctx context.Context, slug string, p CreateParams) (Link, error)
}

// createAttempts bounds collision retries. At 31^7 namespace scale more than
// one retry means something is systemically wrong, which the caller logs.
const createAttempts = 5

// Create inserts a link under a freshly generated slug, retrying invisibly
// on collision so no creator ever sees a duplicate-slug failure (FR-006).
// generate is injectable for tests; pass GenerateSlug in production.
func Create(ctx context.Context, repo SlugInserter, p CreateParams, generate func() (string, error)) (Link, error) {
	if p.ScreeningStatus == "" {
		p.ScreeningStatus = ScreeningPassed
	}
	var lastErr error
	for range createAttempts {
		slug, err := generate()
		if err != nil {
			return Link{}, err
		}
		if IsReservedPath(slug) {
			continue
		}
		link, err := repo.InsertLink(ctx, slug, p)
		if err == nil {
			return link, nil
		}
		if !errors.Is(err, ErrSlugTaken) {
			return Link{}, err
		}
		lastErr = err
	}
	return Link{}, lastErr
}
