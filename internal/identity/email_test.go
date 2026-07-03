package identity

import (
	"testing"
)

// T010: ValidateEmail rejects missing-@, no-dot domain, whitespace, empty;
// accepts valid and lowercases (FR-002/007).
func TestValidateEmail(t *testing.T) {
	cases := []struct {
		name           string
		input          string
		allowLocalhost bool
		wantOK         bool
		wantNorm       string
		wantCode       string
	}{
		{"valid mixed case", "Person@Example.COM", false, true, "person@example.com", ""},
		{"valid simple", "a@b.io", false, true, "a@b.io", ""},
		{"trailing spaces trimmed", "  a@b.io  ", false, true, "a@b.io", ""},
		{"missing @", "not-an-email", false, false, "", EmailNoAt},
		{"two @ signs", "a@b@example.com", false, false, "", EmailNoAt},
		{"no dot in domain", "a@b", false, false, "", EmailBadDomain},
		{"localhost allowed", "user@localhost", true, true, "user@localhost", ""},
		{"localhost rejected without flag", "user@localhost", false, false, "", EmailBadDomain},
		{"empty", "", false, false, "", EmailEmpty},
		{"whitespace only", "   ", false, false, "", EmailEmpty},
		{"embedded space", "a @b.io", false, false, "", EmailWhitespace},
		{"tab", "a@\tb.io", false, false, "", EmailWhitespace},
		{"empty local", "@b.io", false, false, "", EmailBadLocal},
		{"empty domain", "a@", false, false, "", EmailBadDomain},
		{"too long", "a@" + repeatStr("b.", 130) + "io", false, false, "", EmailTooLong},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			norm, err := ValidateEmail(tc.input, tc.allowLocalhost)
			if tc.wantOK {
				if err != nil {
					t.Fatalf("ValidateEmail(%q) = %v, want nil", tc.input, err)
				}
				if norm != tc.wantNorm {
					t.Fatalf("ValidateEmail(%q) norm = %q, want %q", tc.input, norm, tc.wantNorm)
				}
				return
			}
			if err == nil {
				t.Fatalf("ValidateEmail(%q) = nil, want code %s", tc.input, tc.wantCode)
			}
			code, ok := IsEmailError(err)
			if !ok {
				t.Fatalf("ValidateEmail(%q) returned non-EmailError: %v", tc.input, err)
			}
			if code != tc.wantCode {
				t.Fatalf("ValidateEmail(%q) code = %q, want %q", tc.input, code, tc.wantCode)
			}
		})
	}
}

func repeatStr(s string, n int) string {
	out := ""
	for i := 0; i < n; i++ {
		out += s
	}
	return out
}
