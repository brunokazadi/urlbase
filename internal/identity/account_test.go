package identity

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// fakeStore is an in-memory AccountStore for unit-testing the matching rules.
type fakeStore struct {
	nextID   int64
	accounts []Account
}

func (f *fakeStore) FindByProvider(_ context.Context, p Provider, subject string) (*Account, error) {
	for i := range f.accounts {
		a := &f.accounts[i]
		switch p {
		case ProviderGoogle:
			if a.GoogleSub != nil && *a.GoogleSub == subject {
				return a, nil
			}
		case ProviderGitHub:
			if a.GitHubID != nil && *a.GitHubID == subject {
				return a, nil
			}
		}
	}
	return nil, nil
}

func (f *fakeStore) FindByEmail(_ context.Context, email string) (*Account, error) {
	for i := range f.accounts {
		if strings.EqualFold(f.accounts[i].Email, email) {
			return &f.accounts[i], nil
		}
	}
	return nil, nil
}

func (f *fakeStore) CreateFromIdentity(_ context.Context, pid ProviderIdentity) (Account, error) {
	f.nextID++
	a := Account{ID: f.nextID, Email: pid.Email, DisplayName: pid.DisplayName, Status: AccountActive}
	subject := pid.Subject
	if pid.Provider == ProviderGoogle {
		a.GoogleSub = &subject
	} else {
		a.GitHubID = &subject
	}
	f.accounts = append(f.accounts, a)
	return a, nil
}

func (f *fakeStore) AttachProvider(_ context.Context, accountID int64, p Provider, subject string) error {
	for i := range f.accounts {
		if f.accounts[i].ID == accountID {
			if p == ProviderGoogle {
				f.accounts[i].GoogleSub = &subject
			} else {
				f.accounts[i].GitHubID = &subject
			}
			return nil
		}
	}
	return errors.New("account not found")
}

// CreateWithPassword and SetPasswordHash make fakeStore a CredentialStore for
// the email/password unit tests (T011/T018).
func (f *fakeStore) CreateWithPassword(_ context.Context, email, passwordHash string) (Account, error) {
	f.nextID++
	a := Account{ID: f.nextID, Email: email, PasswordHash: &passwordHash, Status: AccountActive}
	f.accounts = append(f.accounts, a)
	return a, nil
}

func (f *fakeStore) SetPasswordHash(_ context.Context, accountID int64, hash string) error {
	for i := range f.accounts {
		if f.accounts[i].ID == accountID {
			f.accounts[i].PasswordHash = &hash
			return nil
		}
	}
	return errors.New("account not found")
}

func TestSignInMatchingRules(t *testing.T) {
	ctx := context.Background()

	t.Run("first sign-in creates the account with normalized email", func(t *testing.T) {
		store := &fakeStore{}
		acct, created, err := SignIn(ctx, store, ProviderIdentity{
			Provider: ProviderGoogle, Subject: "g-1", Email: "Person@Example.COM",
			EmailVerified: true, DisplayName: "Person",
		})
		if err != nil {
			t.Fatalf("SignIn: %v", err)
		}
		if !created {
			t.Fatal("created = false, want true on first sign-in (FR-016)")
		}
		if acct.Email != "person@example.com" {
			t.Fatalf("email = %q, want normalized lowercase", acct.Email)
		}
	})

	t.Run("same provider subject returns the same account", func(t *testing.T) {
		store := &fakeStore{}
		first, _, err := SignIn(ctx, store, ProviderIdentity{
			Provider: ProviderGoogle, Subject: "g-1", Email: "a@example.com", EmailVerified: true})
		if err != nil {
			t.Fatalf("first: %v", err)
		}
		second, created, err := SignIn(ctx, store, ProviderIdentity{
			Provider: ProviderGoogle, Subject: "g-1", Email: "a@example.com", EmailVerified: true})
		if err != nil || created {
			t.Fatalf("second: err=%v created=%v, want existing account", err, created)
		}
		if second.ID != first.ID {
			t.Fatalf("second sign-in got account %d, want %d", second.ID, first.ID)
		}
	})

	t.Run("same verified email via the other provider reaches the same account (FR-019)", func(t *testing.T) {
		store := &fakeStore{}
		viaGoogle, _, err := SignIn(ctx, store, ProviderIdentity{
			Provider: ProviderGoogle, Subject: "g-9", Email: "One@Example.com", EmailVerified: true})
		if err != nil {
			t.Fatalf("google: %v", err)
		}
		viaGitHub, created, err := SignIn(ctx, store, ProviderIdentity{
			Provider: ProviderGitHub, Subject: "gh-7", Email: "one@example.COM", EmailVerified: true})
		if err != nil {
			t.Fatalf("github: %v", err)
		}
		if created {
			t.Fatal("created a second account for the same verified email (FR-019 violation)")
		}
		if viaGitHub.ID != viaGoogle.ID {
			t.Fatalf("github sign-in got account %d, want %d", viaGitHub.ID, viaGoogle.ID)
		}
		if len(store.accounts) != 1 {
			t.Fatalf("store holds %d accounts, want 1", len(store.accounts))
		}
		if store.accounts[0].GitHubID == nil || *store.accounts[0].GitHubID != "gh-7" {
			t.Fatal("github identity was not attached to the existing account")
		}
	})

	t.Run("unverified provider email is refused (FR-019)", func(t *testing.T) {
		store := &fakeStore{}
		_, _, err := SignIn(ctx, store, ProviderIdentity{
			Provider: ProviderGitHub, Subject: "gh-1", Email: "x@example.com", EmailVerified: false})
		if !errors.Is(err, ErrEmailUnverified) {
			t.Fatalf("err = %v, want ErrEmailUnverified", err)
		}
		if len(store.accounts) != 0 {
			t.Fatal("account was created despite unverified email")
		}
	})

	t.Run("disabled account cannot sign in (FR-032)", func(t *testing.T) {
		store := &fakeStore{}
		acct, _, err := SignIn(ctx, store, ProviderIdentity{
			Provider: ProviderGoogle, Subject: "g-2", Email: "banned@example.com", EmailVerified: true})
		if err != nil {
			t.Fatalf("setup sign-in: %v", err)
		}
		for i := range store.accounts {
			if store.accounts[i].ID == acct.ID {
				store.accounts[i].Status = AccountDisabled
			}
		}
		_, _, err = SignIn(ctx, store, ProviderIdentity{
			Provider: ProviderGoogle, Subject: "g-2", Email: "banned@example.com", EmailVerified: true})
		if !errors.Is(err, ErrAccountDisabled) {
			t.Fatalf("err = %v, want ErrAccountDisabled", err)
		}
	})
}

// T018: Authenticate returns ok=false for both an unregistered email and a
// wrong password (the caller renders the same generic message — FR-012), and
// ok=true only for the correct password. The unregistered-email path runs a
// dummy bcrypt compare so its timing matches a real wrong-password verify.
func TestAuthenticateEnumerationResistance(t *testing.T) {
	ctx := context.Background()
	store := &fakeStore{}

	// Seed one account with a password.
	hashed, err := HashPassword("correct-horse-7")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	_, err = store.CreateWithPassword(ctx, "user@example.com", hashed)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	cases := []struct {
		name     string
		email    string
		password string
		wantOK   bool
	}{
		{"correct password", "user@example.com", "correct-horse-7", true},
		{"wrong password", "user@example.com", "wrong-password-1", false},
		{"unregistered email", "nobody@example.com", "correct-horse-7", false},
		{"OAuth-only account (no password) does not leak", "oauth@example.com", "anything-1", false},
	}

	// Seed an OAuth-only account (no password) to verify it fails generically.
	store.nextID++
	store.accounts = append(store.accounts, Account{
		ID: store.nextID, Email: "oauth@example.com", GoogleSub: ptrString("g-1"), Status: AccountActive,
	})

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			acct, ok, err := Authenticate(ctx, store, tc.email, tc.password)
			if err != nil {
				t.Fatalf("Authenticate(%q): %v", tc.email, err)
			}
			if ok != tc.wantOK {
				t.Fatalf("Authenticate(%q) ok = %v, want %v", tc.email, ok, tc.wantOK)
			}
			if !ok && acct.ID != 0 {
				t.Fatalf("Authenticate(%q) returned a populated account on failure — must be zero (FR-012)", tc.email)
			}
		})
	}
}

func ptrString(s string) *string { return &s }
