package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"urlbase/internal/analytics"
)

// ClicksRepo implements analytics.ClickSink and the analytics query interface.
type ClicksRepo struct {
	pool *pgxpool.Pool
}

func NewClicksRepo(pool *pgxpool.Pool) *ClicksRepo {
	return &ClicksRepo{pool: pool}
}

// InsertBatch writes a batch of click events in one transaction. The table
// has no IP/UA/identifier column (FR-035); the schema itself enforces the
// no-per-visitor-identifier guarantee.
func (r *ClicksRepo) InsertBatch(ctx context.Context, events []analytics.ClickEvent) error {
	if len(events) == 0 {
		return nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("postgres: clicks begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, e := range events {
		if _, err := tx.Exec(ctx, `
			INSERT INTO click_events (link_id, clicked_at, source, country)
			VALUES ($1, $2, $3, $4)`,
			e.LinkID, e.ClickedAt, e.Source, e.Country); err != nil {
			return fmt.Errorf("postgres: insert click: %w", err)
		}
		// Maintain the lifetime total counter on the link (FR-033).
		if _, err := tx.Exec(ctx, `UPDATE links SET total_clicks = total_clicks + 1 WHERE id = $1`, e.LinkID); err != nil {
			return fmt.Errorf("postgres: bump total_clicks: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: clicks commit: %w", err)
	}
	return nil
}

// Breakdown is a single source/country bucket in an analytics window.
type Breakdown struct {
	Key   string
	Count int64
}

// DayCount is a per-day click count in a window.
type DayCount struct {
	Day   string
	Count int64
}

// WindowStats is the owner-facing analytics response (FR-033/034).
type WindowStats struct {
	Window          string
	TotalClicksLife int64
	ClicksByDay     []DayCount
	BySource        []Breakdown
	ByCountry       []Breakdown
}

// QueryWindow returns the 7- or 30-day window stats for a link (owner-only
// surface; anonymous links have no owner and no analytics).
func (r *ClicksRepo) QueryWindow(ctx context.Context, linkID int64, window analytics.Window) (WindowStats, error) {
	since := time.Now().UTC().Add(-window.Duration())
	stats := WindowStats{Window: string(window)}

	if err := r.pool.QueryRow(ctx, `SELECT total_clicks FROM links WHERE id = $1`, linkID).
		Scan(&stats.TotalClicksLife); err != nil {
		return WindowStats{}, fmt.Errorf("postgres: lifetime total: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT date_trunc('day', clicked_at)::date::text AS day, count(*) AS c
		FROM click_events WHERE link_id = $1 AND clicked_at >= $2
		GROUP BY day ORDER BY day`, linkID, since)
	if err != nil {
		return WindowStats{}, fmt.Errorf("postgres: clicks by day: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var d DayCount
		if err := rows.Scan(&d.Day, &d.Count); err != nil {
			return WindowStats{}, err
		}
		stats.ClicksByDay = append(stats.ClicksByDay, d)
	}

	rows2, err := r.pool.Query(ctx, `
		SELECT source, count(*) FROM click_events
		WHERE link_id = $1 AND clicked_at >= $2
		GROUP BY source ORDER BY count(*) DESC`, linkID, since)
	if err != nil {
		return WindowStats{}, fmt.Errorf("postgres: by source: %w", err)
	}
	defer rows2.Close()
	for rows2.Next() {
		var b Breakdown
		if err := rows2.Scan(&b.Key, &b.Count); err != nil {
			return WindowStats{}, err
		}
		stats.BySource = append(stats.BySource, b)
	}

	rows3, err := r.pool.Query(ctx, `
		SELECT country, count(*) FROM click_events
		WHERE link_id = $1 AND clicked_at >= $2
		GROUP BY country ORDER BY count(*) DESC`, linkID, since)
	if err != nil {
		return WindowStats{}, fmt.Errorf("postgres: by country: %w", err)
	}
	defer rows3.Close()
	for rows3.Next() {
		var b Breakdown
		if err := rows3.Scan(&b.Key, &b.Count); err != nil {
			return WindowStats{}, err
		}
		stats.ByCountry = append(stats.ByCountry, b)
	}
	return stats, nil
}
