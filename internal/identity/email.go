package identity

import (
	"errors"
	"strings"
)

// EmailError carries a coded reason for a rejected email (FR-002/007).
type EmailError struct{ Code string }

func (e *EmailError) Error() string { return "identity: email rejected: " + e.Code }

// Coded email-format failure reasons (FR-002/007).
const (
	EmailEmpty      = "empty"      // no local part or whitespace-only
	EmailNoAt       = "no_at"      // missing or multiple @
	EmailBadLocal   = "bad_local"  // empty local part
	EmailBadDomain  = "bad_domain" // domain without a dot (or localhost override)
	EmailWhitespace = "whitespace" // embedded whitespace
	EmailTooLong    = "too_long"   // exceeds the RFC 5321 254-octet cap
)

// MaxEmailLength is the RFC 5321 length cap (254 octets). Catches megabyte-
// long inputs that would otherwise pass the well-formedness check (the
// "very long inputs" edge case).
const MaxEmailLength = 254

// ValidateEmail checks a candidate email for well-formedness (FR-002/007):
// exactly one @, a non-empty local part, a host with at least one dot (or a
// dev localhost override), no whitespace; normalized to lowercase before
// storage/lookup (consistent with SignIn's email handling). Deliverability
// is not checked — email verification is out of scope.
//
// allowLocalhost, when true, accepts "user@localhost" for local development
// and integration tests so the test fixtures don't need a real domain.
func ValidateEmail(raw string, allowLocalhost bool) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", &EmailError{Code: EmailEmpty}
	}
	if len(s) > MaxEmailLength {
		return "", &EmailError{Code: EmailTooLong}
	}
	if strings.ContainsAny(s, " \t\n\r") {
		return "", &EmailError{Code: EmailWhitespace}
	}
	at := strings.IndexByte(s, '@')
	if at < 0 {
		return "", &EmailError{Code: EmailNoAt}
	}
	if strings.IndexByte(s[at+1:], '@') >= 0 {
		// More than one @.
		return "", &EmailError{Code: EmailNoAt}
	}
	local := s[:at]
	domain := s[at+1:]
	if local == "" {
		return "", &EmailError{Code: EmailBadLocal}
	}
	if domain == "" {
		return "", &EmailError{Code: EmailBadDomain}
	}
	if !allowLocalhost && !strings.Contains(domain, ".") {
		return "", &EmailError{Code: EmailBadDomain}
	}
	// allowLocalhost trusts "localhost" and any single-label dev host; still
	// reject an empty dot-only domain like "user@.".
	if allowLocalhost && domain == "." {
		return "", &EmailError{Code: EmailBadDomain}
	}
	return strings.ToLower(s), nil
}

// IsEmailError reports whether err is a coded email-format failure and
// returns the code if so (FR-002/007).
func IsEmailError(err error) (code string, ok bool) {
	var ee *EmailError
	if errors.As(err, &ee) {
		return ee.Code, true
	}
	return "", false
}
