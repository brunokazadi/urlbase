package main

import (
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"urlbase/internal/links"
	"urlbase/internal/safety"
)

// handleReport is POST /api/reports: accountless, rate-limited per visitor,
// queued for the operator. Reports against already-gone or never-existed
// slugs are still accepted (no existence oracle, FR-030).
func (a *app) handleReport(c *gin.Context) {
	var req struct {
		Slug   string `json:"slug"`
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Slug == "" {
		writeError(c, http.StatusBadRequest, "bad_request", "Tell us which short link you're reporting.")
		return
	}
	now := time.Now().UTC()
	allowed, retryAfter, err := a.reportLimiter.Allow(c.Request.Context(), c.ClientIP(), now)
	if err != nil {
		a.logger.Error("report rate limiter unavailable", "error", err)
		writeError(c, http.StatusServiceUnavailable, "report_unavailable",
			"Reporting is briefly unavailable. Please try again in a moment.")
		return
	}
	if !allowed {
		seconds := int(math.Ceil(retryAfter.Seconds()))
		c.Header("Retry-After", strconv.Itoa(seconds))
		writeError(c, http.StatusTooManyRequests, "rate_limited",
			"Slow down — you can report another link in "+humanizeWait(retryAfter)+".")
		return
	}
	result, err := safety.IntakeReport(c.Request.Context(), a.reports, req.Slug, req.Reason, a.cfg.ReportSuspendThreshold)
	if err != nil {
		a.logger.Error("intake report failed", "slug", req.Slug, "error", err)
		writeError(c, http.StatusInternalServerError, "internal", "We couldn't file that report just now.")
		return
	}
	if result.Suspended {
		// The link crossed the threshold; invalidate its cache so it stops
		// resolving within the SC-011 bound (FR-031).
		if err := a.invalidator.Invalidate(c.Request.Context(), req.Slug); err != nil {
			a.logger.Error("invalidate on suspension failed", "slug", req.Slug, "error", err)
		}
	}
	c.Status(http.StatusAccepted)
}

// operatorGuard rejects anything not carrying the operator token (FR-032).
// The token is a single shared secret for the minimal operator path; no
// admin UI exists by design.
func (a *app) operatorGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.GetHeader("Authorization")
		const prefix = "Bearer "
		if a.cfg.OpsToken == "" || len(token) <= len(prefix) || token[:len(prefix)] != prefix || token[len(prefix):] != a.cfg.OpsToken {
			writeError(c, http.StatusUnauthorized, "operator_required",
				"This path is for the operator and requires authentication.")
			c.Abort()
			return
		}
		c.Next()
	}
}

func (a *app) handleListReports(c *gin.Context) {
	queued, err := a.reports.ListQueued(c.Request.Context())
	if err != nil {
		a.logger.Error("list reports failed", "error", err)
		writeError(c, http.StatusInternalServerError, "internal", "Couldn't load the report queue.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"reports": queued})
}

func (a *app) handleDismissReport(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		writeError(c, http.StatusBadRequest, "bad_id", "That report id isn't recognized.")
		return
	}
	if err := a.reports.Dismiss(c.Request.Context(), id); err != nil {
		a.logger.Error("dismiss report failed", "id", id, "error", err)
		writeError(c, http.StatusInternalServerError, "internal", "Couldn't dismiss that report.")
		return
	}
	c.Status(http.StatusNoContent)
}

// handleDisableLink permanently disables a link (FR-032): status → disabled,
// queued reports → actioned, cache invalidated so it stops resolving.
func (a *app) handleDisableLink(c *gin.Context) {
	slug := c.Param("slug")
	ctx := c.Request.Context()
	link, err := a.repo.GetBySlug(ctx, slug)
	if err != nil || link == nil {
		writeError(c, http.StatusNotFound, "not_found", "No such link.")
		return
	}
	updated, err := a.repo.UpdateStatusGuarded(ctx, link.ID, links.StatusDisabled,
		[]links.Status{links.StatusActive, links.StatusDeactivated, links.StatusSuspended}, false)
	if err != nil {
		a.logger.Error("disable link failed", "slug", slug, "error", err)
		writeError(c, http.StatusInternalServerError, "internal", "Couldn't disable that link.")
		return
	}
	if updated == nil {
		writeError(c, http.StatusConflict, "already_gone", "That link can't be disabled (it may already be deleted).")
		return
	}
	if err := a.invalidator.Invalidate(ctx, slug); err != nil {
		a.logger.Error("invalidate on disable failed", "slug", slug, "error", err)
	}
	if err := a.reports.ActionedByLink(ctx, slug); err != nil {
		a.logger.Error("action reports on disable failed", "slug", slug, "error", err)
	}
	c.Status(http.StatusNoContent)
}

// handleClearLink clears a report-threshold suspension so the link resumes
// resolving within the SC-011 bound (FR-032).
func (a *app) handleClearLink(c *gin.Context) {
	slug := c.Param("slug")
	ctx := c.Request.Context()
	link, err := a.repo.GetBySlug(ctx, slug)
	if err != nil || link == nil {
		writeError(c, http.StatusNotFound, "not_found", "No such link.")
		return
	}
	updated, err := a.repo.UpdateStatusGuarded(ctx, link.ID, links.StatusActive,
		[]links.Status{links.StatusSuspended}, false)
	if err != nil || updated == nil {
		writeError(c, http.StatusConflict, "not_suspended", "Only suspended links can be cleared.")
		return
	}
	if err := a.invalidator.Invalidate(ctx, slug); err != nil {
		a.logger.Error("invalidate on clear failed", "slug", slug, "error", err)
	}
	if err := a.reports.ActionedByLink(ctx, slug); err != nil {
		a.logger.Error("action reports on clear failed", "slug", slug, "error", err)
	}
	c.Status(http.StatusNoContent)
}

// handleDisableAccount permanently disables an account (FR-032): links →
// disabled, sessions revoked, cache invalidated.
func (a *app) handleDisableAccount(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		writeError(c, http.StatusBadRequest, "bad_id", "That account id isn't recognized.")
		return
	}
	ctx := c.Request.Context()
	slugs, err := a.accounts.DisableAccount(ctx, id)
	if err != nil {
		a.logger.Error("disable account failed", "id", id, "error", err)
		writeError(c, http.StatusInternalServerError, "internal", "Couldn't disable that account.")
		return
	}
	for _, slug := range slugs {
		if err := a.invalidator.Invalidate(ctx, slug); err != nil {
			a.logger.Error("invalidate on account disable failed", "slug", slug, "error", err)
		}
	}
	if err := a.sessions.RevokeAll(ctx, id); err != nil {
		a.logger.Error("revoke sessions on disable failed", "id", id, "error", err)
	}
	c.Status(http.StatusNoContent)
}
