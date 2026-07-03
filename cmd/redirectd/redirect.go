package main

import (
	"context"
	"embed"
	"html/template"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"urlbase/internal/analytics"
	"urlbase/internal/links"
	"urlbase/internal/platform/cache"
	"urlbase/internal/platform/geoip"
)

// resolver is the read-path capability this handler needs; the cache tiering
// in internal/platform/cache satisfies it (consumer-owned interface).
type resolver interface {
	Resolve(ctx context.Context, slug string) (*cache.Entry, string, error)
}

// clickEmitter records a click without delaying the redirect (FR-038). The
// analytics.Worker satisfies it.
type clickEmitter interface {
	Emit(e analytics.ClickEvent)
}

// botDetector excludes known crawlers from counts (FR-036).
type botDetector interface {
	IsBot(userAgent string) bool
}

// countryLookup derives a country code in-request; the address is never
// persisted (FR-035).
type countryLookup interface {
	Country(ip net.IP) string
}

type routerDeps struct {
	Resolver   resolver
	Logger     *slog.Logger
	Metrics    *metrics
	Emitter    clickEmitter
	Bots       botDetector
	Geo        countryLookup
	PublicHost string
}

//go:embed pages/*.html
var pageFS embed.FS

var pageTemplates = template.Must(template.ParseFS(pageFS, "pages/*.html"))

// statePage maps every non-active effective state to its distinct page and
// honest status code (FR-013, R3): 404 where the link may exist later or
// never did, 410 where it is permanently gone.
var statePage = map[links.EffectiveState]struct {
	template string
	status   int
}{
	links.StateDeactivated: {"deactivated.html", http.StatusNotFound},
	links.StateExpired:     {"expired.html", http.StatusGone},
	links.StateDeleted:     {"deleted.html", http.StatusGone},
	links.StateUnavailable: {"unavailable.html", http.StatusNotFound},
}

// newRouter builds the public redirect surface. Every response is cookie-free
// and script-free (FR-012) and carries X-Robots-Tag: noindex (SC-006).
func newRouter(deps routerDeps) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery(), noindex())
	// Slug resolution is the NoRoute fallback so static routes (healthz,
	// metrics) can never be shadowed by a slug (FR-005 defense in depth).
	router.NoRoute(handleSlug(deps))
	return router
}

func handleSlug(deps routerDeps) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := strings.Trim(c.Request.URL.Path, "/")

		// "+" suffix requests the preview page instead of the redirect
		// (FR-029). The preview shows the full destination (IDN in both
		// forms), creation date, continue, and report actions.
		preview := strings.HasSuffix(path, "+")
		slug := strings.TrimSuffix(path, "+")

		if strings.Contains(slug, "/") || !links.ValidSlug(slug) {
			renderPage(c, deps, "unknown.html", http.StatusNotFound, "unknown")
			return
		}

		entry, tier, err := deps.Resolver.Resolve(c.Request.Context(), slug)
		if err != nil {
			deps.Metrics.resolveErrors.Inc()
			deps.Logger.Error("resolve failed", "slug", slug, "error", err)
			renderPage(c, deps, "error.html", http.StatusInternalServerError, "error")
			return
		}
		if entry == nil {
			renderPage(c, deps, "unknown.html", http.StatusNotFound, "unknown")
			return
		}

		state := links.Effective(entry.Status, entry.ExpiresAt, time.Now().UTC())
		if state != links.StateActive {
			page := statePage[state]
			renderPage(c, deps, page.template, page.status, string(state))
			return
		}

		if preview {
			renderPreview(c, deps, slug, entry)
			return
		}

		// 302, never 301: a cached permanent redirect would bypass click
		// counting and the deactivation kill-switch forever (ADR-004).
		c.Header("Cache-Control", "private, no-cache")
		c.Redirect(http.StatusFound, entry.Destination)
		deps.Metrics.redirectLatency.WithLabelValues(tier).Observe(time.Since(start).Seconds())
		emitClick(c, deps, entry)
	}
}

// emitClick records a click for an active redirect. Known crawlers are
// excluded (FR-036); the visitor's address is used only in-request to derive
// a country and is never stored (FR-035). Recording never delays the
// redirect — Emit is non-blocking (FR-038, ADR-005).
func emitClick(c *gin.Context, deps routerDeps, entry *cache.Entry) {
	if deps.Emitter == nil || deps.Bots == nil {
		return
	}
	if deps.Bots.IsBot(c.GetHeader("User-Agent")) {
		return
	}
	ip := geoip.ParseIP(c.ClientIP())
	country := analytics.CountryUnknown
	if deps.Geo != nil {
		country = deps.Geo.Country(ip)
	}
	deps.Emitter.Emit(analytics.ClickEvent{
		LinkID:    entry.LinkID,
		ClickedAt: time.Now().UTC(),
		Source:    analytics.ClassifySource(c.GetHeader("Referer")),
		Country:   country,
	})
}

// renderPreview shows the inspection page (FR-029): destination in both IDN
// forms when they differ, creation date, a continue action (the bare slug),
// and a report action posting to apid. No script required.
func renderPreview(c *gin.Context, deps routerDeps, slug string, entry *cache.Entry) {
	unicode, punycode := links.DestinationForms(entry.Destination)
	data := previewData{
		Slug:         slug,
		Destination:  entry.Destination,
		UnicodeForm:  unicode,
		PunycodeForm: punycode,
		IDNDiffers:   unicode != punycode,
		CreatedAt:    entry.CreatedAt,
	}
	c.Status(http.StatusOK)
	c.Header("Content-Type", "text/html; charset=utf-8")
	if err := pageTemplates.ExecuteTemplate(c.Writer, "preview.html", data); err != nil {
		deps.Logger.Error("render preview failed", "slug", slug, "error", err)
		_, _ = io.WriteString(c.Writer, "Something went wrong.")
	}
}

type previewData struct {
	Slug         string
	Destination  string
	UnicodeForm  string
	PunycodeForm string
	IDNDiffers   bool
	CreatedAt    time.Time
}

func renderPage(c *gin.Context, deps routerDeps, name string, status int, state string) {
	deps.Metrics.gonePages.WithLabelValues(state).Inc()
	c.Status(status)
	c.Header("Content-Type", "text/html; charset=utf-8")
	if err := pageTemplates.ExecuteTemplate(c.Writer, name, nil); err != nil {
		deps.Logger.Error("render page failed", "page", name, "error", err)
		_, _ = io.WriteString(c.Writer, "Something went wrong.")
	}
}

// noindex excludes every redirectd response from search indexing (SC-006).
func noindex() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Robots-Tag", "noindex")
		c.Next()
	}
}

// copyBody exists for tests (kept here so the test file stays declarative).
func copyBody(dst io.Writer, resp *http.Response) (int64, error) {
	return io.Copy(dst, resp.Body)
}
