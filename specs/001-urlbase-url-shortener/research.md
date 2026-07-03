# Phase 0 Research: URLBase

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-07-02

Each entry: Decision / Rationale / Alternatives considered. All NEEDS
CLARIFICATION items from Technical Context are resolved here; the five
behavioral clarifications were already encoded in the spec.

## R1. Slug alphabet and length (feeds ADR-002)

- **Decision**: Alphabet = lowercase `a–z` minus `i`, `l`, `o` (23 letters) +
  digits `2–9` (8 digits) = **31 characters**; fixed slug length **7**;
  cryptographically random generation; namespace 31⁷ ≈ 27.5 billion.
- **Rationale**: Excludes every classic look-alike pair (`0/o`, `1/l/i`); fixed
  length satisfies the spec's "8 or fewer"; at a projected 10M links lifetime,
  per-generation collision odds ≈ 0.04%, so constraint-backed retry (R2) is
  invisible in practice while retirement (never reclaiming slugs) still leaves
  four orders of magnitude of headroom.
- **Alternatives**: Crockford base32 (rejected: keeps `0` and `1`); base58
  (rejected: mixed case is hostile to verbal sharing and case-insensitive
  typing); length 8 (rejected: 7 already gives sufficient namespace; shorter is
  better for the product).

## R2. Collision handling and platform-page guarantee (feeds ADR-002)

- **Decision**: `UNIQUE` constraint on `links.slug` over **all** rows including
  tombstones; on insert conflict, generate a new slug and retry (bounded at 5
  attempts, alert metric on retry > 1). A static **reserved-path list** (`api`,
  `auth`, `about`, `privacy`, `dashboard`, `assets`, `robots.txt`,
  `sitemap.xml`, health/metrics paths, and all current + future web routes) is
  checked at generation; edge routing sends reserved paths to web/apid before
  slug resolution, so even a list omission cannot shadow a platform page.
- **Rationale**: The database constraint is the only authority that survives
  concurrent generation (spec edge case: exactly one kept, retry invisible).
  Defense in depth for FR-005: generation-time list + routing precedence.
- **Alternatives**: advisory locks or pre-allocation (rejected: more machinery
  than a retry loop); checking existence before insert (rejected: TOCTOU race —
  the constraint is still needed, so the pre-check adds nothing).

## R3. Gone-page status codes (feeds FR-013 contract)

- **Decision**: never-existed → **404**; expired → **410**; deleted → **410**;
  deactivated → **404** (with its own distinct page explaining the link is
  currently unavailable); suspended/operator-disabled → **404** with a neutral
  "unavailable" page that does not reveal the destination or the review state.
- **Rationale**: 410 promises permanence — correct for expired (irreversible
  per clarification) and deleted (irreversible by design). Deactivated links
  can be reactivated, so 410 would lie to caches and crawlers; 404 is the
  honest "not here now". All five pages are distinct, human-readable, and
  carry `X-Robots-Tag: noindex`.
- **Alternatives**: 410 for deactivated (rejected: reactivation contradicts
  permanence); 451 for suspended (rejected: not a legal demand); 503 (rejected:
  signals server fault and invites retries).

## R4. Redirect status code (feeds ADR-004)

- **Decision**: **302 Found** for redirect responses (307 acceptable
  equivalent for GET; 302 chosen as the conventional shortener answer), with
  `Cache-Control: private, no-cache` so intermediaries never serve a redirect
  without the origin seeing it. **Never 301.**
- **Rationale**: A browser-cached 301 permanently bypasses the service:
  clicks stop being counted (FR-038) and deactivation stops working (FR-023).
- **Alternatives**: 301 (rejected above); 308/307 permanent/temporary pair
  (307 fine, 308 has the same caching problem as 301).

## R5. Anonymous rate limiting (feeds FR-010)

- **Decision**: per-IP **sliding-window counter in Redis** (sorted-set of
  timestamps), limit 5 per rolling hour, key TTL = 1h so the IP disappears
  with the window; responses over the limit return 429 with `Retry-After` and
  a human-readable "slow down — you can create another link in X minutes".
- **Rationale**: Sliding window gives an exact, honest retry-after (spec:
  "retry after X"); TTL-bounded keys keep visitor IPs transient operational
  data, which the privacy page discloses (plan mandate).
- **Alternatives**: fixed-window counters (rejected: burst at window edges and
  imprecise retry-after); GCRA (fine, but the ZSET window is simpler to reason
  about at 5/hour cardinality).

## R6. Report intake limit (plan-supplied default; spec left it tunable)

- **Decision**: 5 reports per rolling hour per IP, same mechanism as R5,
  config-overridable. Auto-suspension threshold: 5 reports per link
  (clarified in spec, FR-031).

## R7. Malicious-URL screening source (feeds internal/safety)

- **Decision**: **Google Safe Browsing Lookup API (v4)** behind the
  `safety.Screener` interface; deployments configure the API key; a **fake**
  implementation backs all tests and local dev. Links created during an outage
  by signed-in creators get `screening_status = pending_recheck`; an apid
  background worker re-screens on recovery and suspends any flagged link
  (FR-028).
- **Rationale**: The spec requires "a malicious-URL reputation source";
  Safe Browsing is the boring, proven, free-tier choice (Principle II). The
  consumer-owned interface keeps the domain testable and the vendor swappable
  (Principle IV).
- **Alternatives**: URLhaus/PhishTank (rejected as primary: narrower
  coverage; may be added behind the same interface later); Safe Browsing
  Update API with local hash DB (rejected: real-time lookup is simpler and
  latency only affects the write path, not redirects).

## R8. IDN true-form rendering on previews (feeds FR-029)

- **Decision**: previews always show the destination's host in **both** forms
  when they differ: the Unicode form and the punycode (`xn--…`) form, using
  `golang.org/x/net/idna` (Lookup profile). Mixed-script or
  confusable-looking hosts are simply exposed by this dual rendering — no
  heuristic blocking at preview time.
- **Rationale**: The spec asks that deceptive look-alikes be "visible for what
  they are"; showing the punycode form alongside the pretty form does exactly
  that without maintaining a confusables policy.
- **Alternatives**: Unicode confusables detection with warnings (deferred:
  adds a policy surface with no spec requirement; the dual display already
  satisfies the acceptance scenario).

## R9. Traffic-source classification (plan-supplied; flagged in plan Gaps)

- **Decision**: classify by `Referer` header → registrable domain (eTLD+1);
  absent or unparsable → **"direct"**. No UTM parsing, no client hints.
- **Rationale**: Only signal available without scripts or identifiers
  (FR-012/FR-035). Unknown-groups-as-direct is the spec's own rule.

## R10. Crawler exclusion list (feeds FR-036)

- **Decision**: an embedded, versioned user-agent pattern list (Googlebot,
  Bingbot, DuckDuckBot, Applebot, Ahrefs, Semrush, facebookexternalhit,
  Slack/Discord/Telegram link expanders, curl/wget/headless indicators, etc.)
  behind `analytics.BotDetector`; list updates are data-file changes with unit
  tests, never redirect-path changes.
- **Rationale**: "Known automated crawlers" (spec) is a list-membership
  problem; the interface keeps it testable and updatable (prompt requirement).
- **Alternatives**: reverse-DNS verification of claimed bots (rejected on the
  redirect path: network I/O in the latency budget); IP-range lists (rejected:
  maintenance burden without a requirement).

## R11. "Frequently used" operationalization for SC-002 (feeds k6 design)

- **Decision**: a link is "frequently used" iff it is cache-resident (LRU or
  Redis tier). The k6 scenario drives a hot set small enough to stay resident
  (assert 50ms p95 / 120ms p99) and a cold stream of cache-missing slugs
  (assert 250ms p99), concurrently, at ≥ 100 req/s total.
- **Rationale**: Matches the architecture's own definition of hot; makes the
  SLO benchmarkable without production traffic.

## R12. Cache parameters (feeds ADR-003)

- **Decision**: LRU: 10k entries, TTL 5s. Redis: TTL 24h, refreshed on read.
  Entries carry `{slug, destination, status, expires_at}` so redirect-time
  evaluation is purely local (FR-014). Deactivate/delete/suspend/disable
  perform explicit Redis DEL; the 5s LRU TTL bounds worst-case staleness to
  well inside the 10s propagation budget (SC-011). Expiry needs **no**
  invalidation event — it's a timestamp comparison against the cached instant.
- **Alternatives**: pub/sub LRU invalidation (rejected: machinery to beat a
  5-second TTL — Principle II); no LRU tier (rejected: Redis round-trip on
  every redirect spends most of the 50ms p95 budget on the network).

## R13. Sessions and CSRF (feeds ADR-006)

- **Decision**: opaque 256-bit session IDs in Redis (`session:{id}` →
  account, TTL 30 days rolling) plus a per-account index set enabling
  revoke-all on account deletion or operator disable. Cookie: httpOnly,
  Secure, SameSite=Lax, Path=/. CSRF: double-submit token required on all
  state-changing routes (SameSite=Lax alone doesn't cover all cross-site POST
  vectors).
- **Alternatives**: JWTs (rejected: no server-side revocation — account
  deletion and operator bans demand it; recorded in ADR-006).

## R14. OAuth account matching (feeds FR-019)

- **Decision**: accept only **verified** emails from providers (Google
  `email_verified`; GitHub primary verified email via the user emails API).
  Account lookup by normalized (lowercased) email; first sign-in creates the
  account, later sign-ins from either provider attach to it. Unverified email
  → sign-in refused with plain-language explanation.
- **Rationale**: Email-keyed merging (clarification) is only safe against
  account takeover if the email is provider-verified.

## R15. Expiry instant derivation (feeds ADR-001)

- **Decision**: creator picks a calendar date; stored as the UTC instant at
  the **end of that day** (`23:59:59.999Z`), per the spec assumption. One
  stored instant governs redirect evaluation, dashboard display (shown as the
  date with UTC noted), and the expired page. Anonymous links store
  `created_at + 30 days` exactly.

## R16. Coverage threshold (constitution requires the plan to fix it; spec silent)

- **Decision**: **80% line coverage** on `internal/` domain packages
  (`links`, `analytics`, `safety`, `identity`), merge-blocking in CI.
  Handlers/adapters are exercised by integration and e2e tiers instead of
  chasing a repo-wide number.

## R17. Country lookup (feeds FR-034/035)

- **Decision**: local **MaxMind GeoLite2-Country** database read in-process
  (`oschwald/geoip2-golang`); the client IP is read from the trusted proxy
  header, resolved to a country code in-request, and discarded — it never
  appears in any persisted row (asserted by an integration test that inspects
  the click_events schema and rows).
- **Alternatives**: external geo-IP API (rejected: per-click network call on
  the redirect path and a third-party receiving visitor IPs — both
  disqualifying).

## R18. Deployment target (feeds ADR-009)

- **Decision**: Fly.io (or Railway — equivalent shape): three containers
  (redirectd, apid, web) in one region, managed PostgreSQL and Redis,
  edge path-routing per plan. Health checks + automatic restarts. Risk note
  and multi-region trigger recorded in ADR-009.
