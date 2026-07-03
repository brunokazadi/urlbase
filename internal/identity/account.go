package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Provider names a supported sign-in provider. There are exactly two and no
// passwords anywhere in the product (FR-015).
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
	ID          int64
	Email       string
	GoogleSub   *string
	GitHubID    *string
	DisplayName string
	Status      AccountStatus
	CreatedAt   time.Time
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

// AccountStore is the persistence capability SignIn needs; owned here per
// Constitution IV, implemented by internal/platform/postgres.
type AccountStore interface {
	FindByProvider(ctx context.Context, p Provider, subject string) (*Account, error)
	FindByEmail(ctx context.Context, email string) (*Account, error)
	CreateFromIdentity(ctx context.Context, pid ProviderIdentity) (Account, error)
	AttachProvider(ctx context.Context, accountID int64, p Provider, subject string) error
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
