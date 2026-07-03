package main

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"urlbase/internal/analytics"
)

// analyticsQuerier is the query capability the analytics endpoint needs;
// postgres.ClicksRepo satisfies it (Constitution IV).
type analyticsQuerier interface {
	QueryWindow(ctx context.Context, linkID int64, window analytics.Window) (analyticsStats, error)
}

// analyticsStats is the shape the handler returns; aliased from postgres so
// the handler stays free of the adapter import.
type analyticsStats = postgresWindowStats

// handleAnalytics is GET /api/links/:slug/analytics?window=7d|30d (FR-033/
// 034). Owner-only; anonymous links have no owner and no analytics surface.
// A zero-click link returns zeroed windows and breakdowns, not an error.
func (a *app) handleAnalytics(c *gin.Context) {
	accountID, ok := currentAccount(c)
	if !ok {
		return
	}
	slug := c.Param("slug")
	ctx := c.Request.Context()

	link, err := a.repo.GetBySlug(ctx, slug)
	if err != nil || link == nil || link.OwnerAccountID == nil || *link.OwnerAccountID != accountID {
		writeError(c, http.StatusNotFound, "not_found",
			"There is no link "+slug+" in your account.")
		return
	}

	window := analytics.Window7Days
	switch c.Query("window") {
	case "30d":
		window = analytics.Window30Days
	case "7d", "":
		// default
	default:
		writeError(c, http.StatusBadRequest, "bad_window", "window must be 7d or 30d.")
		return
	}

	stats, err := a.clicks.QueryWindow(ctx, link.ID, window)
	if err != nil {
		a.logger.Error("analytics query failed", "slug", slug, "error", err)
		writeError(c, http.StatusInternalServerError, "internal", "Couldn't load analytics right now.")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"window":                stats.Window,
		"total_clicks_lifetime": stats.TotalClicksLife,
		"clicks_by_day":         stats.ClicksByDay,
		"by_source":             stats.BySource,
		"by_country":            stats.ByCountry,
	})
}
