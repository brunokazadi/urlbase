package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"urlbase/internal/platform/config"
	"urlbase/internal/platform/obs"
	"urlbase/internal/platform/postgres"
	"urlbase/internal/platform/testinfra"
)

// fakeProvider simulates an OAuth provider's token + identity endpoints so
// no test ever touches Google or GitHub (Constitution III).
type fakeProvider struct {
	srv *httptest.Server
	// google-shape userinfo
	userinfo map[string]any
	// github-shape /user and /emails
	githubUser   map[string]any
	githubEmails []map[string]any
}

func newFakeProvider(t *testing.T) *fakeProvider {
	t.Helper()
	f := &fakeProvider{}
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "fake-access-token", "token_type": "bearer",
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(f.userinfo)
	})
	mux.HandleFunc("/user", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(f.githubUser)
	})
	mux.HandleFunc("/emails", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(f.githubEmails)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

type authHarness struct {
	apid     *httptest.Server
	client   *http.Client
	fake     *fakeProvider
	accounts *postgres.AccountsRepo
	cfg      config.Config
}

func newAuthHarness(t *testing.T) *authHarness {
	t.Helper()
	testinfra.RequireDocker(t)
	pool := testinfra.StartPostgres(t)
	rdb := testinfra.StartRedis(t)
	fake := newFakeProvider(t)

	base, _ := url.Parse("http://localhost:8080")
	cfg := config.Config{
		PublicBaseURL:      base,
		GoogleClientID:     "test-google", // nolint: test credentials
		GoogleClientSecret: "secret",
		GitHubClientID:     "test-github",
		GitHubClientSecret: "secret",
		OAuthRedirectBase:  "http://web.test",
		OAuthOverrideBase:  fake.srv.URL,
		RateCreatePerHour:  5, RateReportPerHour: 5, ReportSuspendThreshold: 5,
		RateLoginPerHour:    5,
		EmailAllowLocalhost: true,
		SessionTTL:          3600e9,
		CookieSecure:        false,
	}

	application := buildApp(cfg, obs.NewLogger("apid-test"), pool, rdb)
	apid := httptest.NewServer(newRouter(application))
	t.Cleanup(apid.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return &authHarness{apid: apid, client: client, fake: fake,
		accounts: postgres.NewAccountsRepo(pool), cfg: cfg}
}

// startFlow hits /auth/{provider}/start and extracts the state parameter.
func (h *authHarness) startFlow(t *testing.T, provider string) string {
	t.Helper()
	resp, err := h.client.Get(h.apid.URL + "/auth/" + provider + "/start")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("start status = %d, want 302 to the provider", resp.StatusCode)
	}
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("start location: %v", err)
	}
	state := loc.Query().Get("state")
	if state == "" {
		t.Fatal("authorization URL carries no state nonce")
	}
	return state
}

func (h *authHarness) callback(t *testing.T, provider, query string) *http.Response {
	t.Helper()
	resp, err := h.client.Get(h.apid.URL + "/auth/" + provider + "/callback?" + query)
	if err != nil {
		t.Fatalf("callback: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestIntegrationOAuthFlows(t *testing.T) {
	h := newAuthHarness(t)
	ctx := context.Background()

	t.Run("google sign-in creates account, sets httpOnly session, lands on dashboard", func(t *testing.T) {
		h.fake.userinfo = map[string]any{
			"sub": "g-sub-1", "email": "Person@Example.com", "email_verified": true, "name": "Person",
		}
		state := h.startFlow(t, "google")
		resp := h.callback(t, "google", "code=ok&state="+state)

		if resp.StatusCode != http.StatusFound {
			t.Fatalf("callback status = %d, want 302", resp.StatusCode)
		}
		if loc := resp.Header.Get("Location"); loc != h.cfg.OAuthRedirectBase+"/dashboard" {
			t.Fatalf("callback redirects to %q, want the dashboard (FR-016)", loc)
		}
		var sessionCookie string
		for _, sc := range resp.Header.Values("Set-Cookie") {
			if strings.HasPrefix(sc, "urlbase_session=") {
				sessionCookie = sc
			}
		}
		if sessionCookie == "" {
			t.Fatal("no session cookie set")
		}
		if !strings.Contains(sessionCookie, "HttpOnly") || !strings.Contains(sessionCookie, "SameSite=Lax") {
			t.Fatalf("session cookie lacks HttpOnly/SameSite=Lax (ADR-006): %s", sessionCookie)
		}

		acct, err := h.accounts.FindByEmail(ctx, "person@example.com")
		if err != nil || acct == nil {
			t.Fatalf("account not created: (%+v, %v)", acct, err)
		}

		// The session authenticates /api/me.
		me, err := h.client.Get(h.apid.URL + "/api/me")
		if err != nil || me.StatusCode != http.StatusOK {
			t.Fatalf("GET /api/me = %v, %v", me.StatusCode, err)
		}
		_ = me.Body.Close()
	})

	t.Run("same verified email via github reaches the same account (FR-019)", func(t *testing.T) {
		h.fake.githubUser = map[string]any{"id": float64(777), "name": "Person GH"}
		h.fake.githubEmails = []map[string]any{
			{"email": "person@example.com", "primary": true, "verified": true},
		}
		state := h.startFlow(t, "github")
		resp := h.callback(t, "github", "code=ok&state="+state)
		if resp.StatusCode != http.StatusFound || !strings.HasSuffix(resp.Header.Get("Location"), "/dashboard") {
			t.Fatalf("github callback = %d → %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		acct, err := h.accounts.FindByEmail(ctx, "person@example.com")
		if err != nil || acct == nil {
			t.Fatalf("account lookup: (%v, %v)", acct, err)
		}
		if acct.GitHubID == nil || *acct.GitHubID != "777" {
			t.Fatal("github identity not attached to the existing account (FR-019)")
		}
	})

	t.Run("cancelled sign-in explains and offers retry (FR-017)", func(t *testing.T) {
		state := h.startFlow(t, "google")
		resp := h.callback(t, "google", "error=access_denied&state="+state)
		loc := resp.Header.Get("Location")
		if !strings.Contains(loc, "reason=cancelled") || !strings.Contains(loc, "provider=google") {
			t.Fatalf("cancel redirects to %q, want reason=cancelled&provider=google", loc)
		}
	})

	t.Run("state mismatch is refused", func(t *testing.T) {
		resp := h.callback(t, "google", "code=ok&state=forged-state")
		if !strings.Contains(resp.Header.Get("Location"), "reason=state_mismatch") {
			t.Fatalf("forged state → %q, want reason=state_mismatch", resp.Header.Get("Location"))
		}
	})

	t.Run("unverified provider email is refused (FR-019)", func(t *testing.T) {
		h.fake.userinfo = map[string]any{
			"sub": "g-sub-2", "email": "shady@example.com", "email_verified": false,
		}
		state := h.startFlow(t, "google")
		resp := h.callback(t, "google", "code=ok&state="+state)
		if !strings.Contains(resp.Header.Get("Location"), "reason=email_unverified") {
			t.Fatalf("unverified email → %q, want reason=email_unverified", resp.Header.Get("Location"))
		}
		if acct, _ := h.accounts.FindByEmail(ctx, "shady@example.com"); acct != nil {
			t.Fatal("account created despite unverified email")
		}
	})

	t.Run("logout revokes the session (FR-042)", func(t *testing.T) {
		// Re-establish a session first.
		h.fake.userinfo = map[string]any{
			"sub": "g-sub-1", "email": "person@example.com", "email_verified": true,
		}
		state := h.startFlow(t, "google")
		h.callback(t, "google", "code=ok&state="+state)

		// Logout needs the CSRF token double-submitted.
		req, _ := http.NewRequest(http.MethodPost, h.apid.URL+"/auth/logout", nil)
		attachCSRF(t, h, req)
		resp, err := h.client.Do(req)
		if err != nil || resp.StatusCode != http.StatusNoContent {
			t.Fatalf("logout = %v, %v", resp.StatusCode, err)
		}
		_ = resp.Body.Close()

		me, err := h.client.Get(h.apid.URL + "/api/me")
		if err != nil {
			t.Fatalf("me after logout: %v", err)
		}
		defer func() { _ = me.Body.Close() }()
		if me.StatusCode != http.StatusUnauthorized {
			t.Fatalf("GET /api/me after logout = %d, want 401", me.StatusCode)
		}
	})
}

// attachCSRF copies the double-submit token from the cookie jar to the header.
func attachCSRF(t *testing.T, h *authHarness, req *http.Request) {
	t.Helper()
	u, _ := url.Parse(h.apid.URL)
	for _, c := range h.client.Jar.Cookies(u) {
		if c.Name == "urlbase_csrf" {
			req.Header.Set("X-CSRF-Token", c.Value)
			return
		}
	}
	t.Fatal("no CSRF cookie in jar")
}
