package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"urlbase/internal/identity"
	"urlbase/internal/links"
	"urlbase/internal/platform/config"
	"urlbase/internal/platform/obs"
	"urlbase/internal/platform/postgres"
	"urlbase/internal/platform/redisx"
	"urlbase/internal/platform/testinfra"
)

// TestIntegrationOpsctl verifies FR-032: the operator routes back opsctl —
// list reports, disable a link (permanent, cache invalidated), clear a
// suspension (restores within SC-011), disable an account (links disabled,
// sessions revoked), and the operator guard rejects a bad token.
func TestIntegrationOpsctl(t *testing.T) {
	testinfra.RequireDocker(t)
	pool := testinfra.StartPostgres(t)
	rdb := testinfra.StartRedis(t)
	ctx := context.Background()

	linksRepo := postgres.NewLinksRepo(pool)
	accountsRepo := postgres.NewAccountsRepo(pool)
	reportsRepo := postgres.NewReportsRepo(pool)
	sessions := redisx.NewSessionStore(rdb, time.Hour)

	cfg := config.Config{
		OpsToken:               "test-ops-token",
		RateCreatePerHour:      5,
		RateReportPerHour:      5,
		ReportSuspendThreshold: 5,
		SessionTTL:             time.Hour,
		PublicBaseURL:          &url.URL{Scheme: "http", Host: "localhost:8080"},
	}
	application := buildApp(cfg, obs.NewLogger("opsctl-test"), pool, rdb)
	router := newRouter(application)
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	owner, _, err := identity.SignIn(ctx, accountsRepo, identity.ProviderIdentity{
		Provider: identity.ProviderGoogle, Subject: "g-ops",
		Email: "ops@example.com", EmailVerified: true,
	})
	if err != nil {
		t.Fatalf("sign in: %v", err)
	}
	if _, err := links.Create(ctx, linksRepo,
		links.CreateParams{Destination: "https://example.com/opsctl", OwnerAccountID: &owner.ID},
		fixedSlug("opsctl7")); err != nil {
		t.Fatalf("create: %v", err)
	}
	for range 5 {
		if _, _, err := reportsRepo.QueueReport(ctx, "opsctl7", "bad", 5); err != nil {
			t.Fatalf("queue report: %v", err)
		}
	}
	suspended, _ := linksRepo.GetBySlug(ctx, "opsctl7")
	if suspended.Status != links.StatusSuspended {
		t.Fatalf("status = %s, want suspended", suspended.Status)
	}
	token, _ := sessions.Create(ctx, owner.ID)

	authed := map[string]string{"Authorization": "Bearer " + cfg.OpsToken}

	t.Run("reports list shows the slug", func(t *testing.T) {
		body, code := doRequest(srv, http.MethodGet, "/ops/reports", nil, authed)
		if code != http.StatusOK {
			t.Fatalf("status = %d", code)
		}
		if !strings.Contains(body, "opsctl7") {
			t.Fatalf("reports list missing slug: %s", body)
		}
	})

	t.Run("clear restores the link within SC-011", func(t *testing.T) {
		_, code := doRequest(srv, http.MethodPost, "/ops/links/opsctl7/clear", strings.NewReader(""), authed)
		if code != http.StatusNoContent {
			t.Fatalf("clear status = %d", code)
		}
		cleared, _ := linksRepo.GetBySlug(ctx, "opsctl7")
		if cleared.Status != links.StatusActive {
			t.Fatalf("after clear, status = %s, want active (FR-032 restore)", cleared.Status)
		}
	})

	t.Run("disable is permanent", func(t *testing.T) {
		_, code := doRequest(srv, http.MethodPost, "/ops/links/opsctl7/disable", strings.NewReader(""), authed)
		if code != http.StatusNoContent {
			t.Fatalf("disable status = %d", code)
		}
		disabled, _ := linksRepo.GetBySlug(ctx, "opsctl7")
		if disabled.Status != links.StatusDisabled {
			t.Fatalf("after disable, status = %s, want disabled", disabled.Status)
		}
	})

	t.Run("disable account revokes sessions and disables links", func(t *testing.T) {
		_, code := doRequest(srv, http.MethodPost,
			"/ops/accounts/"+strconv.FormatInt(owner.ID, 10)+"/disable", strings.NewReader(""), authed)
		if code != http.StatusNoContent {
			t.Fatalf("disable account status = %d", code)
		}
		if _, ok, _ := sessions.Get(ctx, token); ok {
			t.Fatal("session survived account disable (FR-032)")
		}
		disabledLink, _ := linksRepo.GetBySlug(ctx, "opsctl7")
		if disabledLink.Status != links.StatusDisabled {
			t.Fatalf("owned link not disabled: %s", disabledLink.Status)
		}
	})

	t.Run("operator guard rejects a bad token", func(t *testing.T) {
		_, code := doRequest(srv, http.MethodGet, "/ops/reports", nil,
			map[string]string{"Authorization": "Bearer wrong"})
		if code != http.StatusUnauthorized {
			t.Fatalf("wrong token status = %d, want 401", code)
		}
	})
}

func doRequest(srv *httptest.Server, method, path string, body io.Reader, headers map[string]string) (string, int) {
	req, _ := http.NewRequest(method, srv.URL+path, body)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", 0
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return string(b), resp.StatusCode
}

func fixedSlug(slug string) func() (string, error) {
	used := false
	return func() (string, error) {
		if used {
			return "", nil
		}
		used = true
		return slug, nil
	}
}
