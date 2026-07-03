# Data Model: URLBase

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md)

PostgreSQL is the source of truth. Redis holds only reconstructible or
transient state (cache entries, sessions, rate-limit counters) and is never
authoritative. Central invariant (ADR-001): **link rows are never physically
deleted; slugs are retired, never reissued.**

## Entity: links

| Column | Type | Constraints | Notes |
|--------|------|-------------|-------|
| id | bigint identity | PK | internal only; slugs are the public key |
| slug | text | **UNIQUE**, NOT NULL, immutable | 7 chars, 31-char alphabet (R1); uniqueness holds over all rows incl. tombstones (FR-007) |
| destination | text | NULL only when status='deleted' | ≤ 2048 chars, http/https (FR-001); **scrubbed to NULL on tombstoning** |
| owner_account_id | bigint | FK → accounts, NULL | NULL for anonymous links; **scrubbed to NULL on tombstoning and on account deletion** |
| status | enum | NOT NULL | `active`, `deactivated`, `suspended`, `disabled`, `deleted` (see state machine) |
| expires_at | timestamptz | NULL | absolute UTC instant (R15); anonymous: created_at + 30 days; creator-set: end of chosen day UTC; editable while active, never after expiry (FR-009) |
| screening_status | enum | NOT NULL | `passed`, `pending_recheck`, `flagged` (FR-026–028) |
| report_count | int | NOT NULL default 0 | ≥ 5 triggers suspension (FR-031) |
| total_clicks | bigint | NOT NULL default 0 | lifetime total (FR-033), incremented by the click batch worker |
| created_at | timestamptz | NOT NULL | shown on dashboard and preview (FR-021, FR-029) |
| updated_at | timestamptz | NOT NULL | last-write-wins audit point (FR-025) |

Indexes: `UNIQUE(slug)`; `(owner_account_id, created_at desc)` for the
dashboard; `(screening_status)` partial on `pending_recheck` for the re-check
worker.

**Effective state at read time** = stored `status` ⊕ expiry comparison: a link
with `status='active'` and `expires_at <= now()` is **expired-by-date** — a
derived state, deliberately not a stored transition, so no sweeper or
invalidation event exists and a click at the boundary is a pure timestamp
comparison (FR-014, ADR-003). Cache entries carry `{destination, status,
expires_at}` so the same evaluation runs against cached data.

### Link state machine (stored status)

```text
                 ┌────────────┐ owner deactivates  ┌─────────────┐
   create ──────►│   active   │───────────────────►│ deactivated │
                 │            │◄───────────────────│             │
                 └─┬───┬───┬──┘ owner reactivates  └──────┬──────┘
                   │   │   │                              │
   5 reports or    │   │   │ owner/account deletes        │ owner/account deletes
   flagged recheck │   │   └──────────────► deleted ◄─────┘
                   ▼   │                   (tombstone:      ▲
             suspended │ operator           destination +   │ operator may also
                   │   │ disables           owner scrubbed; │ tombstone via
                   │   ▼                    slug retained   │ disable→delete if
                   │ disabled               forever)        │ warranted
   operator        │ (permanent)
   clears ─────────┘ or operator confirms → disabled
   (back to active)
```

- `expired-by-date` is derived, never stored; an expired link accepts **no**
  further transitions except deletion (tombstoning) — reactivation and expiry
  edits are refused (clarification: expired stays expired).
- `deleted` is terminal. Tombstoning scrubs `destination` and
  `owner_account_id`; `slug`, `status`, `created_at` survive permanently.
- `suspended` (auto: report threshold or flagged re-check) is cleared only by
  the operator: → `active` (dismissed) or → `disabled` (confirmed).
- Every transition into `deactivated`, `deleted`, `suspended`, `disabled`
  emits a cache invalidation (ADR-003); transitions out of them do too.

### Gone-page mapping (FR-013, R3)

| Effective state | Page | HTTP |
|-----------------|------|------|
| never existed | "unknown link" | 404 |
| deactivated | "deactivated by its creator" | 404 |
| expired-by-date | "expired" | 410 |
| deleted | "deleted" | 410 |
| suspended / disabled | "unavailable" (no destination, no review detail) | 404 |

## Entity: accounts

| Column | Type | Constraints | Notes |
|--------|------|-------------|-------|
| id | bigint identity | PK | |
| email | citext | UNIQUE, NOT NULL | normalized; the merge key across providers (FR-019, R14) |
| google_sub | text | UNIQUE, NULL | set on first Google sign-in |
| github_id | text | UNIQUE, NULL | set on first GitHub sign-in |
| display_name | text | NULL | from provider profile; personal data |
| status | enum | NOT NULL | `active`, `disabled` (operator ban, FR-032) |
| created_at | timestamptz | NOT NULL | |

**Self-deletion (FR-020)**: within one transaction — tombstone every owned
link (scrub + status `deleted`), then **hard-delete the account row**; session
revocation via the Redis per-account index precedes the commit. No personal
data survives; slug retirement survives on the (already scrubbed) link rows.

**Operator disable**: `status='disabled'`, all sessions revoked, sign-in
refused; the row is retained so the ban holds (this retention is disclosed on
the privacy page).

## Entity: click_events

| Column | Type | Constraints | Notes |
|--------|------|-------------|-------|
| id | bigint identity | PK | |
| link_id | bigint | FK → links, NOT NULL | survives tombstoning (aggregates retained indefinitely, per clarification) |
| clicked_at | timestamptz | NOT NULL | batch-inserted by the redirectd worker (ADR-005) |
| source | text | NOT NULL | registrable domain from Referer, else `direct` (R9) |
| country | char(2) | NOT NULL | ISO code from in-request GeoLite2 lookup, `ZZ` if unresolvable |

**There is deliberately no IP, user-agent, session, or visitor column** — the
schema itself enforces FR-035; an integration test asserts the column set.
Crawler-attributed requests are dropped before emission (FR-036) and never
reach this table. Index: `(link_id, clicked_at desc)` serving the 7/30-day
windows and breakdowns (FR-033/034). Retention: indefinite (clarification);
a daily-rollup table is **deferred** until measurement shows the window
queries breaching budgets (Principle II).

## Entity: reports

| Column | Type | Constraints | Notes |
|--------|------|-------------|-------|
| id | bigint identity | PK | |
| link_id | bigint | FK → links, NOT NULL | |
| reason | text | NULL | optional free text, length-capped |
| status | enum | NOT NULL | `queued`, `dismissed`, `actioned` |
| created_at | timestamptz | NOT NULL | |

No reporter identity is stored (accountless reporting, FR-030); intake
rate-limiting uses transient Redis counters only (R5/R6). `report_count` on
links is maintained transactionally with report insertion; crossing 5 flips
the link to `suspended` in the same transaction (FR-031).

## Redis keyspace (transient / reconstructible only)

| Key pattern | Value | TTL | Purpose |
|-------------|-------|-----|---------|
| `link:{slug}` | `{destination, status, expires_at}` | 24h | hot-slug cache tier (ADR-003) |
| `session:{id}` | account id + metadata | 30d rolling | ADR-006 |
| `account_sessions:{account_id}` | set of session ids | matches sessions | revoke-all (FR-020, FR-032) |
| `ratelimit:create:{ip}` | ZSET of timestamps | 1h | FR-010; IP transient by TTL |
| `ratelimit:report:{ip}` | ZSET of timestamps | 1h | R6 |
| `oauth_state:{state}` | provider + redirect nonce | 10m | code-flow CSRF |

## Validation rules (enforced in `internal/links` / `internal/safety`)

- Destination: http/https only; ≤ 2048 chars; parses as a URL; host does not
  resolve to the platform's own domain(s) (FR-001–003). Each rejection reason
  has its own error code and human-readable message (FR-002).
- Expiry date: today or later at creation; edits allowed only while the link
  is active and not yet expired; removal allowed in the same window (FR-009).
- Report reason: optional, ≤ 1000 chars.
- Slug (on lookup): exactly 7 chars of the R1 alphabet — anything else routes
  to the never-existed page without a database query.
