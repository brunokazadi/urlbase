---

description: "Task list for URLBase — fast, safe, honest URL shortener"
---

# Tasks: URLBase — Fast, Safe, Honest URL Shortener

**Input**: Design documents from `/specs/001-urlbase-url-shortener/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/

**Tests**: MANDATORY (Constitution Principle III). Every behavior-adding task pairs with tests in the same change; each story phase leads with its test tasks — write them first, watch them fail, then implement.

**Organization**: Tasks are grouped by user story (P1–P4 from spec.md) so each story is independently implementable and testable.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1–US4)
- Include exact file paths in descriptions

## Path Conventions

Monorepo per plan.md: Go module at repo root (`cmd/`, `internal/`), Next.js in
`web/`, migrations in `deploy/migrations/`, ADRs in `docs/adr/`, load tests in
`loadtest/`.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Repo scaffolding, toolchain, and merge-blocking quality gates

- [X] T001 Initialize Go module and directory skeleton: `go.mod`, `cmd/redirectd/`, `cmd/apid/`, `cmd/opsctl/`, `internal/{links,analytics,safety,identity,platform}/` with package doc.go files
- [X] T002 [P] Scaffold Next.js app in `web/` — strict TypeScript config, eslint + prettier, placeholder landing route in `web/app/page.tsx`
- [X] T003 [P] Local dev environment: `deploy/docker-compose.yml` (PostgreSQL + Redis), `deploy/example.env`, `Makefile` with `dev-apid`, `dev-redirectd`, `migrate`, `test-*` targets per quickstart.md
- [X] T004 [P] Go lint/format gates: `.golangci.yml`, gofmt check wired into `Makefile` and CI workflow skeleton in `.github/workflows/ci.yml`
- [X] T005 [P] Migration tooling (golang-migrate) wired to `deploy/migrations/` with `make migrate`
- [X] T006 [P] Author ADR-007 (Gin over stdlib/chi) and ADR-008 (two Go binaries) in `docs/adr/007-gin.md`, `docs/adr/008-two-binaries.md`
- [X] T007 CI quality gates in `.github/workflows/ci.yml`: full test suite, 80% coverage floor on `internal/` (SC-012), govulncheck + npm audit, eslint/prettier — all merge-blocking

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Platform packages and schema every story builds on

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T008 `internal/platform/config`: env-based config loading (DATABASE_URL, REDIS_URL, PUBLIC_BASE_URL, rate-limit overrides, ops token) with validation
- [X] T009 [P] `internal/platform/obs`: structured logging (slog) and Prometheus metrics registry/histogram helpers (Principle VI)
- [X] T010 Initial schema migration in `deploy/migrations/0001_init.up.sql`: `links`, `accounts`, `reports`, `click_events` exactly per data-model.md (UNIQUE slug over all rows, status enums, no identifier columns in click_events)
- [X] T011 `internal/platform/postgres`: pgx pool wiring + transaction helper; repository implementations live here behind consumer-owned interfaces
- [X] T012 [P] `internal/platform/redisx`: go-redis client wiring + health probe
- [X] T013 [P] `internal/links/errors.go`: domain error taxonomy with one code per rejection reason (FR-002: scheme_not_http, url_malformed, url_too_long, self_referential, …)
- [X] T014 Service skeletons: `cmd/redirectd/main.go` and `cmd/apid/main.go` with Gin, graceful shutdown, `/healthz`, `/metrics`, `X-Robots-Tag: noindex` middleware on redirectd

**Checkpoint**: Foundation ready — user story implementation can now begin

---

## Phase 3: User Story 1 - Shorten and Redirect (Priority: P1) 🎯 MVP

**Goal**: Anonymous paste→submit→copy shortening; redirects with no perceptible delay, no cookies, no script; distinct gone pages; rate limiting

**Independent Test**: On a fresh visit with no account, paste a valid URL, copy the short link, open it in a clean browser session, land on the destination — no cookies set, works with scripting disabled

### Tests for User Story 1 (MANDATORY — write first, ensure they FAIL) ⚠️

- [X] T015 [P] [US1] Table-driven unit tests: slug generation — alphabet (no 0/o/1/l/i), length 7, reserved-path refusal (R1/R2) in `internal/links/slug_test.go`
- [X] T016 [P] [US1] Table-driven unit tests: destination validation — scheme, length, malformed, IDN normalization, self-referential (FR-001–003) in `internal/links/validate_test.go`
- [X] T017 [P] [US1] Table-driven unit tests: effective-state evaluation incl. expiry-boundary click (FR-014) and anonymous 30-day instant in `internal/links/lifecycle_test.go`
- [X] T018 [P] [US1] Integration test (testcontainers): create with UNIQUE-constraint collision → invisible retry, exactly one kept (FR-006) in `internal/platform/postgres/links_repo_test.go`
- [X] T019 [P] [US1] Integration test (testcontainers): sliding-window rate limit — 6th create in an hour → 429 semantics with exact retry-after (FR-010, R5) in `internal/platform/redisx/ratelimit_test.go`
- [X] T020 [P] [US1] Contract test: `GET /{slug}` — 302 + Location + Cache-Control, never Set-Cookie, all five gone pages with 404/410 mapping, noindex header (redirectd contract) in `cmd/redirectd/redirect_test.go`
- [X] T021 [P] [US1] Playwright e2e: paste→submit→copy in ≤3 actions with SC-001 timing assert; redirect lands on destination in `web/e2e/shorten.spec.ts`

### Implementation for User Story 1

- [X] T022 [P] [US1] Slug generator: crypto-random over R1 alphabet, reserved-path list, bounded retry hook (ADR-002) in `internal/links/slug.go`
- [X] T023 [P] [US1] Destination validation with per-reason errors, IDN normalization (FR-001–003) in `internal/links/validate.go`
- [X] T024 [US1] Link lifecycle: status model, effective-state evaluation from `{status, expires_at}`, anonymous expiry instant (ADR-001, R15) in `internal/links/lifecycle.go`
- [X] T025 [US1] PostgreSQL links repository: insert-with-retry on slug conflict, get-by-slug, owner scoping in `internal/platform/postgres/links_repo.go`
- [X] T026 [US1] Cache tiers: in-process LRU (10k/5s TTL) + Redis (24h) entries carrying `{destination, status, expires_at}`, read-through chain LRU→Redis→PG (ADR-003, R12) in `internal/platform/cache/cache.go`
- [X] T027 [US1] Redis sliding-window rate limiter with retry-after computation (R5) in `internal/platform/redisx/ratelimit.go`
- [X] T028 [US1] apid `POST /api/links` (anonymous path): validation errors per contract, 429 + Retry-After, anonymous-expiry notice naming the date (FR-008) in `cmd/apid/links_handlers.go`
- [X] T029 [US1] redirectd `GET /{slug}`: cache-chain resolve, 302 (ADR-004), five distinct gone pages (FR-013, R3), latency histograms by tier shipping now (Principle VI) in `cmd/redirectd/redirect.go` + `cmd/redirectd/pages/`
- [X] T030 [US1] web landing page: create form (paste/submit/copy), specific error rendering, retry-after message, expiry notice + sign-in invitation (FR-008/010/011) in `web/app/page.tsx`
- [X] T031 [US1] Author ADR-001 (lifecycle/tombstoning), ADR-002 (slug strategy), ADR-003 (cache tiering), ADR-004 (302 not 301) in `docs/adr/001-…004-*.md`

**Checkpoint**: US1 fully functional — anonymous shortening + honest redirects work end to end

---

## Phase 4: User Story 2 - Accounts and Link Management (Priority: P2)

**Goal**: Google/GitHub sign-in (no passwords), permanent links with optional editable expiry, dashboard management, account deletion

**Independent Test**: First sign-in lands on empty dashboard; create link with expiry; see it listed with all attributes; deactivate (stops resolving ≤10s), reactivate, delete (shows deleted page); delete account after consequence-naming confirmation

### Tests for User Story 2 (MANDATORY — write first, ensure they FAIL) ⚠️

- [X] T032 [P] [US2] Unit tests: account matching by verified email across providers, unverified refusal (FR-019, R14) in `internal/identity/account_test.go`
- [X] T033 [P] [US2] Integration test: Redis sessions — create, rolling TTL, revoke-one, revoke-all via account index (FR-042, ADR-006) in `internal/platform/redisx/sessions_test.go`
- [X] T034 [P] [US2] Integration test: OAuth code flow against httptest fake providers — success, cancel, error, unverified email, single + both providers down messaging (FR-015–018) in `cmd/apid/auth_test.go`
- [X] T035 [P] [US2] Integration test: deactivate/delete → Redis invalidation, stale ≤10s incl. LRU TTL (FR-023, SC-011) in `internal/platform/cache/invalidation_test.go`
- [X] T036 [P] [US2] Integration test: account deletion — owned links tombstoned + scrubbed, sessions revoked, account row gone, slugs still refuse reissue (FR-020, ADR-001) in `internal/identity/deletion_test.go`
- [X] T037 [P] [US2] Integration test: concurrency + authorization rules — last-write-wins on concurrent PATCHes, DELETE prevails over a racing edit, owner reactivation vs. suspension override, mutation of an expired link refused (409), PATCH/DELETE against anonymous links refused for all callers (FR-025, FR-009, FR-043) in `internal/links/mutate_test.go`
- [X] T038 [P] [US2] Playwright e2e: sign-in (fake provider), empty-dashboard next step, create-with-expiry, search, deactivate/reactivate/delete, expiry edit, account deletion with consequence confirmation in `web/e2e/dashboard.spec.ts`

### Implementation for User Story 2

- [X] T039 [US2] `internal/identity`: account model, verified-email matching, creation-on-first-sign-in in `internal/identity/account.go`
- [X] T040 [US2] Session store (Redis, per-account index, 30d rolling) + CSRF double-submit middleware (R13) in `internal/platform/redisx/sessions.go`, `cmd/apid/middleware.go`
- [X] T041 [US2] apid auth endpoints via x/oauth2: `/auth/{provider}/start|callback`, `/auth/logout`, plain-language failure reasons + alternative-provider suggestion (FR-017/018) in `cmd/apid/auth_handlers.go`
- [X] T042 [US2] apid `GET /api/me` + `DELETE /api/me` deletion orchestration — tombstone all, revoke all, erase account (FR-020) in `internal/identity/deletion.go`, `cmd/apid/account_handlers.go`
- [X] T043 [US2] Link mutations: `PATCH /api/links/{slug}` (deactivate/reactivate, expiry set/change/remove while active; last-write-wins; expired refuses changes) + `DELETE` tombstone; owner-only authz enforcing FR-043 in `cmd/apid/links_handlers.go`, `internal/links/mutate.go`
- [X] T044 [US2] `GET /api/links` list newest-first + search over destination/slug + cursor pagination (FR-021/022) in `cmd/apid/links_handlers.go`, `internal/platform/postgres/links_repo.go`
- [X] T045 [US2] Cache invalidation hooks on every event-transition (deactivate/reactivate/delete/suspend/disable) (ADR-003) in `internal/platform/cache/invalidate.go`
- [X] T046 [US2] web dashboard: list with all columns incl. suspended status + contact path, search, one-click copy, action buttons, expiry edit, empty state with create action (FR-016/021/022) in `web/app/dashboard/`
- [X] T047 [US2] web auth surfaces: sign-in page (both providers), failure/cancel explanations with retry, account settings with deletion confirmation naming consequences in `web/app/(auth)/`
- [X] T048 [US2] Author ADR-006 (sessions over stateless tokens; deletion revocation) in `docs/adr/006-sessions.md`

**Checkpoint**: US1 + US2 work independently — signed-in lifecycle complete

---

## Phase 5: User Story 3 - Trust and Safety (Priority: P3)

**Goal**: Screening at creation (fail-open signed-in / fail-closed anonymous), "+" preview with IDN true-form, accountless reports, auto-suspension, minimal operator path

**Independent Test**: Flagged destination refused with explanation + contact path; `/{slug}+` shows destination (IDN dual-form), creation date, continue, report; 5 reports suspend a link; opsctl reviews and disables per OPERATIONS.md

### Tests for User Story 3 (MANDATORY — write first, ensure they FAIL) ⚠️

- [X] T049 [P] [US3] Unit tests: screening policy — flagged refusal, outage fail-open (pending_recheck) vs fail-closed, "unavailable" taxonomy (FR-026/027) against the fake in `internal/safety/policy_test.go`
- [X] T050 [P] [US3] Unit tests: IDN dual rendering — unicode + punycode shown when differing, look-alike case (R8) in `internal/links/idn_test.go`
- [X] T051 [P] [US3] Integration test: recovery re-check worker suspends flagged pending links + cache invalidated (FR-028) in `internal/safety/recheck_test.go`
- [X] T052 [P] [US3] Integration test: report intake — accountless accept incl. gone links, per-IP limit, 5th report suspends transactionally (FR-030/031) in `internal/safety/reports_test.go`
- [X] T053 [P] [US3] Integration test: opsctl commands against operator routes — list/show/disable/clear/dismiss, permanence, session revocation on account disable, and post-`clear` resolution restored within the SC-011 bound (FR-032) in `cmd/opsctl/opsctl_test.go`
- [X] T054 [P] [US3] Playwright e2e: preview page incl. IDN look-alike visibility, continue + report flow without account, and preview of a suspended/deleted link showing status while hiding the destination in `web/e2e/preview-report.spec.ts`

### Implementation for User Story 3

- [X] T055 [US3] `internal/safety`: Screener interface + in-repo fake + fail-open/closed policy + screening_status transitions in `internal/safety/{screener.go,fake.go,policy.go}`
- [X] T056 [US3] Safe Browsing Lookup v4 client adapter (R7) in `internal/platform/safebrowsing/client.go`
- [X] T057 [US3] Wire screening into apid creation path + pending-recheck background worker with explicit lifecycle/drain in `cmd/apid/links_handlers.go`, `internal/safety/recheck.go`
- [X] T058 [US3] `POST /api/reports` (rate-limited, queued) + transactional 5-report suspension + private operator routes in `cmd/apid/{reports_handlers.go,ops_handlers.go}`, `internal/safety/reports.go`
- [X] T059 [US3] redirectd `GET /{slug}+` preview: destination with IDN dual-form, created date, continue link, script-free report form; status pages for non-resolving links hiding destination (FR-029) in `cmd/redirectd/preview.go`
- [X] T060 [US3] `cmd/opsctl`: reports list, link show/disable/clear, account disable, report dismiss — specific failure messages, non-zero exits in `cmd/opsctl/main.go`
- [X] T061 [US3] `docs/OPERATIONS.md` runbook: review workflow, ≤24h takedown expectation (SC-009), disable reversal policy

**Checkpoint**: Safety promise delivered — screened creation, inspectable links, working report → review pipeline

---

## Phase 6: User Story 4 - Private Analytics (Priority: P4)

**Goal**: Owner-visible 7/30-day clicks with source/country breakdowns — no cookies, no identifiers, crawlers excluded, ≤60s freshness, zero redirect delay

**Independent Test**: Click an owned link from distinct referrers; within a minute the owner sees counts + breakdowns; clicking browser retains no cookie/identifier; crawler UA click not counted

### Tests for User Story 4 (MANDATORY — write first, ensure they FAIL) ⚠️

- [X] T062 [P] [US4] Table-driven unit tests: crawler exclusion list + interface (FR-036) in `internal/analytics/bots_test.go`
- [X] T063 [P] [US4] Table-driven unit tests: source classification — Referer → registrable domain, absent/garbage → direct (FR-034, R9) in `internal/analytics/source_test.go`
- [X] T064 [P] [US4] Integration test: click worker — batch insert, flush ≤10s, graceful drain on shutdown, bounded buffer drop metric (ADR-005; FR-037/038; k6 in T076 corroborates the never-delays-redirect property) in `internal/analytics/worker_test.go`
- [X] T065 [P] [US4] Integration test: schema + rows contain no IP/UA/identifier columns; country "unknown" fallback (FR-035, FR-034) in `internal/platform/postgres/clicks_repo_test.go`
- [X] T066 [P] [US4] Playwright e2e: click → analytics visible within a minute; zero-state shows zeroed windows (FR-033) in `web/e2e/analytics.spec.ts`

### Implementation for User Story 4

- [X] T067 [US4] `internal/analytics`: click event model, window/breakdown queries, BotDetector interface + embedded list, source classifier in `internal/analytics/{analytics.go,bots.go,source.go}`
- [X] T068 [P] [US4] GeoLite2 adapter — in-request country lookup, IP never persisted (R17) in `internal/platform/geoip/geoip.go`
- [X] T069 [US4] redirectd click emission + buffered async worker (bounded buffer, ≤10s flush, lifecycle drain, depth/drop metrics) batching into PostgreSQL + total_clicks counter (ADR-005) in `cmd/redirectd/clicks.go`, `internal/analytics/worker.go`
- [X] T070 [US4] apid `GET /api/links/{slug}/analytics` (7d/30d, sources, countries, lifetime total) + web dashboard analytics view with zero state in `cmd/apid/analytics_handlers.go`, `web/app/dashboard/analytics/`
- [X] T071 [US4] Author ADR-005 (pipeline shape, flush bound, loss semantics) in `docs/adr/005-click-pipeline.md`

**Checkpoint**: All four stories independently functional

---

## Phase 7: Polish & Cross-Cutting Concerns

- [ ] T072 [P] web about + privacy pages — privacy enumerates FR-040's required disclosures; sitemap + robots: marketing indexable, dashboard noindex (FR-039/040, SC-006) in `web/app/{about,privacy}/page.tsx`, `web/app/{sitemap.ts,robots.ts}`
- [ ] T073 [P] Playwright content test: `/privacy` asserts the three mandated disclosures — transient rate-limit network addresses, indefinite non-personal click aggregates, ban-enforcement account records (FR-040, SC-008) in `web/e2e/privacy.spec.ts`
- [ ] T074 [P] Lighthouse CI budgets: ≥95 all categories, LCP <1.5s default mobile/4G profile, merge-blocking (SC-005) in `web/lighthouserc.json`, `.github/workflows/ci.yml`
- [ ] T075 [P] Playwright keyboard-only runs of every core journey + axe checks on all surfaces (FR-041, SC-007) in `web/e2e/a11y.spec.ts`
- [ ] T076 [P] k6 load test: concurrent hot set (50ms p95 / 120ms p99) + cold stream (250ms p99) at ≥100 rps (SC-002/003, R11) in `loadtest/redirects.js`
- [ ] T077 Deployment: Dockerfiles for redirectd/apid/web, single-region platform config with edge path-routing, managed PG/Redis, health-check restart policy (R18) in `deploy/`
- [ ] T078 [P] Author ADR-009 (single-region risk posture, multi-region trigger) + choose external uptime monitor for SC-004 (plan Gap #2) in `docs/adr/009-deployment.md`
- [ ] T079 Observability audit: verify every spec failure mode has a structured log/metric per plan §Observability; fill gaps in `internal/platform/obs/`
- [ ] T080 [P] Root `README.md`: project overview + quickstart pointer
- [ ] T081 Full-suite verification: `make test` green with 80% coverage floor (SC-012), lint clean, vulnerability scans clean
- [ ] T082 Manual WCAG 2.1 AA audit pass over all surfaces; record findings + fixes (plan Gap #1)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies
- **Foundational (Phase 2)**: depends on Setup — BLOCKS all user stories
- **US1 (Phase 3)**: after Foundational; no other story dependencies
- **US2 (Phase 4)**: after Foundational; builds on US1's links domain (T022–T026)
- **US3 (Phase 5)**: after Foundational; hooks into US1's creation path (T028) and US2's operator/session pieces (T040) for account disabling
- **US4 (Phase 6)**: after Foundational; hooks into US1's redirect path (T029) and US2's dashboard (T046) for the analytics view
- **Polish (Phase 7)**: after all desired stories

### Within Each User Story

- Tests MUST be written and FAIL before implementation
- Domain packages before adapters; adapters before handlers; handlers before web UI
- Story complete (tests green, checkpoint verified) before moving to the next priority

### Parallel Opportunities

- All test tasks within a story phase are [P] — different files, no interdependencies
- T022/T023 (slug + validation), T032–T038 (all US2 tests), T049–T054 (all US3 tests), T062–T066 (all US4 tests) each launch together
- After Foundational, US1 and the test-writing halves of US2–US4 can proceed in parallel if capacity allows; implementation halves respect the cross-story hooks above

## Parallel Example: User Story 1

```bash
# Launch all US1 tests together (write first, watch them fail):
Task: "Unit tests slug generation in internal/links/slug_test.go"
Task: "Unit tests validation in internal/links/validate_test.go"
Task: "Unit tests lifecycle/expiry boundary in internal/links/lifecycle_test.go"
Task: "Integration collision retry in internal/platform/postgres/links_repo_test.go"
Task: "Integration rate limit in internal/platform/redisx/ratelimit_test.go"
Task: "Contract test redirect in cmd/redirectd/redirect_test.go"

# Then implement in dependency order: T022+T023 in parallel → T024 → T025–T027 → T028–T030
```

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Phase 1 → Phase 2 → Phase 3 (US1)
2. **STOP and VALIDATE**: anonymous shortening + redirect e2e green, k6 smoke against local stack
3. Deployable as an honest anonymous shortener

### Incremental Delivery

1. US1 → validate → MVP
2. US2 → validate → accounts + management
3. US3 → validate → safety promise complete
4. US4 → validate → analytics promise complete
5. Polish → budgets, deployment, audits → launch gate

---

## Notes

- Verify each story's tests fail before implementing; no task is complete until its tests pass (Constitution III)
- Commit after each task or logical group; agents work in small reviewable increments (Constitution Quality Gates)
- ADR tasks are deliberately colocated with the phase that implements the decision
- Plan gaps #1 (manual WCAG audit) and #2 (uptime monitor) surface as T082 and T078 — they need maintainer sign-off, not silent completion
- 2026-07-03 analyze remediation: added T037 (FR-025/FR-009/FR-043 concurrency + authz tests) and T073 (FR-040 disclosure content test); extended T053 (dismissal propagation ≤ SC-011) and T054 (non-resolving preview case)
- 2026-07-03 verification ledger: unit + contract suites run green locally; the testcontainers integration suites and Playwright e2e are authored and compile but their EXECUTION IS DEFERRED until a Docker daemon is available (local daemon needs sudo; CI runs them as merge gates). Affected verifications: T018, T019, T021 and the integration/e2e tasks of later phases.
