package links

import (
	"context"
	"time"
)

// MutationRepo is the write capability the owner mutations need; owned here
// per Constitution IV, implemented by internal/platform/postgres. Guarded
// updates enforce state rules at the database so races resolve correctly:
// deletion is terminal and safety states override owner changes (FR-025).
type MutationRepo interface {
	GetBySlug(ctx context.Context, slug string) (*Link, error)
	// UpdateStatusGuarded sets status when the current status is in
	// allowedFrom (and, if requireUnexpired, the link has not passed its
	// expiry instant). Returns nil when the guard rejected the update.
	UpdateStatusGuarded(ctx context.Context, id int64, to Status, allowedFrom []Status, requireUnexpired bool) (*Link, error)
	// UpdateExpiryGuarded sets (or clears) expires_at under the same guards.
	UpdateExpiryGuarded(ctx context.Context, id int64, expiresAt *time.Time, allowedFrom []Status) (*Link, error)
	// TombstoneGuarded performs the ADR-001 deletion transition when the
	// current status is in allowedFrom; reports whether a row changed.
	TombstoneGuarded(ctx context.Context, id int64, allowedFrom []Status) (bool, error)
}

// ownerMutable loads the caller's link. Anonymous links (FR-043), other
// people's links, and unknown slugs are indistinguishably "not found" — no
// existence oracle.
func ownerMutable(ctx context.Context, repo MutationRepo, caller int64, slug string) (*Link, error) {
	l, err := repo.GetBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if l == nil || l.OwnerAccountID == nil || *l.OwnerAccountID != caller {
		return nil, Errf(CodeLinkNotFound, "There is no link %q in your account.", slug)
	}
	return l, nil
}

// refuseTerminal maps non-mutable states to their rejection: tombstones,
// safety states (which override owner changes until resolved, FR-025), and
// expiry (expired stays expired, FR-009). allowExpired admits expired links
// (deletion is always legal).
func refuseTerminal(l *Link, now time.Time, allowExpired bool) error {
	switch l.Status {
	case StatusDeleted:
		return Errf(CodeLinkDeleted, "This link was permanently deleted.")
	case StatusSuspended, StatusDisabled:
		return Errf(CodeLinkSuspended, "This link is unavailable pending review and can't be changed right now.")
	}
	if !allowExpired && Effective(l.Status, l.ExpiresAt, now) == StateExpired {
		return Errf(CodeLinkExpired, "This link has expired; expired links can't be changed or revived.")
	}
	return nil
}

// Deactivate stops the link resolving (FR-023 propagation is the caller's
// cache invalidation). Idempotent on an already-deactivated link.
func Deactivate(ctx context.Context, repo MutationRepo, caller int64, slug string, now time.Time) (*Link, error) {
	l, err := ownerMutable(ctx, repo, caller, slug)
	if err != nil {
		return nil, err
	}
	if err := refuseTerminal(l, now, false); err != nil {
		return nil, err
	}
	if l.Status == StatusDeactivated {
		return l, nil
	}
	updated, err := repo.UpdateStatusGuarded(ctx, l.ID, StatusDeactivated, []Status{StatusActive}, true)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return raceOutcome(ctx, repo, caller, slug, now, StatusDeactivated)
	}
	return updated, nil
}

// Reactivate reverses a deactivation. Safety states and expiry refuse.
func Reactivate(ctx context.Context, repo MutationRepo, caller int64, slug string, now time.Time) (*Link, error) {
	l, err := ownerMutable(ctx, repo, caller, slug)
	if err != nil {
		return nil, err
	}
	if err := refuseTerminal(l, now, false); err != nil {
		return nil, err
	}
	if l.Status == StatusActive {
		return l, nil
	}
	updated, err := repo.UpdateStatusGuarded(ctx, l.ID, StatusActive, []Status{StatusDeactivated}, true)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return raceOutcome(ctx, repo, caller, slug, now, StatusActive)
	}
	return updated, nil
}

// SetExpiry sets, changes, or removes the expiry date of a not-yet-expired
// link (FR-009/FR-022). date == nil removes the expiry (permanent). Last
// write wins between concurrent edits (FR-025).
func SetExpiry(ctx context.Context, repo MutationRepo, caller int64, slug string, date *string, now time.Time) (*Link, error) {
	l, err := ownerMutable(ctx, repo, caller, slug)
	if err != nil {
		return nil, err
	}
	if err := refuseTerminal(l, now, false); err != nil {
		return nil, err
	}
	var expiresAt *time.Time
	if date != nil {
		instant, err := CreatorExpiry(*date, now)
		if err != nil {
			return nil, err
		}
		expiresAt = &instant
	}
	updated, err := repo.UpdateExpiryGuarded(ctx, l.ID, expiresAt, []Status{StatusActive, StatusDeactivated})
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return raceOutcome(ctx, repo, caller, slug, now, "")
	}
	return updated, nil
}

// Delete tombstones the link (ADR-001): confirmed by the UI (FR-024),
// permanent, idempotent, legal on expired links, refused while a safety
// state holds the link.
func Delete(ctx context.Context, repo MutationRepo, caller int64, slug string) error {
	l, err := ownerMutable(ctx, repo, caller, slug)
	if err != nil {
		var derr *DomainError
		// A repeat delete finds a scrubbed tombstone (owner is NULL) and
		// reads as not-found for the owner; deletion is idempotent, so that
		// outcome is success, but only if the slug is a tombstone.
		if ok := asDomain(err, &derr); ok && derr.Code == CodeLinkNotFound {
			if existing, lookupErr := repo.GetBySlug(ctx, slug); lookupErr == nil && existing != nil && existing.Status == StatusDeleted {
				return nil
			}
		}
		return err
	}
	if l.Status == StatusDeleted {
		return nil
	}
	if l.Status == StatusSuspended || l.Status == StatusDisabled {
		return Errf(CodeLinkSuspended, "This link is unavailable pending review and can't be changed right now.")
	}
	changed, err := repo.TombstoneGuarded(ctx, l.ID, []Status{StatusActive, StatusDeactivated})
	if err != nil {
		return err
	}
	if !changed {
		// Raced: re-read and re-derive.
		fresh, err := repo.GetBySlug(ctx, slug)
		if err != nil {
			return err
		}
		if fresh == nil || fresh.Status == StatusDeleted {
			return nil
		}
		return refuseTerminal(fresh, time.Now().UTC(), true)
	}
	return nil
}

// raceOutcome re-reads after a guard rejection and returns success if the
// desired state won the race anyway, otherwise the precise refusal.
func raceOutcome(ctx context.Context, repo MutationRepo, caller int64, slug string, now time.Time, want Status) (*Link, error) {
	fresh, err := ownerMutable(ctx, repo, caller, slug)
	if err != nil {
		return nil, err
	}
	if want != "" && fresh.Status == want {
		return fresh, nil
	}
	if err := refuseTerminal(fresh, now, false); err != nil {
		return nil, err
	}
	return fresh, nil
}

func asDomain(err error, target **DomainError) bool {
	de, ok := err.(*DomainError)
	if ok {
		*target = de
	}
	return ok
}
