package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Provider names a supported OAuth sign-in provider. Email/password
// authentication is a second sign-in method alongside these (002-user-auth,
// amending FR-015 to allow passwords); an account may carry any combination
// of OAuth identities and a password (Q3).
type Provider string

const (
	ProviderGoogle Provider = "google"
	ProviderGitHub Provider = "github"
)

// AccountStatus mirrors the stored account state.
type AccountStatus string

const (
	AccountActive   AccountStatus = "active"
	AccountDisabled AccountStatus = "disabled"
)

// Account is the domain view of a creator account.
type Account struct {
	ID           int64
	Email        string
	GoogleSub    *string
	GitHubID     *string
	PasswordHash *string // nil for OAuth-only accounts; the bcrypt verifier when set (FR-005)
	DisplayName  string
	Status       AccountStatus
	CreatedAt    time.Time
}

// ProviderIdentity is what an OAuth callback learned about the person.
type ProviderIdentity struct {
	Provider      Provider
	Subject       string
	Email         string
	EmailVerified bool
	DisplayName   string
}

// ErrEmailUnverified refuses sign-ins whose provider email is not verified —
// email-keyed account merging (FR-019) is only safe against takeover when
// the provider vouches for the address (R14).
var ErrEmailUnverified = errors.New("identity: provider email is not verified")

// ErrAccountDisabled refuses sign-ins to operator-disabled accounts (FR-032).
var ErrAccountDisabled = errors.New("identity: account is disabled")

// ErrEmailTaken refuses to create a second account for an email that already
// carries a password (FR-004): the visitor should sign in, not re-register.
// (When the existing account is OAuth-only, RegisterOrAttach attaches the
// password instead — Q3 — and returns no error.)
var ErrEmailTaken = errors.New("identity: email already has an account with a password")

// AccountStore is the persistence capability SignIn needs; owned here per
// Constitution IV, implemented by internal/platform/postgres.
type AccountStore interface {
	FindByProvider(ctx context.Context, p Provider, subject string) (*Account, error)
	FindByEmail(ctx context.Context, email string) (*Account, error)
	CreateFromIdentity(ctx context.Context, pid ProviderIdentity) (Account, error)
	AttachProvider(ctx context.Context, accountID int64, p Provider, subject string) error
}

// CredentialStore is the persistence capability the email/password flows
// need (FR-001/004/006): email lookup, password-bearing account creation,
// and setting the password on an existing (e.g. OAuth-only) account. The
// one-account-per-email invariant (FR-019) is enforced by the UNIQUE(email)
// constraint; SetPasswordHash preserves any OAuth identities (Q3). Implemented
// by internal/platform/postgres alongside AccountStore.
type CredentialStore interface {
	FindByEmail(ctx context.Context, email string) (*Account, error)
	CreateWithPassword(ctx context.Context, email, passwordHash string) (Account, error)
	SetPasswordHash(ctx context.Context, accountID int64, hash string) error
}

// SignIn resolves a provider identity to exactly one account (FR-019):
// matched by provider subject first, then by normalized verified email
// (attaching the new provider), otherwise created. created reports whether
// this was a first sign-in (FR-016).
func SignIn(ctx context.Context, store AccountStore, pid ProviderIdentity) (Account, bool, error) {
	if !pid.EmailVerified {
		return Account{}, false, ErrEmailUnverified
	}
	pid.Email = strings.ToLower(strings.TrimSpace(pid.Email))
	if pid.Email == "" {
		return Account{}, false, ErrEmailUnverified
	}

	byProvider, err := store.FindByProvider(ctx, pid.Provider, pid.Subject)
	if err != nil {
		return Account{}, false, fmt.Errorf("identity: find by provider: %w", err)
	}
	if byProvider != nil {
		if byProvider.Status == AccountDisabled {
			return Account{}, false, ErrAccountDisabled
		}
		return *byProvider, false, nil
	}

	byEmail, err := store.FindByEmail(ctx, pid.Email)
	if err != nil {
		return Account{}, false, fmt.Errorf("identity: find by email: %w", err)
	}
	if byEmail != nil {
		if byEmail.Status == AccountDisabled {
			return Account{}, false, ErrAccountDisabled
		}
		if err := store.AttachProvider(ctx, byEmail.ID, pid.Provider, pid.Subject); err != nil {
			return Account{}, false, fmt.Errorf("identity: attach provider: %w", err)
		}
		return *byEmail, false, nil
	}

	created, err := store.CreateFromIdentity(ctx, pid)
	if err != nil {
		return Account{}, false, fmt.Errorf("identity: create account: %w", err)
	}
	return created, true, nil
}

// RegisterOrAttach is the email/password registration path (FR-001, FR-004).
// email MUST already be normalized+validated by the caller (see ValidateEmail);
// plainPassword is validated here against the strength rules (FR-003) and
// hashed with bcrypt (FR-005) before any persistence. The merge semantics
// (Q3): find by email — if the existing account already has a password,
// refuse with ErrEmailTaken (the visitor should sign in instead); if it is
// OAuth-only, set the password on it (preserving OAuth identities); if no
// account exists, create a new password-bearing one. created reports whether
// a new account row was inserted (vs. attaching to an existing one).
func RegisterOrAttach(ctx context.Context, store CredentialStore, email, plainPassword string) (Account, bool, error) {
	if err := PasswordStrength(plainPassword); err != nil {
		return Account{}, false, err
	}
	hash, err := HashPassword(plainPassword)
	if err != nil {
		return Account{}, false, fmt.Errorf("identity: hash password: %w", err)
	}

	existing, err := store.FindByEmail(ctx, email)
	if err != nil {
		return Account{}, false, fmt.Errorf("identity: find by email: %w", err)
	}
	if existing != nil {
		if existing.Status == AccountDisabled {
			return Account{}, false, ErrAccountDisabled
		}
		if existing.PasswordHash != nil {
			return Account{}, false, ErrEmailTaken
		}
		// OAuth-only account: attach the password (Q3), preserving identities.
		if err := store.SetPasswordHash(ctx, existing.ID, hash); err != nil {
			return Account{}, false, fmt.Errorf("identity: attach password: %w", err)
		}
		hashCopy := hash
		existing.PasswordHash = &hashCopy
		return *existing, false, nil
	}

	created, err := store.CreateWithPassword(ctx, email, hash)
	if err != nil {
		return Account{}, false, fmt.Errorf("identity: create account: %w", err)
	}
	return created, true, nil
}

// Authenticate is the email/password login path (FR-006/008/009/012). email
// MUST already be normalized+validated by the caller (see ValidateEmail). It
// returns (account, ok, err) where ok reports whether the password matched.
// The caller renders the SAME generic message for ok=false regardless of
// whether the email was unregistered or the password was wrong (FR-012).
//
// Enumeration resistance (ADR-010): when the email is not found, a dummy
// bcrypt compare is run against a throwaway hash so the timing of the
// unregistered-email path matches a real wrong-password verify. The result of
// that compare is discarded — it never authenticates.
//
// A disabled account (FR-032) returns ok=false; the caller still renders the
// generic message so the disabled status is not leaked.
func Authenticate(ctx context.Context, store CredentialStore, email, plainPassword string) (Account, bool, error) {
	existing, err := store.FindByEmail(ctx, email)
	if err != nil {
		return Account{}, false, fmt.Errorf("identity: find by email: %w", err)
	}
	if existing == nil {
		// Unregistered email: run the dummy compare so timing matches a real
		// wrong-password verify (FR-012, ADR-010), then fail generically.
		DummyCompare(plainPassword)
		return Account{}, false, nil
	}
	if existing.PasswordHash == nil {
		// Account exists but has no password (OAuth-only). Run the dummy
		// compare to keep timing uniform, then fail generically — do not leak
		// that the email exists without a password.
		DummyCompare(plainPassword)
		return Account{}, false, nil
	}
	if !VerifyPassword(plainPassword, *existing.PasswordHash) {
		return Account{}, false, nil
	}
	return *existing, true, nil
}
