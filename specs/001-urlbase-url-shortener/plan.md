# Implementation Plan: URLBase — Fast, Safe, Honest URL Shortener

**Branch**: `001-urlbase-url-shortener` | **Date**: 2026-07-02 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/001-urlbase-url-shortener/spec.md`

## Summary

URLBase is built as a Go + TypeScript monorepo with **three deployables**. The
redirect path carries materially stricter latency (50ms p95) and availability
(99.9%) obligations than everything else, so per Constitution Principle IV it
is isolated as its own deployable and failure domain (**redirectd**). The write
path, identity, safety, and analytics queries live in a second Go service
(**apid**). Marketing pages and the dashboard are a Next.js frontend (**web**)
with no business logic. PostgreSQL is the single source of truth; Redis serves
the hot-slug cache, sessions, and rate-limit counters. The data model's central
invariant is **tombstoning**: links are never physically deleted, which
simultaneously delivers the distinct "deleted" page, permanent slug
retirement, and collision-safe generation.

## Technical Context

**Language/Version**: Go 1.25.x (redirectd, apid, opsctl); TypeScript 5.x strict on Node 22 LTS (web)

**Primary Dependencies**:
- Go: Gin (HTTP, both services — ADR-007), `golang.org/x/oauth2` (Google/GitHub code flow — no auth framework, Principle II), `pgx` (PostgreSQL), `go-redis` (cache/sessions/rate limits), `hashicorp/golang-lru/v2` (in-process hot cache), `oschwald/geoip2-golang` + local MaxMind GeoLite2-Country (in-request country lookup), `golang.org/x/net/idna` (IDN true-form rendering on previews)
- Web: Next.js (static marketing pages + client-rendered dashboard), no other runtime deps beyond React
- Test: `testcontainers-go` (PostgreSQL/Redis integration), Playwright (e2e + keyboard journeys + axe accessibility checks), k6 (load), Lighthouse CI (budgets)

**Storage**: PostgreSQL (source of truth: accounts, links, reports, click events); Redis (hot-slug cache, sessions, rate-limit counters — all reconstructible/transient)

**Testing**: table-driven Go unit tests for domain packages; testcontainers integration tests at the PostgreSQL/Redis boundaries; screening-interface fake (no test touches a live third party); Playwright e2e for critical journeys; k6 load test for SC-002/SC-003

**Target Platform**: Linux containers, single-region (Fly.io or Railway) with managed PostgreSQL and Redis (ADR-009)

**Project Type**: Web service monorepo — three deployables (redirectd, apid, web) + operator CLI (opsctl)

**Performance Goals**: redirects 50ms p95 / 120ms p99 (hot), 250ms p99 (cold); 100 redirects/s sustained; LCP < 1.5s on simulated 4G for marketing pages; click freshness ≤ 60s; deactivation propagation ≤ 10s

**Constraints**: no cookies and no script on the redirect path; no per-visitor identifiers anywhere in analytics; visitor IPs transient only (rate-limit counters with window-sized TTLs, in-request geo lookup); 99.9% redirect / 99.5% dashboard availability; WCAG 2.1 AA on all surfaces

**Scale/Scope**: 100 redirects/s spec ceiling; slug namespace 31⁷ ≈ 27.5B against projected volume (ADR-002); one operator; 3 marketing pages + dashboard + preview/gone pages

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

**I. Spec-Driven Development (NON-NEGOTIABLE)** — PASS. Plan derives from the
clarified spec (5 clarifications encoded); every FR/SC/edge case is mapped in
the Traceability Walk below; two residual gaps are flagged explicitly rather
than silently resolved.

**II. Simplicity First** — PASS. Every dependency is justified against a
concrete requirement (see Dependency Justification). No auth framework: the
OAuth code flow is small enough to own with `x/oauth2`. No message broker:
click events use an in-process buffered worker (ADR-005) because the freshness
budget (60s) and loss tolerance make a broker unjustifiable. No admin UI: the
spec explicitly wants a minimal operator path (opsctl CLI + runbook).
Deliberate complexity (three deployables, Redis, two cache tiers) is justified
in Complexity Tracking.

**III. Test-First Quality (NON-NEGOTIABLE)** — PASS. Test pyramid mapped in
Testing Strategy; behavior-changing tasks will carry tests in the same change;
coverage threshold set at 80% for `internal/` domain packages (the spec is
silent, so the plan fixes the budget — enforced in CI); screening fake
guarantees no live third-party calls; every listed edge case has a named test.

**IV. Clean Architecture, Explicit Boundaries** — PASS. Domain packages
(`internal/links`, `analytics`, `safety`, `identity`) import no web framework,
SQL driver, or third-party client; adapters live in `internal/platform` behind
consumer-owned interfaces with fakes. The redirect path's stricter obligations
isolate it as a separate deployable (ADR-008). Nine ADRs recorded (list below).

**V. Idiomatic, Consistent Code** — PASS. gofmt + golangci-lint and
eslint + prettier are merge-blocking; strict TypeScript, no `any`; the click
worker has an explicit lifecycle with graceful drain; all I/O propagates
`context.Context`.

**VI. Measured Quality Budgets** — PASS. Latency histograms ship with the
first redirectd implementation; Lighthouse budgets, coverage, and vulnerability
scans are merge-blocking; every spec failure mode maps to a structured log or
metric (see Observability).

**Post-Phase-1 re-check** — PASS. The design artifacts introduce no new
dependencies or layers beyond those justified above; the data model has one
table per spec entity plus no speculative structures (single `click_events`
table instead of events + rollups; rollups deferred until measurement demands
them).

### Dependency Justification (Principle II)

| Dependency | Concrete requirement |
|------------|---------------------|
| Gin | HTTP routing/middleware for both services (ADR-007: middleware ecosystem vs. dependency weight) |
| golang.org/x/oauth2 | FR-015 Google/GitHub code flow; a full auth framework has no justifying requirement |
| pgx | PostgreSQL source of truth (FR-007 uniqueness constraint, transactions for tombstoning) |
| go-redis | FR-023 seconds-level invalidation; session revocation (FR-020); rate-limit counters (FR-010) |
| hashicorp/golang-lru/v2 | SC-002 50ms p95 requires an in-process tier; stdlib has no LRU |
| oschwald/geoip2-golang + GeoLite2 | FR-034 country breakdown with FR-035 in-request-only IP use |
| x/net/idna | FR-029 rendering internationalized domains in true form |
| Next.js | SC-005 static, indexable, Lighthouse-95 marketing pages + dashboard from one codebase |
| testcontainers-go / Playwright / k6 / Lighthouse CI / axe | Principle III + SC-002/003/005/007 verification |

## Architecture: Three Deployables

### 1. redirectd (Go, Gin) — the isolated fast path

Owns: redirect resolution, preview pages (`/{slug}+`, IDN rendered in true
form), the distinct gone-link pages (never-existed, deactivated, expired,
deleted, plus the suspended/disabled "unavailable" page), click-event emission.

- **Status codes**: 302/307, never 301 (ADR-004) — browser-cached permanent
  redirects would break click counting and the deactivation kill-switch.
- **Expiry evaluated at redirect time** from the link record itself: cache
  entries (LRU and Redis) carry status and expiry timestamp, so a cached slug
  never needs a database hit and a link that expires while cached resolves
  consistently with no invalidation event (ADR-003; FR-014).
- **Read path**: in-process LRU (short TTL) → Redis → PostgreSQL. Explicit
  Redis + LRU-bypassing invalidation on deactivate/delete/suspend/disable —
  the state changes that are events rather than timestamp comparisons — so
  they propagate within seconds (FR-023, SC-011; LRU TTL is sized inside the
  10s propagation budget).
- **Click pipeline**: buffered in-process async worker batching into
  PostgreSQL; recording never delays the redirect (FR-038); flush interval
  bounded ≤ 10s so freshness stays well inside 60s (FR-037/SC-010); explicit
  lifecycle with graceful drain on shutdown (Principle V); bounded loss
  semantics recorded in ADR-005.
- **Crawler exclusion at emission** via a maintained user-agent/verified-bot
  list behind an internal interface in `internal/analytics` — testable and
  updatable without touching the redirect path (FR-036).
- **No cookies, no script** on any redirectd response (FR-012);
  `X-Robots-Tag: noindex` on short-link, preview, and gone pages (SC-006).
- **Latency histogram instrumentation ships with the first implementation**
  (Principle VI; validates SC-002/SC-003).

### 2. apid (Go, Gin) — write path and query API

Owns: OAuth (Google/GitHub via `x/oauth2`), Redis-backed httpOnly session
cookies with CSRF protection on state-changing routes (ADR-006: server-side
revocation is required by account deletion and abuse enforcement), link
creation/management, safety, reports, analytics queries.

- **Link creation**: generated slugs only, look-alike-free alphabet, reserved-
  path guarantee (ADR-002); optional creator-set expiry stored per link.
- **Expiry semantics defined once** (ADR-001 records it): the stored value is
  an absolute UTC instant derived from the creator's chosen date (end of that
  calendar day UTC, per spec assumption); the same instant governs
  redirect-time evaluation, dashboard display, and the expired page (FR-009,
  FR-014). Editable while the link is active; expired stays expired.
- **Link lifecycle and slug retirement (ADR-001 — the data model's central
  invariant)**: links are never physically deleted. Deletion is a tombstoning
  transition — destination and creator-identifying fields are scrubbed, slug
  and status survive permanently. One mechanism satisfies three requirements:
  the distinct "deleted" page (FR-013), slugs never reissued (FR-007, the
  uniqueness constraint holds against tombstones), and collision-retry
  naturally respecting retired slugs (FR-006). Anonymous links past their
  30-day expiry follow the same rule: slug retired, never reclaimed; the
  namespace is sized for this (ADR-002).
- **Account deletion (identity module)**: confirmed deletion tombstones every
  owned link, revokes all sessions via the Redis session store, and erases the
  account's personal data; scrubbed tombstones survive to preserve slug
  retirement (FR-020). Recorded in ADR-006 as a primary reason for server-side
  sessions.
- **Safety**: Safe Browsing screening behind an internal interface owned by
  `internal/safety` with a test fake (Principle IV); fail-open for signed-in
  creators (marked pending re-check, re-screened when the source recovers),
  fail-closed for anonymous (FR-026–028). Re-check worker lives in apid with
  an explicit lifecycle.
- **Rate limits**: per-IP Redis counters for anonymous creation (5/rolling
  hour, FR-010) and report intake; counters use TTLs sized to the window so
  visitor addresses in this role are transient operational data — and the
  privacy page explicitly discloses them, because the no-per-visitor-identifier
  guarantee applies to click analytics and must not be overclaimed (FR-040).
- **Reports**: accountless intake, rate-limited, queued; 5 reports
  auto-suspend a link pending review (FR-030/031).
- **Analytics queries**: 7/30-day windows, source and country breakdowns
  (FR-033/034).

### 3. web (Next.js, TypeScript, frontend-only)

Statically generated landing/about/privacy pages meeting indexability,
Lighthouse ≥ 95, and LCP < 1.5s (SC-005); client-rendered authenticated
dashboard with expiry display/edit, create-with-expiry flow, and the
account-deletion confirmation naming its consequence (FR-020–022). No business
logic, database access, or secrets; all data via apid. Deployed same-origin
(path-routed) so the session cookie domain is shared. Strict TypeScript.

### Operator path (opsctl)

Authenticated operator-only CLI: lists queued reports, shows a link's status
and report history, permanently disables links and accounts (FR-032).
Documented in `docs/OPERATIONS.md` — deliberately no admin UI. The runbook also
states the 24-hour takedown expectation backing SC-009.

### Routing & edge

One public domain, path-routed at the platform edge: `/`, `/about`,
`/privacy`, `/dashboard/*` → web; `/api/*`, `/auth/*` → apid; `/{slug}` and
`/{slug}+` → redirectd. redirectd never sets cookies; only apid reads the
session cookie. Reserved-path list in ADR-002 guarantees slugs can never
shadow platform pages (FR-005).

## Project Structure

### Documentation (this feature)

```text
specs/001-urlbase-url-shortener/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output
│   ├── redirectd-http.md
│   ├── apid-http.md
│   └── opsctl-cli.md
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created by /speckit-plan)
```

### Source Code (repository root)

```text
go.mod                       # single Go module
cmd/
├── redirectd/               # main + thin Gin handlers: redirect, preview, gone pages
├── apid/                    # main + thin Gin handlers: auth, links, reports, analytics
└── opsctl/                  # operator CLI (reports, disable link/account)
internal/
├── links/                   # domain: lifecycle state machine, slug generation, expiry evaluation
├── analytics/               # domain: click recording, windows/breakdowns, crawler exclusion iface
├── safety/                  # domain: screening iface + fail-open/closed policy, reports, threshold
├── identity/                # domain: accounts, session concepts, account-deletion orchestration
└── platform/                # adapters: postgres, redis, geoip, safebrowsing, config, logging, metrics
web/                          # Next.js app (marketing static + dashboard client-rendered)
├── app/                     # routes: landing, about, privacy, dashboard
└── e2e/                     # Playwright journeys (incl. keyboard-only + axe)
deploy/                       # Dockerfiles, platform config, docker-compose for local dev
docs/
├── adr/                     # ADR-001 … ADR-009
└── OPERATIONS.md            # operator runbook
loadtest/                     # k6 scenario for SC-002/SC-003
```

**Structure Decision**: single Go module with `cmd/redirectd`, `cmd/apid`,
`cmd/opsctl` entry points and the five `internal/` packages named above.
Domain packages import no web framework, SQL driver, or third-party client and
are unit-testable without a running server (Principle IV); Gin handlers stay
thin inside `cmd/`, and all infrastructure adapters live in
`internal/platform` behind interfaces owned by the consuming domain package.

## Architecture Decision Records (to be committed under docs/adr/)

| ADR | Decision | Core rationale |
|-----|----------|----------------|
| ADR-001 | Link lifecycle & slug retirement: tombstoning; status enum + expiry-instant semantics defined once | One mechanism ⇒ deleted page, never-reissued slugs, collision-safe generation (FR-006/007/013); boundary-consistent expiry (FR-009/014) |
| ADR-002 | Slug generation: 31-char look-alike-free alphabet, fixed length 7, crypto-random, constraint-backed retry, reserved-path list; namespace sizing 31⁷ ≈ 27.5B | FR-004/005/006; retirement-compatible namespace headroom |
| ADR-003 | Cache tiering LRU→Redis→PostgreSQL; entries carry status + expiry timestamp; event-based invalidation only for deactivate/delete/suspend/disable | SC-002 without expiry-invalidation events (FR-014); ≤10s propagation (FR-023/SC-011) |
| ADR-004 | 302/307 redirects, never 301 | Browser-cached 301s would break click counting (FR-038 pipeline) and the deactivation kill-switch (FR-023) |
| ADR-005 | Analytics pipeline: buffered in-process async worker, batch inserts, flush ≤ 10s, graceful drain, bounded loss on crash (≤ one buffer) | FR-037/038, SC-010; broker unjustified at 100 rps (Principle II) |
| ADR-006 | Redis sessions over stateless tokens; httpOnly + CSRF | Account deletion and abuse enforcement require server-side revocation (FR-020, FR-032) |
| ADR-007 | Gin over stdlib/chi | Middleware ecosystem vs. dependency weight; one framework across both services |
| ADR-008 | Two Go binaries instead of one | Redirect path is an independent failure domain with stricter budgets (Principle IV; SC-002/004) |
| ADR-009 | Single-region containerized deployment, managed PG/Redis; **risk note**: no headroom for regional incidents against 99.9%; mitigation = provider SLA + health checks + restart policy; multi-region trigger = measured availability breaching budget or sustained traffic growth | SC-004; Principle II (multi-region has no justifying requirement yet) |

## Testing Strategy (Principle III)

- **Unit (table-driven, domain packages)**: lifecycle state machine incl.
  tombstoning; slug generation/retirement/reserved paths; expiry boundary
  evaluation (the at-the-moment click, FR-014); crawler exclusion; fail-open/
  fail-closed screening policy; last-write-wins semantics; source
  classification (unknown → direct).
- **Integration (testcontainers: PostgreSQL, Redis)**: uniqueness-constraint
  collision retry; tombstone scrub; cache invalidation propagation ≤ 10s;
  session revocation on account deletion; rate-limit windows and TTL expiry;
  click batch flush + freshness; report threshold auto-suspension.
- **Screening fake** behind the safety interface — no test calls a live third
  party; outage simulation covers FR-027/028.
- **E2E (Playwright)**: paste→submit→copy ≤ 3 actions; sign-in (both
  providers, incl. failure/cancel path); create-with-expiry; deactivate/
  reactivate/delete; account deletion incl. consequence confirmation; preview
  page (+ IDN case); report flow; keyboard-only runs of every core journey +
  axe checks (SC-007).
- **Load (k6)**: 100 redirects/s sustained; hot set (cache-resident) asserted
  against 50ms p95/120ms p99, cold slugs against 250ms p99 (SC-002/003);
  "frequently used" is operationalized as cache-resident (research.md).
- **Budgets in CI**: Lighthouse ≥ 95 all categories + LCP < 1.5s simulated 4G
  on marketing pages (SC-005).

## CI Quality Gates (merge-blocking)

gofmt + golangci-lint; eslint + prettier; full test suite with 80% coverage on
`internal/` domain packages; `govulncheck` + `npm audit` dependency scanning;
Lighthouse budget checks. Agent/human parity: no exemptions (Constitution,
Quality Gates).

## Observability (Principle VI)

Structured logs + metrics for every spec failure mode: validation rejections
(by reason), rate-limit hits, screening refusals/outages/re-check results,
suspension events, cache tier hit/miss, click-buffer depth/drops, redirect
latency histograms (by hot/cold tier), OAuth failures (by provider). Health
endpoints on both services back the deployment restart policy (ADR-009).

## Complexity Tracking

> Deliberate complexity, each justified against a concrete requirement
> (Principle II). No unjustified violations remain.

| Addition | Why needed | Simpler alternative rejected because |
|----------|------------|--------------------------------------|
| Three deployables instead of one | Redirect path has materially stricter latency/availability budgets (SC-002/004); Principle IV mandates isolation as a failure domain | Single binary couples dashboard/API load and deploys to the 99.9% redirect budget |
| Redis alongside PostgreSQL | ≤10s deactivation propagation (FR-023/SC-011) across instances; revocable sessions (FR-020); rate-limit counters with transient IPs (FR-010, privacy) | PostgreSQL-only polling can't hit seconds-level propagation without hammering the source of truth; in-process-only state breaks on restart/scale-out |
| Two cache tiers (LRU + Redis) | 50ms p95 (SC-002) needs zero-network reads for hot slugs; Redis alone adds a network hop to every redirect | Redis-only measured against the p95 budget leaves no headroom; LRU-only can't invalidate across instances |
| Separate opsctl binary | FR-032 wants a minimal, documented operator path; keeping it out of apid keeps the attack surface and API surface minimal | Admin HTTP endpoints would grow toward the admin UI the spec explicitly rejects |

## Traceability Walk (final check)

Every requirement, edge case, and success criterion maps to a named owner.
Legend: R = redirectd, A = apid, W = web, O = opsctl, P0/P1 = research/design docs.

| Spec item | Owner |
|-----------|-------|
| FR-001/002 (accept/reject input, specific errors) | A links create endpoint + validation unit tests |
| FR-003 (self-referential refusal) | A validation (host = platform domain) + unit test |
| FR-004/005/006/007 (slug alphabet, reserved paths, collision retry, never reissued) | ADR-002, ADR-001; `internal/links` + constraint integration test |
| FR-008 (30-day anonymous expiry, stated at creation) | A creation response + W landing copy; expiry instant per ADR-001 |
| FR-009 (optional expiry, editable while active) | A links module; W dashboard edit; boundary unit test |
| FR-010 (5/hr anonymous limit, retry-after) | A rate limiter (Redis TTL counters); integration test; 429 + Retry-After contract |
| FR-011 (3-action journey) | W landing; Playwright asserts action count + SC-001 timing |
| FR-012 (fast redirect, no cookies/script) | R; contract test asserts no Set-Cookie; k6 for latency |
| FR-013 (distinct gone pages) | R page set (404 never-existed; 410 expired/deleted; 404-variant deactivated; unavailable page for suspended/disabled — research.md) |
| FR-014 (expiry-boundary consistency) | ADR-003 status+expiry-carrying cache entries; boundary unit test |
| FR-015–018 (OAuth only, first sign-in, failure explain, outage alternative) | A identity + `x/oauth2`; W error surfaces; e2e failure-path test |
| FR-019 (one account per verified email) | A identity account matching; integration test |
| FR-020 (account deletion consequences) | A identity orchestration (tombstone links + revoke sessions + erase data); W confirmation naming consequence; e2e test |
| FR-021/022 (dashboard list/actions incl. expiry edit) | A query/mutation endpoints; W dashboard |
| FR-023/SC-011 (deactivation ≤ seconds) | ADR-003 event invalidation; integration test ≤ 10s |
| FR-024 (confirmed permanent delete) | W confirm dialog; A tombstoning (ADR-001) |
| FR-025 (last write wins) | A PATCH semantics (no version preconditions) — documented in apid contract; unit test |
| FR-026/027/028 (screening, fail-open/closed, re-check) | `internal/safety` iface + fake; A re-check worker; outage integration tests |
| FR-029 (+preview, IDN true form) | R preview handler + `x/net/idna`; unit + e2e (IDN case) |
| FR-030/031 (accountless reports, limits, 5-report suspension) | A report intake + threshold; integration test |
| FR-032 (minimal operator path) | O opsctl + docs/OPERATIONS.md |
| FR-033/034 (windows, breakdowns, lifetime total, indefinite retention) | A analytics queries; `click_events` + counter (data-model.md) |
| FR-035 (no identifiers; momentary IP use) | R emission path (GeoLite2 in-request); code-review gate + integration assertion that no IP column exists |
| FR-036 (crawler exclusion) | `internal/analytics` bot-list iface; unit tests |
| FR-037/038/SC-010 (freshness ≤ 60s, never delay redirect) | ADR-005 worker (flush ≤ 10s); integration test |
| FR-039/SC-005/SC-006 (indexable marketing, noindex short links) | W static pages + sitemap; R `X-Robots-Tag`; Lighthouse CI |
| FR-040 (privacy page exactness, incl. rate-limit IP disclosure) | W privacy page content (plan mandates the disclosure) |
| FR-041/SC-007 (WCAG 2.1 AA, keyboard) | W + Playwright keyboard journeys + axe (see Gaps: verification method) |
| FR-042 (sign-out, session expiry/revocation) | A identity + ADR-006 (R13); integration test |
| FR-043 (anonymous links unmanaged) | A authorization rules on link mutation endpoints; unit test |
| SC-001 (≤ 10s first link) | Playwright timed journey |
| SC-002/003 (latency/throughput) | k6 + R latency histograms |
| SC-004 (availability) | ADR-009 posture (see Gaps: external monitoring) |
| SC-008 (privacy page states exactly) | W privacy page + content review checklist |
| SC-009 (≤ 24h malicious takedown) | Suspension (FR-031) + OPERATIONS.md response expectation (see Gaps) |
| SC-012 (80% coverage gate) | CI Quality Gates section (promoted into spec from plan R16) |
| Edge: simultaneous slug collision | Constraint-backed retry (ADR-002); integration test |
| Edge: self-pointing destination | FR-003 owner |
| Edge: oversized/malformed input | FR-002 owner |
| Edge: distinct gone semantics / never reused | FR-013/FR-007 owners |
| Edge: click at expiry moment | FR-014 owner |
| Edge: two-session edit | FR-025 owner |
| Edge: provider outage | FR-018 owner |
| Edge: look-alike destinations visible | FR-029 owner |
| Edge: reputation source recovers / flagged on re-check | FR-027/028 owners |
| Edge: preview of non-resolving link | R preview shows status, hides destination (spec assumption); e2e test |
| Edge: account deletion aftermath | FR-020 owner + tombstone survival test |

### Gaps flagged for review (not silently resolved)

1. **WCAG 2.1 AA verification method**: the input prompt names no accessibility
   tooling. The plan adds axe checks in Playwright plus keyboard-only journey
   tests and relies on the Lighthouse accessibility category — automated checks
   do not prove full AA compliance; a manual audit pass is recommended before
   launch. Decision added by this plan; review it.
2. **External availability monitoring (SC-004)**: 99.9%/99.5% cannot be
   *measured* by the services themselves. The prompt supplies health checks and
   restart policy but names no uptime-measurement mechanism. Flagged: choose an
   external uptime monitor during implementation or accept measurement by
   provider metrics.
3. **SC-009 is partially operational**: code delivers suspension-on-threshold
   and the opsctl path; the 24-hour bound also depends on operator response
   time, which no software can guarantee. OPERATIONS.md documents the
   expectation; flagged as a process commitment.
4. **Traffic-source derivation rule**: the prompt doesn't specify how sources
   are classified. Plan assigns Referer-header registrable-domain
   classification (missing/invalid → "direct") to `internal/analytics` —
   a natural home, but noted here as plan-supplied, not prompt-supplied.
5. **Per-visitor report limit default**: spec leaves it operator-tunable; plan
   sets 5 reports/hour/IP as the shipped default (config-overridable).

## Phase 0 / Phase 1 artifacts

- [research.md](./research.md) — all open decisions resolved (slug alphabet &
  length, gone-page status codes, rate-limit mechanics, screening provider,
  IDN rendering, source classification, hot/cold operationalization, coverage
  threshold, session/CSRF mechanics, OAuth email verification)
- [data-model.md](./data-model.md) — entities, constraints, state machine
- [contracts/](./contracts/) — redirectd HTTP, apid HTTP, opsctl CLI
- [quickstart.md](./quickstart.md) — local dev, test, and load-test workflow
