package links

import (
	"strings"
	"testing"
)

func TestSlugAlphabetExcludesLookAlikes(t *testing.T) {
	for _, forbidden := range []string{"0", "o", "1", "l", "i", "O", "I", "L"} {
		if strings.Contains(SlugAlphabet, forbidden) {
			t.Errorf("alphabet contains look-alike character %q (FR-004)", forbidden)
		}
	}
	if len(SlugAlphabet) != 31 {
		t.Errorf("alphabet length = %d, want 31 (R1)", len(SlugAlphabet))
	}
	seen := map[rune]bool{}
	for _, r := range SlugAlphabet {
		if seen[r] {
			t.Errorf("alphabet has duplicate rune %q", r)
		}
		seen[r] = true
	}
}

func TestGenerateSlugShapeAndCharset(t *testing.T) {
	for range 500 {
		slug, err := GenerateSlug()
		if err != nil {
			t.Fatalf("GenerateSlug() error: %v", err)
		}
		if len(slug) != SlugLength {
			t.Fatalf("slug %q length = %d, want %d", slug, len(slug), SlugLength)
		}
		for _, r := range slug {
			if !strings.ContainsRune(SlugAlphabet, r) {
				t.Fatalf("slug %q contains %q outside the alphabet", slug, r)
			}
		}
		if IsReservedPath(slug) {
			t.Fatalf("GenerateSlug() produced reserved path %q (FR-005)", slug)
		}
	}
}

func TestIsReservedPath(t *testing.T) {
	tests := []struct {
		name string
		path string
		want bool
	}{
		{"api route", "api", true},
		{"auth route", "auth", true},
		{"about page", "about", true},
		{"privacy page", "privacy", true},
		{"dashboard", "dashboard", true},
		{"robots file", "robots.txt", true},
		{"sitemap", "sitemap.xml", true},
		{"healthz", "healthz", true},
		{"metrics", "metrics", true},
		{"assets", "assets", true},
		{"case-insensitive reservation", "About", true},
		{"ordinary candidate", "abcdefg", false},
		{"another candidate", "x7k2m9p", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsReservedPath(tt.path); got != tt.want {
				t.Errorf("IsReservedPath(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestValidSlug(t *testing.T) {
	tests := []struct {
		name string
		slug string
		want bool
	}{
		{"well-formed", "abcdefg", true},
		{"digits allowed", "a234567", true},
		{"too short", "abcdef", false},
		{"too long", "abcdefgh", false},
		{"contains excluded i", "abcdefi", false},
		{"contains excluded 0", "abcdef0", false},
		{"contains uppercase", "Abcdefg", false},
		{"contains dash", "abc-efg", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidSlug(tt.slug); got != tt.want {
				t.Errorf("ValidSlug(%q) = %v, want %v", tt.slug, got, tt.want)
			}
		})
	}
}
