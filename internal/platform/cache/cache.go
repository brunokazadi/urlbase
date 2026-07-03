// Package cache implements the redirect read path's tiering: in-process LRU
// → Redis → loader (PostgreSQL). Entries carry status and expiry timestamp so
// redirect-time evaluation never needs a database hit for a cached slug and
// expiry needs no invalidation event (ADR-003, FR-014).
package cache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/hashicorp/golang-lru/v2/expirable"
	"github.com/redis/go-redis/v9"

	"urlbase/internal/links"
)

// Entry is the cached view of a link: exactly what redirect-time evaluation
// and the preview page need, and nothing more.
type Entry struct {
	LinkID      int64        `json:"i,omitempty"`
	Destination string       `json:"d"`
	Status      links.Status `json:"s"`
	ExpiresAt   *time.Time   `json:"e,omitempty"`
	CreatedAt   time.Time    `json:"c,omitempty"`
}

// Loader fetches from the source of truth; nil means the slug never existed.
type Loader func(ctx context.Context, slug string) (*Entry, error)

// Tier labels for metrics (Principle VI: hot/cold latency is a budget).
const (
	TierLRU   = "lru"
	TierRedis = "redis"
	TierDB    = "db"
)

const (
	lruSize  = 10_000
	lruTTL   = 5 * time.Second // bounds cross-instance staleness inside SC-011's 10s
	redisTTL = 24 * time.Hour
	keyPfx   = "link:"
)

// Cache is safe for concurrent use. rdb may be nil (degraded mode: LRU + DB
// only), per the redirectd contract's graceful-degradation requirement.
type Cache struct {
	lru  *expirable.LRU[string, Entry]
	rdb  *redis.Client
	load Loader
}

func New(rdb *redis.Client, load Loader) *Cache {
	return &Cache{
		lru:  expirable.NewLRU[string, Entry](lruSize, nil, lruTTL),
		rdb:  rdb,
		load: load,
	}
}

// Resolve walks LRU → Redis → loader and reports which tier answered.
// A (nil, tier, nil) result means the slug does not exist.
func (c *Cache) Resolve(ctx context.Context, slug string) (*Entry, string, error) {
	if entry, ok := c.lru.Get(slug); ok {
		return &entry, TierLRU, nil
	}

	if c.rdb != nil {
		raw, err := c.rdb.Get(ctx, keyPfx+slug).Bytes()
		if err == nil {
			var entry Entry
			if jsonErr := json.Unmarshal(raw, &entry); jsonErr == nil {
				c.lru.Add(slug, entry)
				return &entry, TierRedis, nil
			}
			// Corrupt cache entry: fall through to the source of truth.
		}
		// redis.Nil or transport error both fall through: Redis loss
		// degrades latency, never availability.
	}

	entry, err := c.load(ctx, slug)
	if err != nil {
		return nil, TierDB, err
	}
	if entry == nil {
		return nil, TierDB, nil
	}

	c.lru.Add(slug, *entry)
	if c.rdb != nil {
		if raw, err := json.Marshal(entry); err == nil {
			// Best effort: a failed cache fill must not fail the redirect.
			_ = c.rdb.Set(ctx, keyPfx+slug, raw, redisTTL).Err()
		}
	}
	return entry, TierDB, nil
}

// Invalidate removes a slug from Redis and the local LRU. It backs the
// event-transitions (deactivate/delete/suspend/disable, and their reversals);
// other instances' LRUs age out within lruTTL, inside the SC-011 budget.
func (c *Cache) Invalidate(ctx context.Context, slug string) error {
	c.lru.Remove(slug)
	if c.rdb == nil {
		return nil
	}
	return c.rdb.Del(ctx, keyPfx+slug).Err()
}
