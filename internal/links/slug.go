package links

import (
	"crypto/rand"
	"fmt"
	"strings"
)

// SlugAlphabet is the 31-character look-alike-free alphabet (ADR-002, R1):
// lowercase a–z minus i, l, o, plus digits 2–9. Excluding i/l/1 and o/0
// keeps every slug unambiguous when read aloud or retyped (FR-004).
const SlugAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

// SlugLength is fixed: 31^7 ≈ 27.5 billion slugs against retirement-driven
// namespace consumption (ADR-002), within the spec's "8 or fewer".
const SlugLength = 7

// reservedPaths guarantees generated slugs can never shadow a platform page
// (FR-005). Edge routing is the second line of defense (plan §Routing).
var reservedPaths = map[string]struct{}{
	"api": {}, "auth": {}, "about": {}, "privacy": {}, "dashboard": {},
	"assets": {}, "static": {}, "public": {}, "robots.txt": {},
	"sitemap.xml": {}, "favicon.ico": {}, "healthz": {}, "metrics": {},
	"login": {}, "logout": {}, "signin": {}, "signout": {}, "terms": {},
	"contact": {}, "report": {}, "docs": {}, "help": {}, "status": {},
}

// IsReservedPath reports whether a candidate path segment is reserved for
// the platform's own pages. Matching is case-insensitive.
func IsReservedPath(s string) bool {
	_, ok := reservedPaths[strings.ToLower(s)]
	return ok
}

// GenerateSlug returns a cryptographically random slug. It never returns a
// reserved path (defense in depth: no current reserved word is even
// producible — each contains an excluded character or has length ≠ 7).
func GenerateSlug() (string, error) {
	for {
		buf := make([]byte, SlugLength)
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("links: slug entropy: %w", err)
		}
		b := make([]byte, SlugLength)
		for i, v := range buf {
			b[i] = SlugAlphabet[int(v)%len(SlugAlphabet)]
		}
		slug := string(b)
		if !IsReservedPath(slug) {
			return slug, nil
		}
	}
}

// ValidSlug reports whether s has the exact shape of a generated slug.
// redirectd uses it to route malformed paths to the never-existed page
// without a lookup.
func ValidSlug(s string) bool {
	if len(s) != SlugLength {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !strings.ContainsRune(SlugAlphabet, rune(s[i])) {
			return false
		}
	}
	return true
}
