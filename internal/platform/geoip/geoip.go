// Package geoip provides in-request country lookup from a local MaxMind
// GeoLite2-Country database. The visitor's network address is used only
// during the handling of the click's request and is never persisted (FR-035,
// R17).
package geoip

import (
	"fmt"
	"net"
	"sync"

	"github.com/oschwald/geoip2-golang"

	"urlbase/internal/analytics"
)

// Lookup resolves a network address to an ISO 3166-1 alpha-2 country code,
// returning analytics.CountryUnknown when the address can't be geolocated.
type Lookup struct {
	mu sync.RWMutex
	db *geoip2.Reader
}

// Open opens the MaxMind database at path. If the file is missing or
// unreadable, the Lookup degrades to always returning CountryUnknown —
// redirectd keeps serving, country breakdowns show "unknown" (R17).
func Open(path string) (*Lookup, error) {
	if path == "" {
		return &Lookup{}, nil
	}
	db, err := geoip2.Open(path)
	if err != nil {
		// Degrade rather than fail: country is a feature, not a redirect
		// requirement.
		return &Lookup{}, nil
	}
	return &Lookup{db: db}, nil
}

// Country returns the country code for the given IP. If the database is
// unavailable or the address can't be resolved, it returns CountryUnknown.
// The address is used only within this call and is never stored.
func (l *Lookup) Country(ip net.IP) string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if l.db == nil {
		return analytics.CountryUnknown
	}
	country, err := l.db.Country(ip)
	if err != nil || country.Country.IsoCode == "" {
		return analytics.CountryUnknown
	}
	return country.Country.IsoCode
}

// Close releases the underlying database handle.
func (l *Lookup) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.db == nil {
		return nil
	}
	if err := l.db.Close(); err != nil {
		return fmt.Errorf("geoip: close: %w", err)
	}
	l.db = nil
	return nil
}

// ParseIP wraps net.ParseIP for the handler's convenience.
func ParseIP(s string) net.IP {
	return net.ParseIP(s)
}
