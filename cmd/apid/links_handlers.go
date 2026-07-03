package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"urlbase/internal/links"
	"urlbase/internal/safety"
)

type createLinkRequest struct {
	Destination string  `json:"destination"`
	ExpiresOn   *string `json:"expires_on"`
}

type linkItem struct {
	Slug            string     `json:"slug"`
	ShortURL        string     `json:"short_url"`
	Destination     string     `json:"destination"`
	Status          string     `json:"status"`
	EffectiveStatus string     `json:"effective_status"`
	CreatedAt       time.Time  `json:"created_at"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
	TotalClicks     int64      `json:"total_clicks"`
}

func (a *app) toItem(l links.Link, now time.Time) linkItem {
	return linkItem{
		Slug:            l.Slug,
		ShortURL:        a.cfg.PublicBaseURL.JoinPath(l.Slug).String(),
		Destination:     l.Destination,
		Status:          string(l.Status),
		EffectiveStatus: string(links.Effective(l.Status, l.ExpiresAt, now)),
		CreatedAt:       l.CreatedAt,
		ExpiresAt:       l.ExpiresAt,
		TotalClicks:     l.TotalClicks,
	}
}

type linkResponse struct {
	Slug        string     `json:"slug"`
	ShortURL    string     `json:"short_url"`
	Destination string     `json:"destination"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	Permanent   bool       `json:"permanent"`
	// AnonymousExpiryNotice names the concrete expiry date and invites
	// sign-in (FR-008); empty for signed-in creations.
	AnonymousExpiryNotice string `json:"anonymous_expiry_notice,omitempty"`
}

// handleCreateLink implements POST /api/links: anonymous creations expire in
// 30 days and are rate-limited per visitor (FR-008/FR-010); signed-in
// creations are permanent by default with an optional expiry (FR-009).
func (a *app) handleCreateLink(c *gin.Context) {
	var req createLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "bad_request", "The request body must be JSON with a \"destination\" field.")
		return
	}

	now := time.Now().UTC()
	accountID, signedIn := c.Get(accountIDKey)

	params := links.CreateParams{}
	var notice string

	if signedIn {
		id, _ := accountID.(int64)
		params.OwnerAccountID = &id
		if req.ExpiresOn != nil && *req.ExpiresOn != "" {
			instant, err := links.CreatorExpiry(*req.ExpiresOn, now)
			if err != nil {
				writeDomainError(c, err)
				return
			}
			params.ExpiresAt = &instant
		}
	} else {
		// Anonymous creators cannot set an expiry (FR-009: signed-in only).
		if req.ExpiresOn != nil && *req.ExpiresOn != "" {
			writeError(c, http.StatusUnprocessableEntity, string(links.CodeExpiryRequiresAccount),
				"Expiry dates are available for signed-in creators. Sign in first, then set an expiry.")
			return
		}
		allowed, retryAfter, err := a.createLimiter.Allow(c.Request.Context(), c.ClientIP(), now)
		if err != nil {
			a.logger.Error("rate limiter unavailable", "error", err)
			writeError(c, http.StatusServiceUnavailable, "creation_unavailable",
				"Link creation is briefly unavailable. Please try again in a moment.")
			return
		}
		if !allowed {
			seconds := int(math.Ceil(retryAfter.Seconds()))
			c.Header("Retry-After", strconv.Itoa(seconds))
			writeError(c, http.StatusTooManyRequests, string(links.CodeRateLimited),
				fmt.Sprintf("Slow down — you can create another link in %s.", humanizeWait(retryAfter)))
			return
		}
		expiresAt := links.AnonymousExpiry(now)
		params.ExpiresAt = &expiresAt
		notice = fmt.Sprintf("This link expires on %s (30 days). Sign in to create permanent links.",
			expiresAt.UTC().Format("2006-01-02"))
	}

	destination, err := links.ValidateDestination(req.Destination, a.cfg.PublicBaseURL.Hostname())
	if err != nil {
		writeDomainError(c, err)
		return
	}
	params.Destination = destination

	// Screen the destination against the reputation source (FR-026/027).
	// Fail-open for signed-in creators (pending re-check), fail-closed for
	// anonymous when the source is unavailable.
	screenResult, err := a.screener.Check(c.Request.Context(), destination)
	if err != nil {
		screenResult = safety.ScreeningResult{Verdict: safety.VerdictUnavailable, Reason: err.Error()}
	}
	decided, err := safety.Decide(screenResult, signedIn)
	if errors.Is(err, safety.ErrFlagged) {
		writeError(c, http.StatusForbidden, string(links.CodeDestinationFlagged),
			"That destination was flagged by our safety check. If you believe this is a mistake, contact the operator.")
		return
	}
	if errors.Is(err, safety.ErrScreeningUnavailable) {
		writeError(c, http.StatusServiceUnavailable, string(links.CodeScreeningUnavailable),
			"Link creation is briefly unavailable because our safety check is down. Please try again shortly, or sign in to create a link that will be re-checked when the service recovers.")
		return
	}
	if safety.IsPendingRecheck(decided) {
		params.ScreeningStatus = links.ScreeningPendingRecheck
	}

	link, err := links.Create(c.Request.Context(), a.repo, params, links.GenerateSlug)
	if err != nil {
		a.logger.Error("create link failed", "error", err)
		writeError(c, http.StatusInternalServerError, "internal",
			"We couldn't create your link just now. Please try again.")
		return
	}

	c.JSON(http.StatusCreated, linkResponse{
		Slug:                  link.Slug,
		ShortURL:              a.cfg.PublicBaseURL.JoinPath(link.Slug).String(),
		Destination:           link.Destination,
		Status:                string(link.Status),
		CreatedAt:             link.CreatedAt,
		ExpiresAt:             link.ExpiresAt,
		Permanent:             signedIn && link.ExpiresAt == nil,
		AnonymousExpiryNotice: notice,
	})
}

// handleListLinks serves the dashboard list: newest first, searchable,
// cursor-paginated (FR-021/FR-022).
func (a *app) handleListLinks(c *gin.Context) {
	accountID, ok := currentAccount(c)
	if !ok {
		return
	}
	var cursor int64
	if raw := c.Query("cursor"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			writeError(c, http.StatusBadRequest, "bad_cursor", "The cursor isn't one this API issued.")
			return
		}
		cursor = parsed
	}
	items, next, err := a.repo.ListByOwner(c.Request.Context(), accountID, c.Query("q"), 50, cursor)
	if err != nil {
		a.logger.Error("list links failed", "error", err)
		writeError(c, http.StatusInternalServerError, "internal", "Something went wrong loading your links.")
		return
	}
	now := time.Now().UTC()
	out := make([]linkItem, 0, len(items))
	for _, l := range items {
		out = append(out, a.toItem(l, now))
	}
	resp := gin.H{"items": out}
	if next != 0 {
		resp["next_cursor"] = strconv.FormatInt(next, 10)
	}
	c.JSON(http.StatusOK, resp)
}

type mutateLinkRequest struct {
	Action    *string          `json:"action"`
	ExpiresOn *json.RawMessage `json:"expires_on"`
}

// handleMutateLink is PATCH /api/links/{slug}: deactivate/reactivate or
// expiry set/change/remove. Last write wins — no version preconditions
// (FR-025); every event-transition invalidates the cache (ADR-003).
func (a *app) handleMutateLink(c *gin.Context) {
	accountID, ok := currentAccount(c)
	if !ok {
		return
	}
	var req mutateLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "bad_request",
			`Send {"action": "deactivate"|"reactivate"} or {"expires_on": "YYYY-MM-DD"|null}.`)
		return
	}
	slug := c.Param("slug")
	now := time.Now().UTC()
	ctx := c.Request.Context()

	var (
		updated *links.Link
		err     error
	)
	switch {
	case req.Action != nil && *req.Action == "deactivate":
		updated, err = links.Deactivate(ctx, a.repo, accountID, slug, now)
	case req.Action != nil && *req.Action == "reactivate":
		updated, err = links.Reactivate(ctx, a.repo, accountID, slug, now)
	case req.Action != nil:
		writeError(c, http.StatusBadRequest, "unknown_action",
			`The only actions are "deactivate" and "reactivate".`)
		return
	case req.ExpiresOn != nil:
		var date *string
		if string(*req.ExpiresOn) != "null" {
			var s string
			if unmarshalErr := json.Unmarshal(*req.ExpiresOn, &s); unmarshalErr != nil {
				writeError(c, http.StatusBadRequest, "bad_request", "expires_on must be a date string or null.")
				return
			}
			date = &s
		}
		updated, err = links.SetExpiry(ctx, a.repo, accountID, slug, date, now)
	default:
		writeError(c, http.StatusBadRequest, "bad_request",
			`Send {"action": "deactivate"|"reactivate"} or {"expires_on": "YYYY-MM-DD"|null}.`)
		return
	}
	if err != nil {
		writeDomainError(c, err)
		return
	}
	if err := a.invalidator.Invalidate(ctx, slug); err != nil {
		a.logger.Error("cache invalidation failed", "slug", slug, "error", err)
		writeError(c, http.StatusInternalServerError, "internal",
			"The change was saved but may take up to a day to propagate; we're on it. Please retry to force it.")
		return
	}
	c.JSON(http.StatusOK, a.toItem(*updated, now))
}

// handleDeleteLink is DELETE /api/links/{slug}: confirmed by the UI,
// permanent, tombstoning (FR-024, ADR-001).
func (a *app) handleDeleteLink(c *gin.Context) {
	accountID, ok := currentAccount(c)
	if !ok {
		return
	}
	slug := c.Param("slug")
	ctx := c.Request.Context()
	if err := links.Delete(ctx, a.repo, accountID, slug); err != nil {
		writeDomainError(c, err)
		return
	}
	if err := a.invalidator.Invalidate(ctx, slug); err != nil {
		a.logger.Error("cache invalidation failed", "slug", slug, "error", err)
		writeError(c, http.StatusInternalServerError, "internal",
			"The link was deleted but may briefly keep resolving; please retry to force propagation.")
		return
	}
	c.Status(http.StatusNoContent)
}

type apiError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeError(c *gin.Context, status int, code, message string) {
	var body apiError
	body.Error.Code = code
	body.Error.Message = message
	c.JSON(status, body)
}

// writeDomainError maps domain rejection codes to the contract's HTTP
// statuses with their human-readable messages intact (FR-002).
func writeDomainError(c *gin.Context, err error) {
	var derr *links.DomainError
	if !errors.As(err, &derr) {
		writeError(c, http.StatusInternalServerError, "internal", "Something went wrong.")
		return
	}
	status := http.StatusBadRequest
	switch derr.Code {
	case links.CodeExpiryInPast, links.CodeExpiryRequiresAccount:
		status = http.StatusUnprocessableEntity
	case links.CodeLinkExpired, links.CodeLinkDeleted:
		status = http.StatusConflict
	case links.CodeLinkNotFound:
		status = http.StatusNotFound
	case links.CodeNotOwner:
		status = http.StatusForbidden
	case links.CodeDestinationFlagged:
		status = http.StatusForbidden
	case links.CodeScreeningUnavailable:
		status = http.StatusServiceUnavailable
	case links.CodeRateLimited:
		status = http.StatusTooManyRequests
	}
	writeError(c, status, string(derr.Code), derr.Message)
}

func humanizeWait(d time.Duration) string {
	if d < time.Minute {
		secs := int(math.Ceil(d.Seconds()))
		if secs <= 1 {
			return "a second"
		}
		return fmt.Sprintf("%d seconds", secs)
	}
	mins := int(math.Ceil(d.Minutes()))
	if mins == 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", mins)
}
