package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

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
