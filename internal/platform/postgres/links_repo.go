package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"urlbase/internal/links"
)

// LinksRepo implements the repository interfaces owned by internal/links.
type LinksRepo struct {
	pool *pgxpool.Pool
}

func NewLinksRepo(pool *pgxpool.Pool) *LinksRepo {
	return &LinksRepo{pool: pool}
}

const linkColumns = `id, slug, destination, owner_account_id, status, expires_at,
	screening_status, report_count, total_clicks, created_at, updated_at`

// InsertLink inserts under the given slug; the UNIQUE constraint is the sole
// authority on collisions and surfaces as links.ErrSlugTaken (ADR-002).
func (r *LinksRepo) InsertLink(ctx context.Context, slug string, p links.CreateParams) (links.Link, error) {
	row := r.pool.QueryRow(ctx, `
		INSERT INTO links (slug, destination, owner_account_id, expires_at, screening_status)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+linkColumns,
		slug, p.Destination, p.OwnerAccountID, p.ExpiresAt, string(p.ScreeningStatus))

	link, err := scanLink(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return links.Link{}, links.ErrSlugTaken
		}
		return links.Link{}, fmt.Errorf("postgres: insert link: %w", err)
	}
	return link, nil
}

// GetBySlug returns the link or nil when no row exists (never-existed).
func (r *LinksRepo) GetBySlug(ctx context.Context, slug string) (*links.Link, error) {
	row := r.pool.QueryRow(ctx, `SELECT `+linkColumns+` FROM links WHERE slug = $1`, slug)
	link, err := scanLink(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: get link by slug: %w", err)
	}
	return &link, nil
}

// Tombstone performs the ADR-001 deletion transition: destination and owner
// are scrubbed, slug and status survive permanently.
func (r *LinksRepo) Tombstone(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE links
		SET status = 'deleted', destination = NULL, owner_account_id = NULL, updated_at = now()
		WHERE id = $1 AND status <> 'deleted'`, id)
	if err != nil {
		return fmt.Errorf("postgres: tombstone link %d: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		// Already a tombstone or never existed; deletion is idempotent.
		return nil
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanLink(row rowScanner) (links.Link, error) {
	var (
		l           links.Link
		destination *string
		screening   string
	)
	err := row.Scan(&l.ID, &l.Slug, &destination, &l.OwnerAccountID, &l.Status,
		&l.ExpiresAt, &screening, &l.ReportCount, &l.TotalClicks, &l.CreatedAt, &l.UpdatedAt)
	if err != nil {
		return links.Link{}, err
	}
	if destination != nil {
		l.Destination = *destination
	}
	l.ScreeningStatus = links.ScreeningStatus(screening)
	return l, nil
}
