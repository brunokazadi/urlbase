// Package safety is the domain package for trust and safety: destination
// screening policy (fail-open for signed-in creators, fail-closed for
// anonymous), report intake with the auto-suspension threshold, and the
// post-recovery re-check flow. The Screener interface is owned here; the
// Google Safe Browsing adapter lives in internal/platform/safebrowsing.
package safety
