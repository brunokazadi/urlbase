package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"

	"github.com/gin-gonic/gin"
)

const (
	sessionCookieName = "urlbase_session"
	csrfCookieName    = "urlbase_csrf"
	csrfHeaderName    = "X-CSRF-Token"
	accountIDKey      = "accountID"
)

// withSession resolves the session cookie (if any) into the request context.
// Resolution also refreshes the rolling TTL (FR-042).
func (a *app) withSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(sessionCookieName)
		if err == nil && token != "" {
			accountID, ok, err := a.sessions.Get(c.Request.Context(), token)
			if err != nil {
				a.logger.Error("session lookup failed", "error", err)
			} else if ok {
				c.Set(accountIDKey, accountID)
			}
		}
		c.Next()
	}
}

// csrfGuard enforces the double-submit token on unsafe methods for
// cookie-authenticated requests (R13). Anonymous requests carry no ambient
// credential, so they need no CSRF token.
func (a *app) csrfGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		if _, signedIn := c.Get(accountIDKey); !signedIn {
			c.Next()
			return
		}
		cookie, err := c.Cookie(csrfCookieName)
		header := c.GetHeader(csrfHeaderName)
		if err != nil || cookie == "" || header == "" ||
			subtle.ConstantTimeCompare([]byte(cookie), []byte(header)) != 1 {
			writeError(c, http.StatusForbidden, "csrf_mismatch",
				"Your session couldn't be verified for this action. Refresh the page and try again.")
			c.Abort()
			return
		}
		c.Next()
	}
}

// currentAccount returns the signed-in account id, or replies 401.
func currentAccount(c *gin.Context) (int64, bool) {
	v, ok := c.Get(accountIDKey)
	if !ok {
		writeError(c, http.StatusUnauthorized, "auth_required", "Sign in to manage your links.")
		return 0, false
	}
	id, ok := v.(int64)
	if !ok {
		writeError(c, http.StatusUnauthorized, "auth_required", "Sign in to manage your links.")
		return 0, false
	}
	return id, true
}

// setSessionCookies installs the session and CSRF cookies (ADR-006, R13).
func (a *app) setSessionCookies(c *gin.Context, sessionToken string) error {
	var buf [24]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return err
	}
	maxAge := int(a.cfg.SessionTTL.Seconds())
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(sessionCookieName, sessionToken, maxAge, "/", "", a.cfg.CookieSecure, true)
	c.SetCookie(csrfCookieName, hex.EncodeToString(buf[:]), maxAge, "/", "", a.cfg.CookieSecure, false)
	return nil
}

func (a *app) clearSessionCookies(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(sessionCookieName, "", -1, "/", "", a.cfg.CookieSecure, true)
	c.SetCookie(csrfCookieName, "", -1, "/", "", a.cfg.CookieSecure, false)
}
