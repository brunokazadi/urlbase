# ADR-003: Cache tiering, status-carrying entries, event-based invalidation

**Status**: Accepted · 2026-07-03

## Context

Redirects must complete in 50ms p95 / 120ms p99 for frequently used links
(SC-002); deactivation must propagate within seconds — SC-011 fixes the bound
at 10 (FR-023); and a link expiring while cached must still resolve
consistently at the boundary (FR-014).

## Decision

**Read path: in-process LRU → Redis → PostgreSQL.**

- LRU: 10,000 entries, 5-second TTL. Zero-network reads for the hot set —
  the p95 budget cannot afford a network hop on every request.
- Redis: 24-hour TTL, refreshed on fill. Shared across instances.
- PostgreSQL: source of truth; a miss fills both tiers.

**Entries carry `{destination, status, expires_at}`** — not just the
destination. Redirect-time evaluation (`links.Effective`) runs against the
cached record, so a cached slug never needs a database hit and a link that
expires while cached flips to the expired page at the boundary instant with
**no invalidation event of any kind**.

**Invalidation is event-based and only for events.** Deactivate, delete,
suspend, disable — and their reversals — are events rather than timestamp
comparisons; each performs an explicit Redis DEL plus a local LRU remove.
Other instances' LRUs age out within the 5-second TTL, keeping worst-case
propagation at DEL + 5s, inside the 10-second SC-011 budget. Expiry needs
none of this.

**Degradation**: Redis loss removes a tier, never availability — redirectd
falls through LRU → PostgreSQL and keeps serving (SC-004).

## Alternatives considered

- Redis-only (no LRU): spends most of the 50ms p95 on a network round trip
  per redirect; no headroom.
- Pub/sub LRU invalidation across instances: machinery to beat a 5-second
  TTL — rejected per Principle II.
- Destination-only cache entries: every expiry-capable link would need a DB
  hit or an expiry sweeper + invalidation events (rejected in ADR-001).

## Consequences

- A reactivated link may show the deactivated page for up to 5s on other
  instances — inside budget, and reactivation is not latency-critical.
- Cache metrics label the answering tier, making SC-002's hot/cold split
  directly observable (Principle VI).
