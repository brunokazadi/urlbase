# Contract: redirectd HTTP

Public, unauthenticated, cookie-free. Every response carries
`X-Robots-Tag: noindex` (SC-006) and **never** a `Set-Cookie` header (FR-012 —
asserted by contract test). No response requires client script.

## GET /{slug}

Resolve and redirect.

| Effective state | Response |
|-----------------|----------|
| active, not expired | `302 Found`, `Location: <destination>`, `Cache-Control: private, no-cache` (ADR-004) |
| never existed / malformed slug | `404`, "unknown link" page |
| deactivated | `404`, "deactivated" page |
| expired-by-date | `410`, "expired" page |
| deleted (tombstone) | `410`, "deleted" page |
| suspended / disabled | `404`, "unavailable" page (no destination, no review detail) |

Side effect on 302 only: a click event `{link_id, clicked_at, source,
country}` is buffered asynchronously (ADR-005) unless the user agent matches
the crawler list (FR-036). Emission never delays the response (FR-038).
Expiry is evaluated against the (possibly cached) `expires_at` instant at
request time (FR-014).

## GET /{slug}+

Preview instead of redirect (FR-029). Same state table as above except:

- **active, not expired** → `200`, preview page showing: full destination URL
  with the host rendered in Unicode **and** punycode forms when they differ
  (R8); creation date; a "continue" link to `/{slug}`; a report form posting
  to apid (`POST /api/reports`) — plain HTML form, no script required.
- Non-resolving states render the corresponding status page; the destination
  is never shown for suspended/disabled/deleted links (spec assumption).

Previews are **not** counted as clicks; following "continue" is (it traverses
`GET /{slug}`).

## GET /healthz

`200` when PostgreSQL and Redis are reachable; degraded detail in body for
the platform health check (ADR-009). Redis loss is degraded (serve from
PostgreSQL), not down.

## GET /metrics

Prometheus format, private network only: redirect latency histograms
partitioned by cache tier (hot/cold — validates SC-002), cache hit/miss per
tier, click-buffer depth and drop counter (ADR-005 loss visibility),
gone-page counts by state, crawler exclusions.

## Error semantics

redirectd has no request bodies and no 5xx paths besides genuine internal
failure (`500` with a human-readable static page). It must keep serving
cached/DB-backed redirects when Redis is unavailable (LRU → PostgreSQL) —
availability of the redirect path degrades gracefully (SC-004).
