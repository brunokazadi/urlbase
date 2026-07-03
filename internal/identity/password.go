package identity

import (
	"errors"
	"unicode"

	"golang.org/x/crypto/bcrypt"
)

// bcryptCost is the cost factor for new hashes (ADR-010). Cost 12 is the
// 2026 sweet spot: ~250 ms verify — slow enough to blunt offline attacks on
// a stolen hash, fast enough that login stays well under the 1 s budget.
const bcryptCost = 12

// dummyHash is a real bcrypt hash of a throwaway password. Comparing an
// arbitrary input against it on the unregistered-email login path makes that
// path's timing indistinguishable from a real wrong-password verify (FR-012,
// ADR-010). It never authenticates anyone — the result is discarded.
var dummyHash = func() []byte {
	h, err := bcrypt.GenerateFromPassword([]byte("dummy-compare-throwaway-do-not-authenticate"), bcryptCost)
	if err != nil {
		// bcrypt at cost 12 with a valid input never errors at init; panic is
		// not on the request path (this runs once at package load).
		panic("identity: generate dummy hash: " + err.Error())
	}
	return h
}()

// PasswordError carries a coded reason for a rejected password (FR-003).
// Each failing rule yields its own machine-readable code so the handler can
// surface a specific, human-readable message.
type PasswordError struct{ Code string }

func (e *PasswordError) Error() string { return "identity: password rejected: " + e.Code }

// Coded password-strength failure reasons (FR-003). The web layer maps each
// to a distinct, actionable message.
const (
	PasswordTooShort  = "too_short"  // fewer than MinPasswordLength chars
	PasswordTooLong   = "too_long"   // more than MaxPasswordLength chars
	PasswordNoClasses = "no_classes" // fewer than two character classes
)

// Password strength thresholds (R2, FR-003).
const (
	MinPasswordLength   = 8
	MaxPasswordLength   = 1024
	minCharacterClasses = 2
)

// HashPassword returns the bcrypt hash of the plain-text password (FR-005).
// The plain-text is never persisted, logged, or returned — only this hash.
func HashPassword(plain string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(plain), bcryptCost)
	if err != nil {
		return "", &PasswordError{Code: PasswordTooLong}
	}
	return string(h), nil
}

// VerifyPassword reports whether plain matches the stored bcrypt hash
// (FR-006/008/009). It returns false — never an error — for a wrong password
// or an unreadable hash, so the caller can render the generic
// enumeration-resistant message without branching on the failure reason.
func VerifyPassword(plain, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// DummyCompare runs a real bcrypt compare against a fixed throwaway hash and
// discards the result. It exists so the unregistered-email login path spends
// the same ~250 ms as a real wrong-password verify (FR-012, ADR-010).
func DummyCompare(plain string) {
	_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(plain))
}

// PasswordStrength validates a candidate password against the strength rules
// (FR-003): 8–1024 characters, drawn from at least two of the four character
// classes {lowercase, uppercase, digits, symbols}. Each failing rule yields
// its own coded error so the caller can name the specific problem.
func PasswordStrength(plain string) error {
	n := len(plain)
	if n < MinPasswordLength {
		return &PasswordError{Code: PasswordTooShort}
	}
	if n > MaxPasswordLength {
		return &PasswordError{Code: PasswordTooLong}
	}
	classes := 0
	var hasLower, hasUpper, hasDigit, hasSymbol bool
	for _, r := range plain {
		switch {
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsDigit(r):
			hasDigit = true
		case unicode.IsSymbol(r) || unicode.IsPunct(r):
			hasSymbol = true
		}
	}
	if hasLower {
		classes++
	}
	if hasUpper {
		classes++
	}
	if hasDigit {
		classes++
	}
	if hasSymbol {
		classes++
	}
	if classes < minCharacterClasses {
		return &PasswordError{Code: PasswordNoClasses}
	}
	return nil
}

// IsPasswordError reports whether err is a coded password-strength failure
// and returns the code if so (FR-003). Lets the handler render a specific
// message without type-asserting at every call site.
func IsPasswordError(err error) (code string, ok bool) {
	var pe *PasswordError
	if errors.As(err, &pe) {
		return pe.Code, true
	}
	return "", false
}
