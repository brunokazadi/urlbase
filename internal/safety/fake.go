package safety

import "context"

// FakeScreener is the in-repo test double for Screener (Constitution III:
// no test calls a live third party). It returns verdicts from a table keyed
// by destination, defaulting to "passed" for unknown destinations.
type FakeScreener struct {
	Verdicts    map[string]ScreeningResult
	Unavailable bool
	Calls       []string
}

func (f *FakeScreener) Check(_ context.Context, destination string) (ScreeningResult, error) {
	f.Calls = append(f.Calls, destination)
	if f.Unavailable {
		return ScreeningResult{Verdict: VerdictUnavailable, Reason: "fake: source down"}, nil
	}
	if v, ok := f.Verdicts[destination]; ok {
		return v, nil
	}
	return ScreeningResult{Verdict: VerdictPassed}, nil
}
