// Package config loads service configuration from the environment.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"time"
)

// Config carries everything either service needs. Zero secrets are ever
// logged; String is deliberately not implemented.
type Config struct {
	DatabaseURL   string
	RedisURL      string
	PublicBaseURL *url.URL
	APIDAddr      string
	RedirectdAddr string

	GoogleClientID     string
	GoogleClientSecret string
	GitHubClientID     string
	GitHubClientSecret string
	OAuthRedirectBase  string
	// OAuthOverrideBase points every provider endpoint at a fake OAuth
	// server (integration tests, local e2e). Empty in production.
	OAuthOverrideBase string

	SafeBrowsingAPIKey string
	GeoIPDBPath        string
	OpsToken           string

	RateCreatePerHour      int
	RateReportPerHour      int
	ReportSuspendThreshold int
	// RateLoginPerHour caps failed login attempts per email (FR-013, R5).
	RateLoginPerHour int

	// EmailAllowLocalhost accepts user@localhost for local dev and integration
	// tests (R7). Empty/false in production.
	EmailAllowLocalhost bool

	SessionTTL   time.Duration
	CookieSecure bool
}

// Load reads configuration from the environment, applying the spec-fixed
// policy defaults (FR-010, FR-031) where unset.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:            getenv("DATABASE_URL", "postgres://urlbase:urlbase@localhost:5432/urlbase?sslmode=disable"),
		RedisURL:               getenv("REDIS_URL", "redis://localhost:6379/0"),
		APIDAddr:               getenv("APID_ADDR", ":8081"),
		RedirectdAddr:          getenv("REDIRECTD_ADDR", ":8080"),
		GoogleClientID:         os.Getenv("GOOGLE_OAUTH_CLIENT_ID"),
		GoogleClientSecret:     os.Getenv("GOOGLE_OAUTH_CLIENT_SECRET"),
		GitHubClientID:         os.Getenv("GITHUB_OAUTH_CLIENT_ID"),
		GitHubClientSecret:     os.Getenv("GITHUB_OAUTH_CLIENT_SECRET"),
		OAuthRedirectBase:      getenv("OAUTH_REDIRECT_BASE", "http://localhost:3000"),
		OAuthOverrideBase:      os.Getenv("OAUTH_OVERRIDE_BASE"),
		SafeBrowsingAPIKey:     os.Getenv("SAFE_BROWSING_API_KEY"),
		GeoIPDBPath:            getenv("GEOIP_DB_PATH", "deploy/geoip/GeoLite2-Country.mmdb"),
		OpsToken:               os.Getenv("URLBASE_OPS_TOKEN"),
		RateCreatePerHour:      5,
		RateReportPerHour:      5,
		ReportSuspendThreshold: 5,
		RateLoginPerHour:       5,
		EmailAllowLocalhost:    getenv("EMAIL_ALLOW_LOCALHOST", "false") == "true",
		SessionTTL:             30 * 24 * time.Hour,
		CookieSecure:           getenv("COOKIE_SECURE", "true") == "true",
	}

	base, err := url.Parse(getenv("PUBLIC_BASE_URL", "http://localhost:8080"))
	if err != nil || base.Host == "" {
		return Config{}, fmt.Errorf("config: PUBLIC_BASE_URL invalid: %q", os.Getenv("PUBLIC_BASE_URL"))
	}
	cfg.PublicBaseURL = base

	for name, dst := range map[string]*int{
		"RATE_CREATE_PER_HOUR":     &cfg.RateCreatePerHour,
		"RATE_REPORT_PER_HOUR":     &cfg.RateReportPerHour,
		"REPORT_SUSPEND_THRESHOLD": &cfg.ReportSuspendThreshold,
		"RATE_LOGIN_PER_HOUR":      &cfg.RateLoginPerHour,
	} {
		if v := os.Getenv(name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				return Config{}, fmt.Errorf("config: %s must be a positive integer, got %q", name, v)
			}
			*dst = n
		}
	}

	if v := os.Getenv("SESSION_TTL_DAYS"); v != "" {
		days, err := strconv.Atoi(v)
		if err != nil || days < 1 {
			return Config{}, fmt.Errorf("config: SESSION_TTL_DAYS must be a positive integer, got %q", v)
		}
		cfg.SessionTTL = time.Duration(days) * 24 * time.Hour
	}

	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
