package analytics

import (
	"net/url"
	"strings"
)

// ClassifySource derives the traffic source from a Referer header: the
// referring site's registrable domain, or "direct" when absent or unusable
// (FR-034, R9). No UTM parsing, no client hints — those would need scripts
// or identifiers (FR-012/FR-035).
func ClassifySource(referer string) string {
	if referer == "" {
		return SourceDirect
	}
	u, err := url.Parse(referer)
	if err != nil || u.Host == "" {
		return SourceDirect
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return SourceDirect
	}
	// Registrable domain: strip the leading label unless this is already a
	// bare domain. This is a pragmatic eTLD+1 approximation; MaxMind/PSL
	// precision isn't required for source grouping.
	labels := strings.Split(host, ".")
	if len(labels) <= 2 {
		return host
	}
	return strings.Join(labels[len(labels)-2:], ".")
}
