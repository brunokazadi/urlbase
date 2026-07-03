package safety

import "context"

// NewScreenerOrDefault returns a real Safe Browsing screener when an API key
// is configured, or a permissive fake (passes everything) when the key is
// empty — the local-dev and test default. The real adapter lives in
// internal/platform/safebrowsing to keep this domain package free of the
// third-party client (Constitution IV).
//
// The factory signature is intentionally here (not in the platform package)
// so the apid wiring depends on the domain, not the adapter.
func NewScreenerOrDefault(apiKey string, factory func(apiKey string) (Screener, error)) Screener {
	if apiKey == "" || factory == nil {
		return &FakeScreener{}
	}
	s, err := factory(apiKey)
	if err != nil {
		// A misconfigured screener is treated as unavailable at runtime;
		// Decide() will fail-open/fail-closed per policy. Logged by caller.
		return &errorScreener{err: err}
	}
	return s
}

// errorScreener always reports unavailable, so the policy's fail-open/
// fail-closed logic applies (FR-027).
type errorScreener struct{ err error }

func (e *errorScreener) Check(_ context.Context, _ string) (ScreeningResult, error) {
	return ScreeningResult{Verdict: VerdictUnavailable, Reason: "screener misconfigured"}, e.err
}
