package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"urlbase/internal/safety"
)

// RecheckRepo implements safety.RecheckRepo.
type RecheckRepo struct {
	pool *pgxpool.Pool
}

func NewRecheckRepo(pool *pgxpool.Pool) *RecheckRepo {
	return &RecheckRepo{pool: pool}
}

func (r *RecheckRepo) ListPendingRecheck(ctx context.Context) ([]safety.RecheckCandidate, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, slug, destination FROM links
		WHERE screening_status = 'pending_recheck' AND status IN ('active','deactivated')
		ORDER BY created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("postgres: list pending recheck: %w", err)
	}
	defer rows.Close()
	var out []safety.RecheckCandidate
	for rows.Next() {
		var c safety.RecheckCandidate
		if err := rows.Scan(&c.LinkID, &c.Slug, &c.Destination); err != nil {
			return nil, fmt.Errorf("postgres: scan recheck candidate: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ResolveScreening marks the link passed or, when flagged, suspends it in the
// same transaction (FR-028). A flagged verdict also records the screening
// state so the operator sees why.
func (r *RecheckRepo) ResolveScreening(ctx context.Context, linkID int64, verdict safety.Verdict, reason string) error {
	state := "passed"
	if verdict == safety.VerdictFlagged {
		state = "flagged"
	}
	return WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if verdict == safety.VerdictFlagged {
			if _, err := tx.Exec(ctx, `
				UPDATE links SET screening_status = 'flagged', status = 'suspended', updated_at = now()
				WHERE id = $1 AND status IN ('active','deactivated')`, linkID); err != nil {
				return fmt.Errorf("postgres: suspend flagged link: %w", err)
			}
			return nil
		}
		if verdict == safety.VerdictPassed {
			if _, err := tx.Exec(ctx, `
				UPDATE links SET screening_status = 'passed', updated_at = now()
				WHERE id = $1`, linkID); err != nil {
				return fmt.Errorf("postgres: mark screening passed: %w", err)
			}
		}
		// VerdictUnavailable: leave pending_recheck for the next tick.
		_ = state
		return nil
	})
}

// MarkPendingRecheck sets a link's screening to pending_recheck (used at
// creation time when the source is unavailable, FR-027).
func (r *RecheckRepo) MarkPendingRecheck(ctx context.Context, linkID int64) error {
	_, err := r.pool.Exec(ctx, `UPDATE links SET screening_status = 'pending_recheck' WHERE id = $1`, linkID)
	if err != nil {
		return fmt.Errorf("postgres: mark pending recheck: %w", err)
	}
	return nil
}
