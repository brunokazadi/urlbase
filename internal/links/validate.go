package links

import (
	"net/url"
	"strings"

	"golang.org/x/net/idna"
)

// MaxDestinationLength bounds accepted destination URLs (FR-001).
const MaxDestinationLength = 2048

// ValidateDestination checks a submitted destination against FR-001–003 and
// returns it with the host normalized to its punycode (ASCII) form so one
// canonical value flows through screening, storage, and previews.
// platformHost is URLBase's own host; destinations pointing at it are
// refused (FR-003) — only the submitted URL itself is evaluated, onward
// redirect chains are not followed.
func ValidateDestination(raw, platformHost string) (string, error) {
	if len(raw) > MaxDestinationLength {
		return "", Errf(CodeURLTooLong,
			"That link is %d characters; the maximum is %d.", len(raw), MaxDestinationLength)
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "", Errf(CodeURLMalformed, "That doesn't look like a valid web address.")
	}

	switch u.Scheme {
	case "http", "https":
	default:
		return "", Errf(CodeSchemeNotHTTP,
			"Only http:// and https:// links can be shortened; this one starts with %q.", schemeShown(u.Scheme))
	}

	host := u.Hostname()
	if host == "" {
		return "", Errf(CodeURLMalformed, "That address has no website name in it.")
	}

	// Normalize internationalized domains to punycode (FR-001); the preview
	// page renders both forms so look-alikes are visible (FR-029).
	asciiHost, err := idna.Lookup.ToASCII(strings.ToLower(host))
	if err != nil {
		return "", Errf(CodeURLMalformed, "That website name contains characters that aren't allowed in domains.")
	}

	if strings.EqualFold(asciiHost, platformHost) {
		return "", Errf(CodeSelfReferential,
			"Short links can't point back at URLBase itself.")
	}

	if port := u.Port(); port != "" {
		u.Host = asciiHost + ":" + port
	} else {
		u.Host = asciiHost
	}
	return u.String(), nil
}

func schemeShown(s string) string {
	if s == "" {
		return "no scheme"
	}
	return s + ":"
}
