package safety

import (
	"context"
	"errors"
	"testing"
)

func TestDecideFailOpenFailClosed(t *testing.T) {
	flagged := ScreeningResult{Verdict: VerdictFlagged, Reason: "phishing"}
	unavail := ScreeningResult{Verdict: VerdictUnavailable, Reason: "timeout"}
	passed := ScreeningResult{Verdict: VerdictPassed}

	tests := []struct {
		name        string
		result      ScreeningResult
		signedIn    bool
		wantErr     error
		wantPending bool
	}{
		{"passed anonymous", passed, false, nil, false},
		{"passed signed-in", passed, true, nil, false},
		{"flagged anonymous refused", flagged, false, ErrFlagged, false},
		{"flagged signed-in refused", flagged, true, ErrFlagged, false},
		{"unavailable anonymous refused (fail-closed, FR-027)", unavail, false, ErrScreeningUnavailable, false},
		{"unavailable signed-in allowed, pending recheck (fail-open, FR-027)", unavail, true, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Decide(tt.result, tt.signedIn)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Decide err = %v, want %v", err, tt.wantErr)
			}
			// Pending-recheck only applies when creation proceeded (no error);
			// refused creations never create a link to re-check.
			if tt.wantErr == nil && IsPendingRecheck(got) != tt.wantPending {
				t.Fatalf("IsPendingRecheck = %v, want %v", IsPendingRecheck(got), tt.wantPending)
			}
		})
	}
}

func TestFakeScreener(t *testing.T) {
	f := &FakeScreener{Verdicts: map[string]ScreeningResult{
		"https://bad.example/": {Verdict: VerdictFlagged, Reason: "phish"},
	}}
	passed, err := f.Check(context.Background(), "https://good.example/")
	if err != nil || passed.Verdict != VerdictPassed {
		t.Fatalf("unknown destination = %+v %v, want passed", passed, err)
	}
	flagged, err := f.Check(context.Background(), "https://bad.example/")
	if err != nil || flagged.Verdict != VerdictFlagged {
		t.Fatalf("flagged destination = %+v %v", flagged, err)
	}
	if len(f.Calls) != 2 {
		t.Fatalf("FakeScreener recorded %d calls, want 2", len(f.Calls))
	}
	f.Unavailable = true
	u, err := f.Check(context.Background(), "https://any.example/")
	if err != nil || u.Verdict != VerdictUnavailable {
		t.Fatalf("unavailable mode = %+v %v", u, err)
	}
}
