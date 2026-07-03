package links

import (
	"strings"
	"testing"
)

func TestDestinationForms(t *testing.T) {
	tests := []struct {
		name        string
		destination string
		wantUnicode string
		wantPuny    string
		wantDiffers bool
	}{
		{
			name:        "plain ascii host — identical forms",
			destination: "https://example.com/path",
			wantUnicode: "https://example.com/path",
			wantPuny:    "https://example.com/path",
			wantDiffers: false,
		},
		{
			name:        "unicode host rendered in both forms (FR-029)",
			destination: "https://münchen.example/straße",
			wantUnicode: "https://münchen.example/straße",
			wantPuny:    "https://xn--mnchen-3ya.example/straße",
			wantDiffers: true,
		},
		{
			name:        "look-alike cyrillic exposed by dual rendering",
			destination: "https://gооgle.example/login",
			wantUnicode: "https://gооgle.example/login",
			wantPuny:    "https://xn--ggle-55da.example/login",
			wantDiffers: true,
		},
		{
			name:        "already-punycode destination passes through",
			destination: "https://xn--mnchen-3ya.example/x",
			wantUnicode: "https://münchen.example/x",
			wantPuny:    "https://xn--mnchen-3ya.example/x",
			wantDiffers: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotU, gotP := DestinationForms(tt.destination)
			if gotU != tt.wantUnicode {
				t.Errorf("unicode = %q, want %q", gotU, tt.wantUnicode)
			}
			if gotP != tt.wantPuny {
				t.Errorf("punycode = %q, want %q", gotP, tt.wantPuny)
			}
			if diff := IDNDiffers(tt.destination); diff != tt.wantDiffers {
				t.Errorf("IDNDiffers = %v, want %v", diff, tt.wantDiffers)
			}
			if tt.wantDiffers && !strings.Contains(gotP, "xn--") {
				t.Errorf("punycode form %q lacks an xn-- label", gotP)
			}
		})
	}
}
