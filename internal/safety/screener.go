package safety

import (
	"context"
	"errors"
	"time"
)

// Verdict is the outcome of screening a destination against the reputation
// source. "unavailable" means no definitive answer was obtained (timeout,
// error, or quota exhaustion) — distinct from "passed" so the fail-open/
// fail-closed policy can apply (FR-027).
type Verdict string

const (
	VerdictPassed      Verdict = "passed"
	VerdictFlagged     Verdict = "flagged"
	VerdictUnavailable Verdict = "unavailable"
)

// ScreeningResult carries the verdict and a human-readable reason used in
// logs and metrics (Constitution VI).
type ScreeningResult struct {
	Verdict Verdict
	Reason  string
}

// Screener checks a destination against a malicious-URL reputation source.
// Owned by the safety module (Constitution IV); the Safe Browsing adapter
// lives in internal/platform/safebrowsing and tests use FakeScreener.
type Screener interface {
	Check(ctx context.Context, destination string) (ScreeningResult, error)
}

// ErrScreeningUnavailable is returned when no definitive verdict could be
// obtained. It drives the fail-open/fail-closed policy (FR-027).
var ErrScreeningUnavailable = errors.New("safety: screening unavailable")

// Decide applies the spec's fail-open / fail-closed policy (FR-026/027):
// flagged destinations are always refused; when the source is unavailable,
// signed-in creators may still create (marked pending re-check) while
// anonymous creation is refused. signedIn reports whether the creator is
// authenticated.
func Decide(result ScreeningResult, signedIn bool) (ScreeningResult, error) {
	switch result.Verdict {
	case VerdictFlagged:
		return result, ErrFlagged
	case VerdictUnavailable:
		if signedIn {
			return result, nil // fail-open: create with pending_recheck
		}
		return result, ErrScreeningUnavailable
	default:
		return result, nil
	}
}

// ErrFlagged is the refusal for a destination the reputation source flagged
// (FR-026). The caller renders a non-accusatory explanation + contact path.
var ErrFlagged = errors.New("safety: destination flagged")

// IsPendingRecheck reports whether a result should mark the link for a
// post-recovery re-check (fail-open case).
func IsPendingRecheck(result ScreeningResult) bool {
	return result.Verdict == VerdictUnavailable
}

// RecheckDeadline is the interval at which the re-check worker scans
// pending links; bounded so flagged links are caught well inside SC-009's
// 24h expectation once the source recovers.
const RecheckDeadline = 1 * time.Hour
