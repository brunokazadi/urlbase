package links

import (
	"net/url"
	"strings"

	"golang.org/x/net/idna"
)

// DestinationForms returns the destination URL with its host rendered in
// Unicode and in punycode (ASCII) form. When the host is already ASCII
// (no internationalized characters), both forms are identical. The preview
// page shows both when they differ so deceptive look-alike domains are
// visible for what they are (FR-029, R8).
//
// The path and query are left exactly as stored (no re-encoding) so the
// visitor sees the URL they'd actually visit. Both forms are computed from
// the host so the function works whether the input is unicode or punycode.
func DestinationForms(destination string) (unicode, punycode string) {
	u, err := url.Parse(destination)
	if err != nil || u.Host == "" {
		return destination, destination
	}
	host := u.Hostname()
	unicodeHost, err := idna.Lookup.ToUnicode(host)
	if err != nil {
		return destination, destination
	}
	asciiHost, err := idna.Lookup.ToASCII(unicodeHost)
	if err != nil {
		return destination, destination
	}
	port := ""
	if u.Port() != "" {
		port = ":" + u.Port()
	}
	unicode = strings.Replace(destination, host+port, unicodeHost+port, 1)
	punycode = strings.Replace(destination, host+port, asciiHost+port, 1)
	return unicode, punycode
}

// IDNDiffers reports whether the destination's host has distinct Unicode and
// punycode forms — i.e. it's an internationalized domain the preview should
// render transparently.
func IDNDiffers(destination string) bool {
	u, p := DestinationForms(destination)
	return u != p
}
