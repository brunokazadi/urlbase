package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"

	"urlbase/internal/identity"
	"urlbase/internal/platform/config"
)

// oauthProvider binds an oauth2.Config to the provider-specific identity
// fetch. The flow is small enough to own with x/oauth2 alone — no auth
// framework (Principle II).
type oauthProvider struct {
	name  identity.Provider
	conf  *oauth2.Config
	fetch func(ctx context.Context, ts oauth2.TokenSource) (identity.ProviderIdentity, error)
}

// newProviders builds Google and GitHub. cfg.OAuthOverrideBase points every
// endpoint at a fake server for tests and local e2e; empty means production
// endpoints.
func newProviders(cfg config.Config) map[string]*oauthProvider {
	googleAuth, googleToken := "https://accounts.google.com/o/oauth2/v2/auth", "https://oauth2.googleapis.com/token"
	googleUserinfo := "https://openidconnect.googleapis.com/v1/userinfo"
	ghAuth, ghToken := "https://github.com/login/oauth/authorize", "https://github.com/login/oauth/access_token"
	ghUser, ghEmails := "https://api.github.com/user", "https://api.github.com/user/emails"

	if base := cfg.OAuthOverrideBase; base != "" {
		googleAuth, googleToken = base+"/authorize", base+"/token"
		googleUserinfo = base + "/userinfo"
		ghAuth, ghToken = base+"/authorize", base+"/token"
		ghUser, ghEmails = base+"/user", base+"/emails"
	}

	redirect := func(provider string) string {
		return cfg.OAuthRedirectBase + "/auth/" + provider + "/callback"
	}

	return map[string]*oauthProvider{
		"google": {
			name: identity.ProviderGoogle,
			conf: &oauth2.Config{
				ClientID:     cfg.GoogleClientID,
				ClientSecret: cfg.GoogleClientSecret,
				Endpoint:     oauth2.Endpoint{AuthURL: googleAuth, TokenURL: googleToken},
				RedirectURL:  redirect("google"),
				Scopes:       []string{"openid", "email", "profile"},
			},
			fetch: fetchGoogleIdentity(googleUserinfo),
		},
		"github": {
			name: identity.ProviderGitHub,
			conf: &oauth2.Config{
				ClientID:     cfg.GitHubClientID,
				ClientSecret: cfg.GitHubClientSecret,
				Endpoint:     oauth2.Endpoint{AuthURL: ghAuth, TokenURL: ghToken},
				RedirectURL:  redirect("github"),
				Scopes:       []string{"read:user", "user:email"},
			},
			fetch: fetchGitHubIdentity(ghUser, ghEmails),
		},
	}
}

func fetchGoogleIdentity(userinfoURL string) func(context.Context, oauth2.TokenSource) (identity.ProviderIdentity, error) {
	return func(ctx context.Context, ts oauth2.TokenSource) (identity.ProviderIdentity, error) {
		var info struct {
			Sub           string `json:"sub"`
			Email         string `json:"email"`
			EmailVerified bool   `json:"email_verified"`
			Name          string `json:"name"`
		}
		if err := fetchJSON(ctx, ts, userinfoURL, &info); err != nil {
			return identity.ProviderIdentity{}, err
		}
		return identity.ProviderIdentity{
			Provider: identity.ProviderGoogle, Subject: info.Sub,
			Email: info.Email, EmailVerified: info.EmailVerified, DisplayName: info.Name,
		}, nil
	}
}

func fetchGitHubIdentity(userURL, emailsURL string) func(context.Context, oauth2.TokenSource) (identity.ProviderIdentity, error) {
	return func(ctx context.Context, ts oauth2.TokenSource) (identity.ProviderIdentity, error) {
		var user struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		}
		if err := fetchJSON(ctx, ts, userURL, &user); err != nil {
			return identity.ProviderIdentity{}, err
		}
		var emails []struct {
			Email    string `json:"email"`
			Primary  bool   `json:"primary"`
			Verified bool   `json:"verified"`
		}
		if err := fetchJSON(ctx, ts, emailsURL, &emails); err != nil {
			return identity.ProviderIdentity{}, err
		}
		pid := identity.ProviderIdentity{
			Provider:    identity.ProviderGitHub,
			Subject:     strconv.FormatInt(user.ID, 10),
			DisplayName: user.Name,
		}
		for _, e := range emails {
			if e.Primary {
				pid.Email, pid.EmailVerified = e.Email, e.Verified
				break
			}
		}
		return pid, nil
	}
}

func fetchJSON(ctx context.Context, ts oauth2.TokenSource, rawURL string, out any) error {
	client := oauth2.NewClient(ctx, ts)
	resp, err := client.Get(rawURL)
	if err != nil {
		return fmt.Errorf("fetch %s: %w", rawURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch %s: status %d", rawURL, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode %s: %w", rawURL, err)
	}
	return nil
}

// handleAuthStart begins the authorization-code flow (FR-015).
func (a *app) handleAuthStart(c *gin.Context) {
	provider, ok := a.providers[c.Param("provider")]
	if !ok {
		writeError(c, http.StatusNotFound, "unknown_provider", "Sign-in is available with Google or GitHub.")
		return
	}
	state, err := a.states.Issue(c.Request.Context(), c.Param("provider"))
	if err != nil {
		a.logger.Error("issue oauth state failed", "error", err)
		a.redirectAuthError(c, c.Param("provider"), "server_error")
		return
	}
	c.Redirect(http.StatusFound, provider.conf.AuthCodeURL(state))
}

// handleAuthCallback completes the flow: every failure mode redirects to the
// web error surface with a specific reason the UI renders in plain language
// with retry — and, for provider trouble, the alternative provider
// suggestion (FR-017/FR-018).
func (a *app) handleAuthCallback(c *gin.Context) {
	providerName := c.Param("provider")
	provider, ok := a.providers[providerName]
	if !ok {
		writeError(c, http.StatusNotFound, "unknown_provider", "Sign-in is available with Google or GitHub.")
		return
	}
	ctx := c.Request.Context()

	if errParam := c.Query("error"); errParam != "" {
		reason := "provider_error"
		if errParam == "access_denied" {
			reason = "cancelled"
		}
		a.redirectAuthError(c, providerName, reason)
		return
	}

	stateVal, ok, err := a.states.Consume(ctx, c.Query("state"))
	if err != nil {
		a.logger.Error("consume oauth state failed", "error", err)
		a.redirectAuthError(c, providerName, "server_error")
		return
	}
	if !ok || stateVal != providerName {
		a.redirectAuthError(c, providerName, "state_mismatch")
		return
	}

	code := c.Query("code")
	if code == "" {
		a.redirectAuthError(c, providerName, "provider_error")
		return
	}
	token, err := provider.conf.Exchange(ctx, code)
	if err != nil {
		a.logger.Warn("oauth exchange failed", "provider", providerName, "error", err)
		a.redirectAuthError(c, providerName, "provider_error")
		return
	}

	pid, err := provider.fetch(ctx, provider.conf.TokenSource(ctx, token))
	if err != nil {
		a.logger.Warn("identity fetch failed", "provider", providerName, "error", err)
		a.redirectAuthError(c, providerName, "provider_error")
		return
	}

	account, created, err := identity.SignIn(ctx, a.accounts, pid)
	switch {
	case errors.Is(err, identity.ErrEmailUnverified):
		a.redirectAuthError(c, providerName, "email_unverified")
		return
	case errors.Is(err, identity.ErrAccountDisabled):
		a.redirectAuthError(c, providerName, "account_disabled")
		return
	case err != nil:
		a.logger.Error("sign-in failed", "provider", providerName, "error", err)
		a.redirectAuthError(c, providerName, "server_error")
		return
	}

	sessionToken, err := a.sessions.Create(ctx, account.ID)
	if err != nil {
		a.logger.Error("create session failed", "error", err)
		a.redirectAuthError(c, providerName, "server_error")
		return
	}
	if err := a.setSessionCookies(c, sessionToken); err != nil {
		a.logger.Error("set cookies failed", "error", err)
		a.redirectAuthError(c, providerName, "server_error")
		return
	}

	// First sign-in and returning sign-in both land on the dashboard; the
	// dashboard's empty state provides the obvious next step (FR-016).
	_ = created
	c.Redirect(http.StatusFound, a.cfg.OAuthRedirectBase+"/dashboard")
}

func (a *app) redirectAuthError(c *gin.Context, provider, reason string) {
	q := url.Values{"provider": {provider}, "reason": {reason}}
	c.Redirect(http.StatusFound, a.cfg.OAuthRedirectBase+"/auth/error?"+q.Encode())
}

// handleLogout revokes the current session (FR-042). CSRF-guarded.
func (a *app) handleLogout(c *gin.Context) {
	if token, err := c.Cookie(sessionCookieName); err == nil && token != "" {
		if err := a.sessions.Revoke(c.Request.Context(), token); err != nil {
			a.logger.Error("logout revoke failed", "error", err)
			writeError(c, http.StatusInternalServerError, "internal", "Sign-out didn't complete. Please try again.")
			return
		}
	}
	a.clearSessionCookies(c)
	c.Status(http.StatusNoContent)
}

// authBody is the request shape for register and login (FR-001/006).
type authBody struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Human-readable error messages for the email/password auth surface
// (contracts/apid-auth.md). Specific per FR-012's "helpful without enabling
// enumeration" rule: bad email format, weak password, and duplicate email are
// distinct; the login credential mismatch stays generic.
const (
	msgBadEmail        = "That doesn't look like a valid email address. It needs an @ and a domain with a dot."
	msgPwTooShort      = "Passwords must be at least 8 characters."
	msgPwNoClasses     = "Passwords must use at least two of: lowercase, uppercase, digits, symbols."
	msgPwTooLong       = "Passwords must be at most 1024 characters."
	msgEmailTaken      = "An account with that email already exists. Sign in instead?"
	msgInvalidCreds    = "That email and password combination didn't match an account."
	msgAccountDisabled = "That account is disabled. Contact the operator if you believe this is a mistake."
)

// handleRegister creates a password-bearing account or attaches a password to
// an existing OAuth-only account (FR-001, FR-004, Q3), then establishes a
// session. The plain-text password never appears in any response or log
// (FR-005, SC-004). CSRF-guarded (session-establishing, unsafe method).
func (a *app) handleRegister(c *gin.Context) {
	var body authBody
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "bad_request", "Send an email and a password.")
		return
	}
	email, err := identity.ValidateEmail(body.Email, a.cfg.EmailAllowLocalhost)
	if err != nil {
		writeEmailError(c, err)
		return
	}

	account, _, err := identity.RegisterOrAttach(c.Request.Context(), a.accounts, email, body.Password)
	switch {
	case err == nil:
		// fall through to session establishment
	case isPasswordErrorWithCode(c, err):
		return
	case errors.Is(err, identity.ErrEmailTaken):
		writeError(c, http.StatusConflict, "email_taken", msgEmailTaken)
		return
	case errors.Is(err, identity.ErrAccountDisabled):
		writeError(c, http.StatusForbidden, "account_disabled", msgAccountDisabled)
		return
	default:
		a.logger.Error("register failed", "error", err)
		writeError(c, http.StatusInternalServerError, "internal", "Registration didn't complete. Please try again.")
		return
	}

	if err := a.establishSession(c, account.ID); err != nil {
		writeError(c, http.StatusInternalServerError, "internal", "Registration didn't complete. Please try again.")
		return
	}
	a.logger.Info("register", "outcome", "created_or_attached", "account", account.ID)
	c.JSON(http.StatusCreated, gin.H{"account": gin.H{
		"email":      account.Email,
		"created_at": account.CreatedAt,
	}})
}

// handleLogin authenticates an email/password pair (FR-006) and establishes a
// session. The unregistered-email and wrong-password cases are deliberately
// indistinguishable in wording and timing (FR-008/009/012, ADR-010): both
// return the generic invalid_credentials message, and the unregistered-email
// path runs a dummy bcrypt compare so its timing matches a real verify.
// Failed attempts are rate-limited per email (FR-013).
func (a *app) handleLogin(c *gin.Context) {
	var body authBody
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "bad_request", "Send an email and a password.")
		return
	}
	email, err := identity.ValidateEmail(body.Email, a.cfg.EmailAllowLocalhost)
	if err != nil {
		writeEmailError(c, err)
		return
	}

	// Rate limit BEFORE the bcrypt path so a guessing attacker is throttled
	// regardless of outcome (FR-013). Keyed by normalized email.
	allowed, retryAfter, err := a.loginLimiter.Allow(c.Request.Context(), email, time.Now().UTC())
	if err != nil {
		a.logger.Error("login rate limit check failed", "error", err)
		writeError(c, http.StatusInternalServerError, "internal", "Sign-in didn't complete. Please try again.")
		return
	}
	if !allowed {
		writeRateLimited(c, retryAfter)
		return
	}

	account, ok, err := identity.Authenticate(c.Request.Context(), a.accounts, email, body.Password)
	if err != nil {
		a.logger.Error("authenticate failed", "error", err)
		writeError(c, http.StatusInternalServerError, "internal", "Sign-in didn't complete. Please try again.")
		return
	}
	if !ok || account.Status == identity.AccountDisabled {
		// Generic, enumeration-resistant failure (FR-008/009/012).
		a.logger.Info("login", "outcome", "failed_generic", "account", account.ID)
		writeError(c, http.StatusUnauthorized, "invalid_credentials", msgInvalidCreds)
		return
	}

	if err := a.establishSession(c, account.ID); err != nil {
		writeError(c, http.StatusInternalServerError, "internal", "Sign-in didn't complete. Please try again.")
		return
	}
	a.logger.Info("login", "outcome", "success", "account", account.ID)
	c.JSON(http.StatusOK, gin.H{"account": gin.H{
		"email":      account.Email,
		"created_at": account.CreatedAt,
	}})
}

// establishSession mints a session and installs the session + CSRF cookies.
// Shared by register and login (FR-010, ADR-006).
func (a *app) establishSession(c *gin.Context, accountID int64) error {
	sessionToken, err := a.sessions.Create(c.Request.Context(), accountID)
	if err != nil {
		a.logger.Error("create session failed", "error", err)
		return err
	}
	return a.setSessionCookies(c, sessionToken)
}

// writeEmailError maps a coded email-format failure to the 400 bad_email_format
// response with the contract's human-readable message (FR-002/007).
func writeEmailError(c *gin.Context, err error) {
	writeError(c, http.StatusBadRequest, "bad_email_format", msgBadEmail)
}

// isPasswordErrorWithCode maps a coded password-strength failure to the
// 400 weak_password_<code> response with a specific message (FR-003). Returns
// true when the error was a password-strength failure (and the response has
// been written).
func isPasswordErrorWithCode(c *gin.Context, err error) bool {
	code, ok := identity.IsPasswordError(err)
	if !ok {
		return false
	}
	msg := msgPwNoClasses
	switch code {
	case identity.PasswordTooShort:
		msg = msgPwTooShort
	case identity.PasswordTooLong:
		msg = msgPwTooLong
	}
	writeError(c, http.StatusBadRequest, "weak_password_"+code, msg)
	return true
}

// writeRateLimited renders the 429 rate_limited response with a concrete
// Retry-After (FR-013).
func writeRateLimited(c *gin.Context, retryAfter time.Duration) {
	mins := int(retryAfter.Minutes())
	if mins < 1 {
		mins = 1
	}
	c.Header("Retry-After", strconv.Itoa(int(retryAfter.Round(time.Second).Seconds())))
	writeError(c, http.StatusTooManyRequests, "rate_limited",
		"Slow down — you can try again in "+strconv.Itoa(mins)+" minute(s).")
}
