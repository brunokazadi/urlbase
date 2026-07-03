package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"urlbase/internal/identity"
	"urlbase/internal/platform/config"
	"urlbase/internal/platform/postgres"
	"urlbase/internal/platform/testinfra"
)

// passwordAuthHarness is like authHarness but the logger captures output so
// the no-plain-text assertion (SC-004) can grep it.
type passwordAuthHarness struct {
	apid     *httptest.Server
	client   *http.Client
	accounts *postgres.AccountsRepo
	logBuf   *bytes.Buffer
}

func newPasswordAuthHarness(t *testing.T) *passwordAuthHarness {
	t.Helper()
	testinfra.RequireDocker(t)
	pool := testinfra.StartPostgres(t)
	rdb := testinfra.StartRedis(t)

	cfg := config.Config{
		PublicBaseURL:      mustBaseURL(t, "http://localhost:8080"),
		GoogleClientID:     "test-google",
		GoogleClientSecret: "secret",
		GitHubClientID:     "test-github",
		GitHubClientSecret: "secret",
		OAuthRedirectBase:  "http://web.test",
		OAuthOverrideBase:  "http://localhost:9999", // unused by password flows
		RateCreatePerHour:  5, RateReportPerHour: 5, ReportSuspendThreshold: 5,
		RateLoginPerHour:    5,
		EmailAllowLocalhost: true,
		SessionTTL:          3600 * time.Second,
		CookieSecure:        false,
	}

	logBuf := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	application := buildApp(cfg, logger, pool, rdb)
	apid := httptest.NewServer(newRouter(application))
	t.Cleanup(apid.Close)

	jar := newJar(t)
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return &passwordAuthHarness{apid: apid, client: client,
		accounts: postgres.NewAccountsRepo(pool), logBuf: logBuf}
}

func newJar(t *testing.T) *cookiejar.Jar {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	return jar
}

func mustBaseURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	return u
}

// freshClient returns a new client with an empty cookie jar, simulating a
// returning visitor on a fresh (unauthenticated) session. Login is the
// recurring action and happens before the user is signed in, so CSRF does
// not apply; reusing the post-register client would trip the CSRF guard.
func (h *passwordAuthHarness) freshClient(t *testing.T) *http.Client {
	t.Helper()
	jar := newJar(t)
	return &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func (h *passwordAuthHarness) postAuthWith(t *testing.T, client *http.Client, path, email, password string) *http.Response {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req, _ := http.NewRequest(http.MethodPost, h.apid.URL+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	return resp
}

func (h *passwordAuthHarness) postAuth(t *testing.T, path, email, password string) *http.Response {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req, _ := http.NewRequest(http.MethodPost, h.apid.URL+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	return resp
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	_ = resp.Body.Close()
	return string(b)
}

// TestIntegrationPasswordRegister covers the register endpoint (FR-001..004).
// Each subtest uses a fresh client: a visitor registering is not signed in,
// so reusing the post-register client (which carries a session) would trip
// the CSRF guard.
func TestIntegrationPasswordRegister(t *testing.T) {
	h := newPasswordAuthHarness(t)
	ctx := context.Background()

	t.Run("valid registration creates an account and sets a session cookie", func(t *testing.T) {
		resp := h.postAuthWith(t, h.freshClient(t), "/auth/register", "me@example.com", "correct-horse-7")
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("register status = %d, want 201 (body=%s)", resp.StatusCode, readBody(t, resp))
		}
		var got struct {
			Account struct {
				Email string `json:"email"`
			} `json:"account"`
		}
		if err := json.Unmarshal([]byte(readBody(t, resp)), &got); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if got.Account.Email != "me@example.com" {
			t.Fatalf("email = %q", got.Account.Email)
		}
		if !hasCookie(resp, "urlbase_session") {
			t.Fatal("no session cookie set on register (FR-001)")
		}

		// The stored row holds a bcrypt hash, not the plain-text password.
		acct, err := h.accounts.FindByEmail(ctx, "me@example.com")
		if err != nil || acct == nil {
			t.Fatalf("account not created: (%v, %v)", acct, err)
		}
		if acct.PasswordHash == nil || strings.Contains(*acct.PasswordHash, "correct-horse-7") {
			t.Fatal("stored password_hash is missing or contains plain-text (FR-005)")
		}
	})

	t.Run("bad email format is a specific 400 (FR-002)", func(t *testing.T) {
		resp := h.postAuthWith(t, h.freshClient(t), "/auth/register", "not-an-email", "correct-horse-7")
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", resp.StatusCode)
		}
		if code := errorCode(t, resp); code != "bad_email_format" {
			t.Fatalf("code = %q, want bad_email_format", code)
		}
	})

	t.Run("weak password is a specific 400 (FR-003)", func(t *testing.T) {
		resp := h.postAuthWith(t, h.freshClient(t), "/auth/register", "weak@example.com", "short")
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", resp.StatusCode)
		}
		if code := errorCode(t, resp); code != "weak_password_too_short" {
			t.Fatalf("code = %q, want weak_password_too_short", code)
		}
	})

	t.Run("duplicate email with a password is 409 email_taken (FR-004)", func(t *testing.T) {
		// me@example.com already registered in the first subtest.
		resp := h.postAuthWith(t, h.freshClient(t), "/auth/register", "me@example.com", "another-password-1")
		if resp.StatusCode != http.StatusConflict {
			t.Fatalf("status = %d, want 409", resp.StatusCode)
		}
		if code := errorCode(t, resp); code != "email_taken" {
			t.Fatalf("code = %q, want email_taken", code)
		}
	})

	t.Run("register attaches a password to an existing OAuth account (Q3)", func(t *testing.T) {
		// Seed an OAuth-only account directly.
		_, err := h.accounts.CreateFromIdentity(ctx, identity.ProviderIdentity{
			Provider: identity.ProviderGoogle, Subject: "g-attach-1",
			Email: "oauth@example.com", EmailVerified: true, DisplayName: "OAuthy",
		})
		if err != nil {
			t.Fatalf("seed oauth account: %v", err)
		}
		resp := h.postAuthWith(t, h.freshClient(t), "/auth/register", "oauth@example.com", "correct-horse-7")
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("attach register status = %d, want 201 (body=%s)", resp.StatusCode, readBody(t, resp))
		}
		acct, err := h.accounts.FindByEmail(ctx, "oauth@example.com")
		if err != nil || acct == nil {
			t.Fatalf("account lookup: %v", err)
		}
		if acct.PasswordHash == nil {
			t.Fatal("password not attached to the OAuth account (Q3)")
		}
		if acct.GoogleSub == nil || *acct.GoogleSub != "g-attach-1" {
			t.Fatal("google identity not preserved when attaching password (Q3)")
		}
	})
}

// TestIntegrationPasswordLogin covers the login endpoint (FR-006..012).
func TestIntegrationPasswordLogin(t *testing.T) {
	h := newPasswordAuthHarness(t)

	// Register a known account (this client becomes signed in; login uses a
	// fresh client to model a returning visitor on a new session).
	resp := h.postAuth(t, "/auth/register", "login@example.com", "correct-horse-7")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup register = %d (body=%s)", resp.StatusCode, readBody(t, resp))
	}
	_ = readBody(t, resp)

	t.Run("correct password logs in and sets a session (FR-006)", func(t *testing.T) {
		resp := h.postAuthWith(t, h.freshClient(t), "/auth/login", "login@example.com", "correct-horse-7")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("login status = %d, want 200 (body=%s)", resp.StatusCode, readBody(t, resp))
		}
		if !hasCookie(resp, "urlbase_session") {
			t.Fatal("no session cookie set on login")
		}
	})

	t.Run("bad email format is a specific 400 at login (FR-007)", func(t *testing.T) {
		resp := h.postAuthWith(t, h.freshClient(t), "/auth/login", "not-an-email", "correct-horse-7")
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", resp.StatusCode)
		}
		if code := errorCode(t, resp); code != "bad_email_format" {
			t.Fatalf("code = %q, want bad_email_format", code)
		}
	})

	t.Run("wrong password and unregistered email are identical (FR-008/009/012)", func(t *testing.T) {
		client := h.freshClient(t)
		wrong := h.postAuthWith(t, client, "/auth/login", "login@example.com", "wrong-password-1")
		unreg := h.postAuthWith(t, client, "/auth/login", "nobody@example.com", "correct-horse-7")

		if wrong.StatusCode != http.StatusUnauthorized || unreg.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status wrong=%d unreg=%d, want 401/401", wrong.StatusCode, unreg.StatusCode)
		}
		wrongBody := []byte(readBody(t, wrong))
		unregBody := []byte(readBody(t, unreg))

		// Byte-identical response bodies (FR-012 / SC-003).
		if !bytes.Equal(wrongBody, unregBody) {
			t.Fatalf("login failure bodies differ — enumeration leak (FR-012):\n wrong=%s\n unreg=%s",
				wrongBody, unregBody)
		}
		// Both carry the generic invalid_credentials code, not a specific one.
		if c := decodeErrorCode(t, wrongBody); c != "invalid_credentials" {
			t.Fatalf("wrong-password code = %q, want invalid_credentials", c)
		}
	})
}

// TestIntegrationLoginRateLimit: 6th failed login against one email in an hour
// returns 429 rate_limited with a concrete Retry-After (FR-013).
func TestIntegrationLoginRateLimit(t *testing.T) {
	h := newPasswordAuthHarness(t)
	// Register so the email exists; wrong password still fails generically.
	resp := h.postAuth(t, "/auth/register", "rl@example.com", "correct-horse-7")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup register = %d", resp.StatusCode)
	}
	_ = readBody(t, resp)

	// A fresh client models the attacker: not signed in, no CSRF token.
	client := h.freshClient(t)
	for i := 1; i <= 5; i++ {
		r := h.postAuthWith(t, client, "/auth/login", "rl@example.com", "wrong-password-1")
		if r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i, r.StatusCode)
		}
		_ = readBody(t, r)
	}
	sixth := h.postAuthWith(t, client, "/auth/login", "rl@example.com", "wrong-password-1")
	if sixth.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("6th attempt status = %d, want 429 (FR-013)", sixth.StatusCode)
	}
	if code := errorCode(t, sixth); code != "rate_limited" {
		t.Fatalf("6th code = %q, want rate_limited", code)
	}
	if ra := sixth.Header.Get("Retry-After"); ra == "" {
		t.Fatal("429 carries no Retry-After header (FR-013)")
	}
}

// TestIntegrationRegisterNoPlaintext: the submitted plain-text password never
// appears in any response body or log line (SC-004 / FR-005).
func TestIntegrationRegisterNoPlaintext(t *testing.T) {
	h := newPasswordAuthHarness(t)
	const secret = "unique-secret-battery-9"

	resp := h.postAuth(t, "/auth/register", "plain@example.com", secret)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register = %d (body=%s)", resp.StatusCode, readBody(t, resp))
	}
	body := readBody(t, resp)

	if strings.Contains(body, secret) {
		t.Fatal("response body contains the plain-text password (SC-004 violation)")
	}
	// Also exercise a wrong-password login so the secret flows through the
	// login path (and the dummy compare) without leaking.
	loginResp := h.postAuthWith(t, h.freshClient(t), "/auth/login", "plain@example.com", "wrong-still-not-it")
	loginBody := readBody(t, loginResp)
	if strings.Contains(loginBody, secret) {
		t.Fatal("login response body contains the plain-text password (SC-004 violation)")
	}
	if strings.Contains(h.logBuf.String(), secret) {
		t.Fatal("a log line contains the plain-text password (SC-004 violation)")
	}
}

// hasCookie reports whether the response set the named cookie.
func hasCookie(resp *http.Response, name string) bool {
	for _, c := range resp.Header.Values("Set-Cookie") {
		if strings.HasPrefix(c, name+"=") {
			return true
		}
	}
	return false
}

// errorCode reads the response body and returns the error code.
func errorCode(t *testing.T, resp *http.Response) string {
	t.Helper()
	return decodeErrorCode(t, []byte(readBody(t, resp)))
}

func decodeErrorCode(t *testing.T, body []byte) string {
	t.Helper()
	var got struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode error body %q: %v", string(body), err)
	}
	return got.Error.Code
}

// TestIntegrationPasswordLogout: a password-auth session is revoked on logout
// and the next request to a protected endpoint is 401 (FR-010/011, T025).
func TestIntegrationPasswordLogout(t *testing.T) {
	h := newPasswordAuthHarness(t)
	client := h.freshClient(t)

	// Register → signed in (session + CSRF cookies in the jar).
	resp := h.postAuthWith(t, client, "/auth/register", "out@example.com", "correct-horse-7")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register = %d (body=%s)", resp.StatusCode, readBody(t, resp))
	}
	_ = readBody(t, resp)

	// The authenticated dashboard is reachable before logout.
	me, err := client.Get(h.apid.URL + "/api/me")
	if err != nil || me.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/me before logout = %d, %v", me.StatusCode, err)
	}
	_ = me.Body.Close()

	// Logout requires the CSRF double-submit token (FR-042).
	u, _ := url.Parse(h.apid.URL)
	var csrf string
	for _, c := range client.Jar.Cookies(u) {
		if c.Name == "urlbase_csrf" {
			csrf = c.Value
		}
	}
	if csrf == "" {
		t.Fatal("no CSRF cookie in jar after register")
	}
	logoutReq, _ := http.NewRequest(http.MethodPost, h.apid.URL+"/auth/logout", nil)
	logoutReq.Header.Set("X-CSRF-Token", csrf)
	logoutResp, err := client.Do(logoutReq)
	if err != nil || logoutResp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout = %d, %v", logoutResp.StatusCode, err)
	}
	_ = readBody(t, logoutResp)

	// After logout, the protected endpoint is 401 (FR-011).
	after, err := client.Get(h.apid.URL + "/api/me")
	if err != nil {
		t.Fatalf("GET /api/me after logout: %v", err)
	}
	defer func() { _ = after.Body.Close() }()
	if after.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /api/me after logout = %d, want 401 (FR-011)", after.StatusCode)
	}
}
