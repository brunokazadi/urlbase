package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"urlbase/internal/identity"
)

// AccountsRepo implements identity.AccountStore and identity.AccountEraser.
type AccountsRepo struct {
	pool *pgxpool.Pool
}

func NewAccountsRepo(pool *pgxpool.Pool) *AccountsRepo {
	return &AccountsRepo{pool: pool}
}

const accountColumns = `id, email, google_sub, github_id, password_hash, display_name, status, created_at`

func (r *AccountsRepo) FindByProvider(ctx context.Context, p identity.Provider, subject string) (*identity.Account, error) {
	column := "google_sub"
	if p == identity.ProviderGitHub {
		column = "github_id"
	}
	row := r.pool.QueryRow(ctx, `SELECT `+accountColumns+` FROM accounts WHERE `+column+` = $1`, subject)
	return scanAccountMaybe(row)
}

func (r *AccountsRepo) FindByID(ctx context.Context, id int64) (*identity.Account, error) {
	row := r.pool.QueryRow(ctx, `SELECT `+accountColumns+` FROM accounts WHERE id = $1`, id)
	return scanAccountMaybe(row)
}

func (r *AccountsRepo) FindByEmail(ctx context.Context, email string) (*identity.Account, error) {
	row := r.pool.QueryRow(ctx, `SELECT `+accountColumns+` FROM accounts WHERE email = $1`, email)
	return scanAccountMaybe(row)
}

func (r *AccountsRepo) CreateFromIdentity(ctx context.Context, pid identity.ProviderIdentity) (identity.Account, error) {
	var googleSub, githubID *string
	if pid.Provider == identity.ProviderGoogle {
		googleSub = &pid.Subject
	} else {
		githubID = &pid.Subject
	}
	row := r.pool.QueryRow(ctx, `
		INSERT INTO accounts (email, google_sub, github_id, display_name)
		VALUES ($1, $2, $3, $4)
		RETURNING `+accountColumns,
		pid.Email, googleSub, githubID, pid.DisplayName)
	acct, err := scanAccount(row)
	if err != nil {
		return identity.Account{}, fmt.Errorf("postgres: create account: %w", err)
	}
	return acct, nil
}

// CreateWithPassword creates a new account with an email and a password
// verifier (no OAuth identity) — the new-email path of RegisterOrAttach
// (FR-001, FR-004). The password_hash is the bcrypt hash; the plain-text is
// never stored (FR-005).
func (r *AccountsRepo) CreateWithPassword(ctx context.Context, email, passwordHash string) (identity.Account, error) {
	row := r.pool.QueryRow(ctx, `
		INSERT INTO accounts (email, password_hash)
		VALUES ($1, $2)
		RETURNING `+accountColumns,
		email, passwordHash)
	acct, err := scanAccount(row)
	if err != nil {
		return identity.Account{}, fmt.Errorf("postgres: create account with password: %w", err)
	}
	return acct, nil
}

// SetPasswordHash attaches (or replaces) the password verifier on an existing
// account — the attach-to-existing-OAuth-account path of RegisterOrAttach
// (FR-004, Q3). OAuth identities are preserved; the password_hash column is
// the only field touched.
func (r *AccountsRepo) SetPasswordHash(ctx context.Context, accountID int64, hash string) error {
	if _, err := r.pool.Exec(ctx,
		`UPDATE accounts SET password_hash = $2 WHERE id = $1`, accountID, hash); err != nil {
		return fmt.Errorf("postgres: set password hash: %w", err)
	}
	return nil
}

func (r *AccountsRepo) AttachProvider(ctx context.Context, accountID int64, p identity.Provider, subject string) error {
	column := "google_sub"
	if p == identity.ProviderGitHub {
		column = "github_id"
	}
	if _, err := r.pool.Exec(ctx,
		`UPDATE accounts SET `+column+` = $2 WHERE id = $1`, accountID, subject); err != nil {
		return fmt.Errorf("postgres: attach provider: %w", err)
	}
	return nil
}

// EraseAccount is the transactional half of FR-020: tombstone-and-scrub every
// owned link, then hard-delete the account row. The scrubbed tombstones keep
// slug retirement alive (ADR-001).
func (r *AccountsRepo) EraseAccount(ctx context.Context, accountID int64) ([]string, error) {
	var slugs []string
	err := WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			UPDATE links
			SET status = 'deleted', destination = NULL, owner_account_id = NULL, updated_at = now()
			WHERE owner_account_id = $1
			RETURNING slug`, accountID)
		if err != nil {
			return fmt.Errorf("tombstone owned links: %w", err)
		}
		slugs, err = collectStrings(rows)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM accounts WHERE id = $1`, accountID); err != nil {
			return fmt.Errorf("delete account row: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("postgres: erase account %d: %w", accountID, err)
	}
	return slugs, nil
}

// DisableAccount is the operator ban (FR-032): the row is retained so the
// ban holds against re-registration; sessions are revoked by the caller.
func (r *AccountsRepo) DisableAccount(ctx context.Context, accountID int64) ([]string, error) {
	var slugs []string
	err := WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			UPDATE links SET status = 'disabled', updated_at = now()
			WHERE owner_account_id = $1 AND status <> 'deleted'
			RETURNING slug`, accountID)
		if err != nil {
			return fmt.Errorf("disable owned links: %w", err)
		}
		slugs, err = collectStrings(rows)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE accounts SET status = 'disabled' WHERE id = $1`, accountID); err != nil {
			return fmt.Errorf("disable account row: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("postgres: disable account %d: %w", accountID, err)
	}
	return slugs, nil
}

func collectStrings(rows pgx.Rows) ([]string, error) {
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, fmt.Errorf("scan: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func scanAccountMaybe(row rowScanner) (*identity.Account, error) {
	acct, err := scanAccount(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: scan account: %w", err)
	}
	return &acct, nil
}

func scanAccount(row rowScanner) (identity.Account, error) {
	var (
		a           identity.Account
		displayName *string
		status      string
	)
	err := row.Scan(&a.ID, &a.Email, &a.GoogleSub, &a.GitHubID, &a.PasswordHash, &displayName, &status, &a.CreatedAt)
	if err != nil {
		return identity.Account{}, err
	}
	if displayName != nil {
		a.DisplayName = *displayName
	}
	a.Status = identity.AccountStatus(status)
	return a, nil
}
