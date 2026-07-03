# Contract: apid HTTP

JSON API + OAuth endpoints. Session cookie: httpOnly, Secure, SameSite=Lax
(ADR-006). All state-changing routes require the CSRF double-submit token
(header `X-CSRF-Token` matching cookie) — 403 on mismatch. Error body shape
everywhere:

```json
{ "error": { "code": "machine_readable_code", "message": "human-readable, specific, actionable" } }
```

## Auth

### GET /auth/{provider}/start          (provider ∈ google|github)
`302` to the provider's authorization URL; `state` nonce stored in Redis
(10m TTL).

### GET /auth/{provider}/callback
- Success: create-or-match account by **verified** email (FR-019, R14); set
  session cookie; `302 /dashboard`.
- User cancelled / provider error / unverified email: `302` to a web error
  surface with a specific `reason` code the UI renders in plain language with
  retry, and — when the provider looks unavailable — a suggestion to use the
  other provider (FR-017/018).

### POST /auth/logout
Revokes the current session. `204`.

## Account

### GET /api/me
`200 {account: {email, display_name, created_at}}` or `401`.

### DELETE /api/me
Requires body `{"confirm": "delete my account and links"}` (the UI collects
this after naming the consequence, FR-020). Tombstones all owned links,
revokes all sessions, hard-deletes the account. `204`. Idempotent within the
session's lifetime (subsequent calls `401` — session gone).

## Links

### POST /api/links
Anonymous or authenticated. Body: `{"destination": "...", "expires_on": "YYYY-MM-DD"?}`
(`expires_on` only honored for authenticated creators — FR-009; anonymous
requests with it get `422 expiry_requires_account`).

- `201 {slug, short_url, destination, status, created_at, expires_at, permanent}`
  — for anonymous creations `expires_at` = created+30d and the response body
  carries `"anonymous_expiry_notice"` text for the UI (FR-008).
- `400` with specific codes: `scheme_not_http`, `url_malformed`, `url_too_long`,
  `self_referential` (FR-002/003).
- `403 destination_flagged` — non-accusatory message + contact path (FR-026).
- `422 expiry_in_past` | `expiry_requires_account`.
- `429` + `Retry-After` seconds, message "slow down — try again in X minutes"
  (anonymous only, 5/rolling hour, FR-010).
- `503 screening_unavailable` — anonymous only, transparent message; signed-in
  creation proceeds with `screening_status=pending_recheck` (FR-027).

Slug generation collisions are retried server-side and never surface (FR-006).

### GET /api/links?q=&cursor=
Authenticated. Owner's links: `{items: [{slug, short_url, destination, status,
effective_status, created_at, expires_at, total_clicks}], next_cursor}`.
`q` searches destination and slug (FR-021/022). `effective_status` folds in
expiry so the dashboard and redirectd always agree (single instant, R15).

### PATCH /api/links/{slug}
Authenticated, owner only. Body any of:
`{"action": "deactivate" | "reactivate"}` or
`{"expires_on": "YYYY-MM-DD" | null}` (set/change/remove expiry — active,
not-yet-expired links only; FR-009).
- `200` updated resource. **Last write wins — no version preconditions**
  (FR-025); `updated_at` reflects the winner.
- `409 link_expired` (expired links accept no changes) | `409 link_deleted`.
- Deactivate/reactivate trigger cache invalidation (≤ 10s propagation,
  FR-023/SC-011).

### DELETE /api/links/{slug}
Authenticated, owner only. Tombstones (ADR-001): `204`. Permanent; the UI
confirms first (FR-024). Cache invalidation immediate.

## Analytics

### GET /api/links/{slug}/analytics?window=7d|30d
Authenticated, owner only (anonymous links have no owner and no analytics
surface). `200`:

```json
{
  "window": "7d",
  "total_clicks_lifetime": 123,
  "clicks_by_day": [{"day": "2026-07-01", "count": 5}],
  "by_source": [{"source": "direct", "count": 40}],
  "by_country": [{"country": "US", "count": 31}]
}
```

Freshness ≤ 60s from click (FR-037/SC-010).

## Reports

### POST /api/reports
Unauthenticated (FR-030). Body `{"slug": "...", "reason": "..."?}`.
- `202` queued (also when the slug doesn't resolve publicly — no oracle for
  slug existence).
- `429` + `Retry-After` (per-IP limit, R6).
The 5th queued report on a link suspends it transactionally (FR-031) and
invalidates its cache entry.

## Ops endpoints

`GET /healthz`, `GET /metrics` (private) — session-store health, screening
circuit state, re-check queue depth, rate-limit hit counters, OAuth failure
counts by provider.
