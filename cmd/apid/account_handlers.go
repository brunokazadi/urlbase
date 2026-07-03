package main

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"urlbase/internal/identity"
)

// handleMe returns the signed-in creator's account (dashboard shell).
func (a *app) handleMe(c *gin.Context) {
	accountID, ok := currentAccount(c)
	if !ok {
		return
	}
	account, err := a.accounts.FindByID(c.Request.Context(), accountID)
	if err != nil {
		a.logger.Error("find account failed", "error", err)
		writeError(c, http.StatusInternalServerError, "internal", "Something went wrong loading your account.")
		return
	}
	if account == nil {
		// Session outlived the account row (deleted elsewhere): treat as
		// signed out.
		a.clearSessionCookies(c)
		writeError(c, http.StatusUnauthorized, "auth_required", "Sign in to manage your links.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"account": gin.H{
		"email":        account.Email,
		"display_name": account.DisplayName,
		"created_at":   account.CreatedAt,
	}})
}

const deletionConfirmPhrase = "delete my account and links"

// handleDeleteAccount performs the confirmed, consequence-naming deletion
// (FR-020): every owned link stops resolving (tombstoned + invalidated),
// all sessions are revoked, personal data is erased.
func (a *app) handleDeleteAccount(c *gin.Context) {
	accountID, ok := currentAccount(c)
	if !ok {
		return
	}
	var body struct {
		Confirm string `json:"confirm"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Confirm != deletionConfirmPhrase {
		writeError(c, http.StatusBadRequest, "confirm_required",
			`Deleting your account stops all your links from resolving and removes your personal data. To confirm, send {"confirm": "`+deletionConfirmPhrase+`"}.`)
		return
	}
	err := identity.DeleteAccount(c.Request.Context(), a.accounts, a.sessions,
		a.invalidator.Invalidate, accountID)
	if err != nil {
		a.logger.Error("account deletion failed", "account", accountID, "error", err)
		writeError(c, http.StatusInternalServerError, "internal",
			"Account deletion didn't complete. Nothing was partially removed — please try again.")
		return
	}
	a.clearSessionCookies(c)
	c.Status(http.StatusNoContent)
}
