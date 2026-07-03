package analytics

import "time"

// ClickEvent is a single redirect observation, emitted by redirectd and
// batched into PostgreSQL. It deliberately carries no IP, user-agent, session,
// or per-visitor identifier of any kind (FR-035) — the schema and the
// emission path both enforce this.
type ClickEvent struct {
	LinkID    int64
	ClickedAt time.Time
	Source    string // registrable domain from Referer, else "direct" (FR-034, R9)
	Country   string // ISO 3166-1 alpha-2, "ZZ" if unresolvable (FR-034)
}

// CountryUnknown is the bucket for clicks whose country couldn't be derived.
const CountryUnknown = "ZZ"

// SourceDirect is the bucket for absent or unusable referrer information.
const SourceDirect = "direct"

// Window is a queryable time window for an owner's analytics (FR-033).
type Window string

const (
	Window7Days  Window = "7d"
	Window30Days Window = "30d"
)

func (w Window) Duration() time.Duration {
	switch w {
	case Window7Days:
		return 7 * 24 * time.Hour
	case Window30Days:
		return 30 * 24 * time.Hour
	default:
		return 30 * 24 * time.Hour
	}
}
