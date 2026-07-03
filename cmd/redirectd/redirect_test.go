package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"urlbase/internal/links"
	"urlbase/internal/platform/cache"
	"urlbase/internal/platform/obs"
)

type stubResolver struct {
	entries map[string]*cache.Entry
	calls   []string
}

func (s *stubResolver) Resolve(_ context.Context, slug string) (*cache.Entry, string, error) {
	s.calls = append(s.calls, slug)
	return s.entries[slug], "stub", nil
}

func newTestServer(t *testing.T, entries map[string]*cache.Entry) (*httptest.Server, *stubResolver) {
	t.Helper()
	res := &stubResolver{entries: entries}
	router := newRouter(routerDeps{
		Resolver: res,
		Logger:   obs.NewLogger("redirectd-test"),
		Metrics:  newMetrics(obs.NewRegistry()),
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv, res
}

func get(t *testing.T, srv *httptest.Server, path string) *http.Response {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func body(t *testing.T, resp *http.Response) string {
	t.Helper()
	var sb strings.Builder
	if _, err := copyBody(&sb, resp); err != nil {
		t.Fatalf("read body: %v", err)
	}
	return sb.String()
}

// TestRedirectContract pins the redirectd HTTP contract: 302 (never 301),
// Cache-Control, never Set-Cookie, noindex everywhere, and the five distinct
// gone pages with correct status codes (FR-012/FR-013, ADR-004, R3).
func TestRedirectContract(t *testing.T) {
	past := time.Now().UTC().Add(-time.Hour)
	future := time.Now().UTC().Add(time.Hour)
	// All stub slugs must be alphabet-valid (no i/l/o/0/1) or ValidSlug
	// short-circuits them to the never-existed page before the resolver.
	entries := map[string]*cache.Entry{
		"acty777": {Destination: "https://example.com/dest?a=1", Status: links.StatusActive},
		"actfut7": {Destination: "https://example.com/f", Status: links.StatusActive, ExpiresAt: &future},
		"expry77": {Destination: "https://example.com/e", Status: links.StatusActive, ExpiresAt: &past},
		"deacted": {Destination: "https://example.com/d", Status: links.StatusDeactivated},
		"erased7": {Status: links.StatusDeleted},
		"suspnd7": {Destination: "https://example.com/s", Status: links.StatusSuspended},
		"banned7": {Destination: "https://example.com/x", Status: links.StatusDisabled},
	}
	srv, res := newTestServer(t, entries)

	t.Run("active link redirects with 302 and honest cache headers", func(t *testing.T) {
		for _, slug := range []string{"acty777", "actfut7"} {
			resp := get(t, srv, "/"+slug)
			if resp.StatusCode != http.StatusFound {
				t.Fatalf("status = %d, want 302 (ADR-004: never 301)", resp.StatusCode)
			}
			if loc := resp.Header.Get("Location"); loc != entries[slug].Destination {
				t.Fatalf("Location = %q, want %q", loc, entries[slug].Destination)
			}
			cc := resp.Header.Get("Cache-Control")
			if !strings.Contains(cc, "no-cache") || !strings.Contains(cc, "private") {
				t.Fatalf("Cache-Control = %q, want private + no-cache (ADR-004)", cc)
			}
		}
	})

	t.Run("gone states are distinct with correct semantics", func(t *testing.T) {
		tests := []struct {
			slug       string
			wantStatus int
			wantMarker string
		}{
			{"zzzzzzz", http.StatusNotFound, "never existed"},
			{"deacted", http.StatusNotFound, "deactivated"},
			{"expry77", http.StatusGone, "expired"},
			{"erased7", http.StatusGone, "deleted"},
			{"suspnd7", http.StatusNotFound, "unavailable"},
			{"banned7", http.StatusNotFound, "unavailable"},
		}
		bodies := map[string]string{}
		for _, tt := range tests {
			resp := get(t, srv, "/"+tt.slug)
			if resp.StatusCode != tt.wantStatus {
				t.Errorf("GET /%s status = %d, want %d (FR-013/R3)", tt.slug, resp.StatusCode, tt.wantStatus)
			}
			b := body(t, resp)
			if !strings.Contains(strings.ToLower(b), tt.wantMarker) {
				t.Errorf("GET /%s body lacks marker %q — pages must be distinct and human-readable", tt.slug, tt.wantMarker)
			}
			bodies[tt.slug] = b
		}
		if bodies["deacted"] == bodies["zzzzzzz"] || bodies["expry77"] == bodies["erased7"] {
			t.Error("gone pages are not distinct (FR-013)")
		}
		// Suspended and disabled links never reveal their destination.
		for _, slug := range []string{"suspnd7", "banned7"} {
			if strings.Contains(bodies[slug], "example.com") {
				t.Errorf("unavailable page for %s leaks the destination", slug)
			}
		}
	})

	t.Run("no cookies ever, noindex everywhere", func(t *testing.T) {
		for _, path := range []string{"/acty777", "/zzzzzzz", "/expry77", "/erased7"} {
			resp := get(t, srv, path)
			if sc := resp.Header.Values("Set-Cookie"); len(sc) > 0 {
				t.Fatalf("GET %s set cookies %v (FR-012 forbids)", path, sc)
			}
			if xr := resp.Header.Get("X-Robots-Tag"); !strings.Contains(xr, "noindex") {
				t.Fatalf("GET %s X-Robots-Tag = %q, want noindex (SC-006)", path, xr)
			}
		}
	})

	t.Run("malformed slugs short-circuit without a lookup", func(t *testing.T) {
		before := len(res.calls)
		for _, path := range []string{"/bad_slug", "/UPPER77", "/toolong88", "/ab", "/with0zero"} {
			resp := get(t, srv, path)
			if resp.StatusCode != http.StatusNotFound {
				t.Errorf("GET %s status = %d, want 404", path, resp.StatusCode)
			}
		}
		if len(res.calls) != before {
			t.Errorf("malformed slugs reached the resolver: %v", res.calls[before:])
		}
	})
}
