package identity

import (
	"context"
	"fmt"
)

// AccountEraser is the transactional erasure capability (FR-020): tombstone
// every owned link (scrubbing destination and owner) and hard-delete the
// account row, returning the tombstoned slugs for cache invalidation.
type AccountEraser interface {
	EraseAccount(ctx context.Context, accountID int64) (tombstonedSlugs []string, err error)
}

// SessionRevoker revokes every session of an account (ADR-006 records this
// flow as a primary reason for server-side sessions).
type SessionRevoker interface {
	RevokeAll(ctx context.Context, accountID int64) error
}

// DeleteAccount performs a confirmed account deletion: sessions first (no
// authenticated caller survives the erasure), then the transactional
// tombstone-and-erase, then cache invalidation for each retired slug so the
// links stop resolving within the SC-011 bound.
func DeleteAccount(
	ctx context.Context,
	eraser AccountEraser,
	revoker SessionRevoker,
	invalidate func(ctx context.Context, slug string) error,
	accountID int64,
) error {
	if err := revoker.RevokeAll(ctx, accountID); err != nil {
		return fmt.Errorf("identity: revoke sessions: %w", err)
	}
	slugs, err := eraser.EraseAccount(ctx, accountID)
	if err != nil {
		return fmt.Errorf("identity: erase account: %w", err)
	}
	for _, slug := range slugs {
		if err := invalidate(ctx, slug); err != nil {
			// A failed invalidation would let a deleted link keep resolving
			// from cache — surface it rather than degrade silently.
			return fmt.Errorf("identity: invalidate %s after deletion: %w", slug, err)
		}
	}
	return nil
}
