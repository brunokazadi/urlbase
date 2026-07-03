package postgres

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"urlbase/internal/identity"
	"urlbase/internal/platform/testinfra"
)

// T011: RegisterOrAttach creates a new account when the email is free;
// attaches the password to an existing OAuth account when the email matches
// (Q3), preserving google_sub/github_id; a uniqueness-constraint race
// resolves to exactly one account.
func TestIntegrationRegisterOrAttach(t *testing.T) {
	testinfra.RequireDocker(t)
	ctx := context.Background()

	t.Run("new email creates a password-bearing account", func(t *testing.T) {
		pool := testinfra.StartPostgres(t)
		store := NewAccountsRepo(pool)

		acct, created, err := identity.RegisterOrAttach(ctx, store, "new@example.com", "correct-horse-7")
		if err != nil {
			t.Fatalf("RegisterOrAttach: %v", err)
		}
		if !created {
			t.Fatal("created = false, want true on a free email (FR-001)")
		}
		if acct.Email != "new@example.com" {
			t.Fatalf("email = %q", acct.Email)
		}
		if acct.PasswordHash == nil || *acct.PasswordHash == "" {
			t.Fatal("account has no password hash (FR-005)")
		}
		if !strings.HasPrefix(*acct.PasswordHash, "$2") {
			t.Fatalf("password_hash %q is not a bcrypt string", *acct.PasswordHash)
		}

		// The stored row holds a bcrypt hash, not the plain-text password.
		row := pool.QueryRow(ctx, `SELECT password_hash FROM accounts WHERE email = $1`, "new@example.com")
		var stored *string
		if err := row.Scan(&stored); err != nil || stored == nil {
			t.Fatalf("stored row scan: %v (%v)", stored, err)
		}
		if strings.Contains(*stored, "correct-horse-7") {
			t.Fatal("plain-text password is stored in the row (FR-005/SC-004 violation)")
		}
	})

	t.Run("existing OAuth email attaches the password, preserving identities (Q3, FR-004)", func(t *testing.T) {
		pool := testinfra.StartPostgres(t)
		store := NewAccountsRepo(pool)

		// Seed an OAuth account with a Google identity.
		googleAcct, err := store.CreateFromIdentity(ctx, identity.ProviderIdentity{
			Provider: identity.ProviderGoogle, Subject: "g-sub-99",
			Email: "merge@example.com", EmailVerified: true, DisplayName: "Mergey",
		})
		if err != nil {
			t.Fatalf("seed oauth account: %v", err)
		}
		if googleAcct.PasswordHash != nil {
			t.Fatal("seed OAuth account should have no password yet")
		}

		// Now register a password with the same email.
		attached, created, err := identity.RegisterOrAttach(ctx, store, "merge@example.com", "correct-horse-7")
		if err != nil {
			t.Fatalf("RegisterOrAttach on existing OAuth email: %v", err)
		}
		if created {
			t.Fatal("created = true, want false when attaching to an existing account (Q3)")
		}
		if attached.ID != googleAcct.ID {
			t.Fatalf("attached account id = %d, want existing %d (FR-019)", attached.ID, googleAcct.ID)
		}
		if attached.PasswordHash == nil {
			t.Fatal("password was not attached to the existing account")
		}

		// Exactly one account, OAuth identity preserved.
		count := 0
		var got identity.Account
		rows, err := pool.Query(ctx, `SELECT `+accountColumns+` FROM accounts WHERE email = $1`, "merge@example.com")
		if err != nil {
			t.Fatalf("query accounts: %v", err)
		}
		for rows.Next() {
			count++
			got, err = scanAccount(rows)
			if err != nil {
				t.Fatalf("scan: %v", err)
			}
		}
		_ = rows.Err()
		rows.Close()
		if count != 1 {
			t.Fatalf("found %d accounts for one email, want 1 (FR-019)", count)
		}
		if got.GoogleSub == nil || *got.GoogleSub != "g-sub-99" {
			t.Fatal("google_sub was not preserved when attaching the password (Q3)")
		}
		if got.PasswordHash == nil {
			t.Fatal("attached password not persisted on the existing account")
		}
	})

	t.Run("existing password-bearing email is refused with ErrEmailTaken", func(t *testing.T) {
		pool := testinfra.StartPostgres(t)
		store := NewAccountsRepo(pool)

		if _, _, err := identity.RegisterOrAttach(ctx, store, "taken@example.com", "correct-horse-7"); err != nil {
			t.Fatalf("first register: %v", err)
		}
		_, _, err := identity.RegisterOrAttach(ctx, store, "taken@example.com", "another-password-1")
		if !errors.Is(err, identity.ErrEmailTaken) {
			t.Fatalf("second register err = %v, want ErrEmailTaken (FR-004)", err)
		}
	})

	t.Run("concurrent registration of the same email resolves to exactly one account", func(t *testing.T) {
		pool := testinfra.StartPostgres(t)
		store := NewAccountsRepo(pool)

		const goroutines = 4
		var wg sync.WaitGroup
		errs := make([]error, goroutines)
		wg.Add(goroutines)
		for i := 0; i < goroutines; i++ {
			i := i
			go func() {
				defer wg.Done()
				_, _, errs[i] = identity.RegisterOrAttach(ctx, store, "race@example.com", "correct-horse-7")
			}()
		}
		wg.Wait()

		// At most one goroutine creates the account; the rest hit the UNIQUE
		// constraint (or ErrEmailTaken) and return a wrapped error. The
		// invariant: exactly one account row exists for the email, and exactly
		// one goroutine succeeded.
		var count int
		err := pool.QueryRow(ctx, `SELECT count(*) FROM accounts WHERE email = $1`, "race@example.com").Scan(&count)
		if err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 1 {
			t.Fatalf("concurrent registration left %d accounts, want 1 (FR-019/concurrent edge case)", count)
		}
		succeeded := 0
		for _, e := range errs {
			if e == nil {
				succeeded++
			}
		}
		if succeeded != 1 {
			t.Fatalf("concurrent registration: %d goroutines succeeded, want 1 (errs=%v)", succeeded, errs)
		}
	})
}
