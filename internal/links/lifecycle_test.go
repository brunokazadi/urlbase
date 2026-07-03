package links

import (
	"testing"
	"time"
)

func TestEffectiveState(t *testing.T) {
	now := time.Date(2026, 7, 3, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	tests := []struct {
		name      string
		status    Status
		expiresAt *time.Time
		want      EffectiveState
	}{
		{"active no expiry", StatusActive, nil, StateActive},
		{"active future expiry", StatusActive, &future, StateActive},
		{"active past expiry is expired", StatusActive, &past, StateExpired},
		{"boundary instant is expired (FR-014: consistent, never partial)", StatusActive, &now, StateExpired},
		{"deactivated", StatusDeactivated, nil, StateDeactivated},
		{"deactivated with past expiry still shows deactivated page", StatusDeactivated, &past, StateDeactivated},
		{"suspended maps to unavailable", StatusSuspended, nil, StateUnavailable},
		{"disabled maps to unavailable", StatusDisabled, nil, StateUnavailable},
		{"deleted", StatusDeleted, nil, StateDeleted},
		{"deleted with expiry still deleted", StatusDeleted, &past, StateDeleted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Effective(tt.status, tt.expiresAt, now); got != tt.want {
				t.Errorf("Effective(%s, %v) = %s, want %s", tt.status, tt.expiresAt, got, tt.want)
			}
		})
	}
}

func TestEffectiveStateBoundaryIsDeterministic(t *testing.T) {
	// A click arriving exactly at the expiry instant must resolve the same
	// way every time (FR-014): we define >= expires_at as expired.
	expiry := time.Date(2026, 7, 4, 0, 0, 0, 0, time.UTC)
	for range 100 {
		if got := Effective(StatusActive, &expiry, expiry); got != StateExpired {
			t.Fatalf("boundary click resolved to %s; want consistent %s", got, StateExpired)
		}
	}
	justBefore := expiry.Add(-time.Nanosecond)
	if got := Effective(StatusActive, &expiry, justBefore); got != StateActive {
		t.Fatalf("pre-boundary click resolved to %s; want %s", got, StateActive)
	}
}

func TestAnonymousExpiry(t *testing.T) {
	created := time.Date(2026, 7, 3, 9, 30, 0, 0, time.UTC)
	want := created.Add(30 * 24 * time.Hour)
	if got := AnonymousExpiry(created); !got.Equal(want) {
		t.Errorf("AnonymousExpiry = %v, want exactly created+30d (FR-008): %v", got, want)
	}
}

func TestCreatorExpiryEndOfDayUTC(t *testing.T) {
	tests := []struct {
		name    string
		date    string
		now     time.Time
		want    time.Time
		wantErr Code
	}{
		{
			name: "chosen day resolves through its entire UTC day (FR-009)",
			date: "2026-08-01",
			now:  time.Date(2026, 7, 3, 12, 0, 0, 0, time.UTC),
			want: time.Date(2026, 8, 2, 0, 0, 0, 0, time.UTC),
		},
		{
			name: "today is a valid choice",
			date: "2026-07-03",
			now:  time.Date(2026, 7, 3, 23, 0, 0, 0, time.UTC),
			want: time.Date(2026, 7, 4, 0, 0, 0, 0, time.UTC),
		},
		{
			name:    "yesterday refused",
			date:    "2026-07-02",
			now:     time.Date(2026, 7, 3, 12, 0, 0, 0, time.UTC),
			wantErr: CodeExpiryInPast,
		},
		{
			name:    "garbage refused",
			date:    "not-a-date",
			now:     time.Date(2026, 7, 3, 12, 0, 0, 0, time.UTC),
			wantErr: CodeExpiryInPast,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CreatorExpiry(tt.date, tt.now)
			if tt.wantErr != "" {
				derr, ok := err.(*DomainError)
				if !ok || derr.Code != tt.wantErr {
					t.Fatalf("CreatorExpiry(%q) error = %v, want code %s", tt.date, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("CreatorExpiry(%q) unexpected error: %v", tt.date, err)
			}
			if !got.Equal(tt.want) {
				t.Errorf("CreatorExpiry(%q) = %v, want %v", tt.date, got, tt.want)
			}
		})
	}
}
