package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"urlbase/internal/safety"
)

// ReportsRepo implements safety.ReportsRepo.
type ReportsRepo struct {
	pool *pgxpool.Pool
}

func NewReportsRepo(pool *pgxpool.Pool) *ReportsRepo {
	return &ReportsRepo{pool: pool}
}

// QueueReport appends a report and, transactionally, suspends the link when
// the report count reaches the threshold (FR-031). Reports against unknown
// slugs are accepted (no existence oracle) but never suspend — there's no
// link to suspend.
func (r *ReportsRepo) QueueReport(ctx context.Context, slug, reason string, threshold int) (safety.Report, bool, error) {
	var report safety.Report
	var suspended bool
	err := WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var linkID int64
		var status string
		err := tx.QueryRow(ctx, `SELECT id, status FROM links WHERE slug = $1 FOR UPDATE`, slug).Scan(&linkID, &status)
		if err != nil && err != pgx.ErrNoRows {
			return fmt.Errorf("lock link for report: %w", err)
		}
		if err == pgx.ErrNoRows {
			// No link: still accept the report (queued against a phantom).
			// Insert a report row with link_id NULL.
			row := tx.QueryRow(ctx, `
				INSERT INTO reports (link_id, reason, status)
				VALUES (NULL, $1, 'queued')
				RETURNING id, link_id, reason, status, created_at`,
				truncate(reason, 1000))
			report, err = scanReport(row, slug)
			return err
		}
		reportSlug := slug
		row := tx.QueryRow(ctx, `
			INSERT INTO reports (link_id, reason, status)
			VALUES ($1, $2, 'queued')
			RETURNING id, link_id, reason, status, created_at`,
			linkID, truncate(reason, 1000))
		report, err = scanReport(row, reportSlug)
		if err != nil {
			return err
		}
		// Only active/deactivated links can be suspended by reports; already-
		// gone links stay gone.
		if status == "active" || status == "deactivated" {
			var newCount int
			if err := tx.QueryRow(ctx, `UPDATE links SET report_count = report_count + 1 WHERE id = $1 RETURNING report_count`, linkID).Scan(&newCount); err != nil {
				return fmt.Errorf("increment report count: %w", err)
			}
			if newCount >= threshold {
				if _, err := tx.Exec(ctx, `UPDATE links SET status = 'suspended', updated_at = now() WHERE id = $1 AND status IN ('active','deactivated')`, linkID); err != nil {
					return fmt.Errorf("suspend link: %w", err)
				}
				suspended = true
			}
		}
		return nil
	})
	if err != nil {
		return safety.Report{}, false, fmt.Errorf("postgres: queue report: %w", err)
	}
	return report, suspended, nil
}

func (r *ReportsRepo) ListQueued(ctx context.Context) ([]safety.Report, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT r.id, r.link_id, COALESCE(l.slug, ''), r.reason, r.status, r.created_at
		FROM reports r LEFT JOIN links l ON l.id = r.link_id
		WHERE r.status = 'queued'
		ORDER BY r.created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("postgres: list queued reports: %w", err)
	}
	defer rows.Close()
	var out []safety.Report
	for rows.Next() {
		report, err := scanReport(rows, "")
		if err != nil {
			return nil, err
		}
		out = append(out, report)
	}
	return out, rows.Err()
}

// Dismiss marks a report dismissed and clears a report-threshold suspension
// so the link resumes resolving within the SC-011 bound (FR-032). Operator
// permanent-disable uses a separate path.
func (r *ReportsRepo) Dismiss(ctx context.Context, reportID int64) error {
	return WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var linkID *int64
		if err := tx.QueryRow(ctx, `UPDATE reports SET status = 'dismissed' WHERE id = $1 RETURNING link_id`, reportID).Scan(&linkID); err != nil {
			if err == pgx.ErrNoRows {
				return nil
			}
			return fmt.Errorf("dismiss report: %w", err)
		}
		if linkID != nil {
			if _, err := tx.Exec(ctx, `
				UPDATE links SET status = 'active', report_count = 0, updated_at = now()
				WHERE id = $1 AND status = 'suspended'`, *linkID); err != nil {
				return fmt.Errorf("clear suspension on dismiss: %w", err)
			}
		}
		return nil
	})
}

func (r *ReportsRepo) ActionedByLink(ctx context.Context, slug string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE reports SET status = 'actioned'
		WHERE link_id = (SELECT id FROM links WHERE slug = $1) AND status = 'queued'`, slug)
	if err != nil {
		return fmt.Errorf("postgres: action reports by link: %w", err)
	}
	return nil
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

func scanReport(row rowScanner, slug string) (safety.Report, error) {
	var r safety.Report
	var reason *string
	if err := row.Scan(&r.ID, &r.LinkID, &r.Slug, &reason, &r.Status, &r.CreatedAt); err != nil {
		return safety.Report{}, err
	}
	if r.Slug == "" {
		r.Slug = slug
	}
	if reason != nil {
		r.Reason = *reason
	}
	return r, nil
}
