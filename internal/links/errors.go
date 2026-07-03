package links

import "fmt"

// Code identifies a rejection reason. One code per reason so every failure
// surfaces as a specific, human-readable message (FR-002) and is observable
// by reason in logs and metrics (Constitution VI).
type Code string

const (
	// Creation validation (FR-001–003).
	CodeSchemeNotHTTP   Code = "scheme_not_http"
	CodeURLMalformed    Code = "url_malformed"
	CodeURLTooLong      Code = "url_too_long"
	CodeSelfReferential Code = "self_referential"

	// Expiry rules (FR-009).
	CodeExpiryInPast          Code = "expiry_in_past"
	CodeExpiryRequiresAccount Code = "expiry_requires_account"

	// Mutation rules (FR-009, FR-025, FR-043).
	CodeLinkExpired   Code = "link_expired"
	CodeLinkDeleted   Code = "link_deleted"
	CodeLinkNotFound  Code = "link_not_found"
	CodeLinkSuspended Code = "link_suspended"
	CodeNotOwner      Code = "not_owner"

	// Safety (FR-026/027).
	CodeDestinationFlagged   Code = "destination_flagged"
	CodeScreeningUnavailable Code = "screening_unavailable"

	// Rate limiting (FR-010).
	CodeRateLimited Code = "rate_limited"
)

// DomainError is a rejection with a stable code and a message written for the
// person who caused it — never a generic failure.
type DomainError struct {
	Code    Code
	Message string
}

func (e *DomainError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Errf builds a DomainError with a formatted human-readable message.
func Errf(code Code, format string, args ...any) *DomainError {
	return &DomainError{Code: code, Message: fmt.Sprintf(format, args...)}
}
