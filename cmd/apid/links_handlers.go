package main

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"urlbase/internal/links"
)

type createLinkRequest struct {
	Destination string  `json:"destination"`
	ExpiresOn   *string `json:"expires_on"`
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

// handleCreateLink implements POST /api/links for the anonymous path (US1);
// US2 extends it with session-aware permanent links and creator expiry.
func (a *app) handleCreateLink(c *gin.Context) {
	var req createLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "bad_request", "The request body must be JSON with a \"destination\" field.")
		return
	}

	// Anonymous creators cannot set an expiry (FR-009: signed-in only).
	if req.ExpiresOn != nil && *req.ExpiresOn != "" {
		writeError(c, http.StatusUnprocessableEntity, string(links.CodeExpiryRequiresAccount),
			"Expiry dates are available for signed-in creators. Sign in first, then set an expiry.")
		return
	}

	now := time.Now().UTC()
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

	destination, err := links.ValidateDestination(req.Destination, a.cfg.PublicBaseURL.Hostname())
	if err != nil {
		writeDomainError(c, err)
		return
	}

	expiresAt := links.AnonymousExpiry(now)
	link, err := links.Create(c.Request.Context(), a.repo, links.CreateParams{
		Destination: destination,
		ExpiresAt:   &expiresAt,
	}, links.GenerateSlug)
	if err != nil {
		a.logger.Error("create link failed", "error", err)
		writeError(c, http.StatusInternalServerError, "internal",
			"We couldn't create your link just now. Please try again.")
		return
	}

	c.JSON(http.StatusCreated, linkResponse{
		Slug:        link.Slug,
		ShortURL:    a.cfg.PublicBaseURL.JoinPath(link.Slug).String(),
		Destination: link.Destination,
		Status:      string(link.Status),
		CreatedAt:   link.CreatedAt,
		ExpiresAt:   link.ExpiresAt,
		Permanent:   false,
		AnonymousExpiryNotice: fmt.Sprintf(
			"This link expires on %s (30 days). Sign in to create permanent links.",
			expiresAt.UTC().Format("2006-01-02")),
	})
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
