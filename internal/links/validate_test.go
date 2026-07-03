package links

import (
	"errors"
	"strings"
	"testing"
)

const testPlatformHost = "urlb.example"

func TestValidateDestination(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		wantCode Code
		wantHost string // expected host of the normalized URL; "" = don't check
	}{
		{name: "plain https", raw: "https://example.com/path?q=1", wantHost: "example.com"},
		{name: "plain http", raw: "http://example.com", wantHost: "example.com"},
		{name: "ftp scheme refused", raw: "ftp://example.com/file", wantCode: CodeSchemeNotHTTP},
		{name: "javascript scheme refused", raw: "javascript:alert(1)", wantCode: CodeSchemeNotHTTP},
		{name: "scheme-relative refused", raw: "//example.com/x", wantCode: CodeSchemeNotHTTP},
		{name: "no scheme refused", raw: "example.com/x", wantCode: CodeSchemeNotHTTP},
		{name: "garbage refused", raw: "http://[not-a-url", wantCode: CodeURLMalformed},
		{name: "missing host refused", raw: "https:///path-only", wantCode: CodeURLMalformed},
		{name: "over 2048 chars refused", raw: "https://example.com/" + strings.Repeat("a", 2048), wantCode: CodeURLTooLong},
		{name: "exactly 2048 accepted", raw: "https://example.com/" + strings.Repeat("a", 2048-len("https://example.com/")), wantHost: "example.com"},
		{name: "self-referential refused", raw: "https://" + testPlatformHost + "/abcdefg", wantCode: CodeSelfReferential},
		{name: "self-referential with port refused", raw: "https://" + testPlatformHost + ":443/x", wantCode: CodeSelfReferential},
		{name: "self-referential case-insensitive", raw: "https://URLB.EXAMPLE/x", wantCode: CodeSelfReferential},
		{name: "IDN normalized to punycode", raw: "https://münchen.example/straße", wantHost: "xn--mnchen-3ya.example"},
		{name: "IDN look-alike accepted but normalized", raw: "https://gооgle.example/", wantHost: "xn--ggle-55da.example"},
		{name: "punycode passthrough", raw: "https://xn--mnchen-3ya.example/x", wantHost: "xn--mnchen-3ya.example"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			normalized, err := ValidateDestination(tt.raw, testPlatformHost)
			if tt.wantCode != "" {
				var derr *DomainError
				if !errors.As(err, &derr) {
					t.Fatalf("ValidateDestination(%q) error = %v, want DomainError %s", tt.raw, err, tt.wantCode)
				}
				if derr.Code != tt.wantCode {
					t.Fatalf("code = %s, want %s (message %q)", derr.Code, tt.wantCode, derr.Message)
				}
				if derr.Message == "" {
					t.Fatal("rejection carries no human-readable message (FR-002)")
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidateDestination(%q) unexpected error: %v", tt.raw, err)
			}
			if tt.wantHost != "" && !strings.Contains(normalized, tt.wantHost) {
				t.Errorf("normalized = %q, want host %q", normalized, tt.wantHost)
			}
		})
	}
}
