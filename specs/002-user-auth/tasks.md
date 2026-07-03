---

description: "Task list for Email & Password Authentication"
---

# Tasks: Email & Password Authentication

**Input**: Design documents from `/specs/002-user-auth/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/apid-auth.md, quickstart.md

**Tests**: MANDATORY (Constitution Principle III). Every behavior-adding task pairs with tests in the same change; each story phase leads with its test tasks — write them first, watch them fail, then implement.

**Organization**: Tasks are grouped by user story (P1–P3 from spec.md).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1–US3)
- Include exact file paths in descriptions

## Path Conventions

Extension to the existing monorepo: Go module at repo root (`cmd/`, `internal/`), Next.js in `web/`, migrations in `deploy/migrations/`, ADRs in `docs/adr/`. No new deployable.

---

## Phase 1: Setup

**Purpose**: The one new dependency and the schema delta

- [X] T001 Add `golang.org/x/crypto/bcrypt` dependency: `go get golang.org/x/crypto/bcrypt` and run `go mod tidy`
- [X] T002 [P] Write migration `deploy/migrations/0002_password_hash.up.sql` adding nullable `accounts.password_hash text` (and `0002_password_hash.down.sql` dropping it)
- [X] T003 [P] Author ADR-010 (`docs/adr/010-password-auth.md`): bcrypt cost 12, enumeration-resistant dummy hash, attach-password-to-existing-account on email collision

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The domain layer every story builds on

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T004 `internal/identity/password.go`: `HashPassword(plain) → string` (bcrypt cost 12), `VerifyPassword(plain, hash) → bool`, and `DummyCompare()` for the enumeration-resistant unregistered-email path; localize the `x/crypto/bcrypt` import here
- [X] T005 `internal/identity/email.go`: `ValidateEmail(string) → (normalized string, error)` — exactly one `@`, non-empty local part, host with a dot (or a dev override), no whitespace; lowercase-normalize
- [X] T006 `internal/identity/password.go` (extend): `PasswordStrength(plain) → error` — 8–1024 chars, ≥2 of {lowercase, uppercase, digits, symbols}, with a distinct coded error per failing rule
- [X] T007 Extend `internal/platform/postgres/accounts_repo.go`: `SetPasswordHash(ctx, accountID, hash)`, `GetPasswordHash(ctx, accountID) → (hash string, hasPassword bool, err)`, and extend `scanAccount` to read `password_hash`

**Checkpoint**: Foundation ready — user story implementation can now begin

---

## Phase 3: User Story 1 - Register (Priority: P1) 🎯 MVP

**Goal**: A visitor submits a valid, not-yet-registered email + a strong password and becomes a signed-in user; the password is stored only as a bcrypt hash; a duplicate email attaches the password to the existing OAuth account (Q3)

**Independent Test**: On a fresh visit, register with a valid email and a strong password, and land on `/dashboard` as a signed-in user; confirm the stored row holds a bcrypt hash, not the plain-text password

### Tests for User Story 1 (MANDATORY — write first, ensure they FAIL) ⚠️

- [X] T008 [P] [US1] Table-driven unit tests: `HashPassword`/`VerifyPassword` round-trip, wrong-password returns false, cost-12 hash shape in `internal/identity/password_test.go`
- [X] T009 [P] [US1] Table-driven unit tests: `PasswordStrength` rejects too-short, too-long, and single-class passwords with distinct codes; accepts valid ones in `internal/identity/password_test.go`
- [X] T010 [P] [US1] Table-driven unit tests: `ValidateEmail` rejects missing-`@`, no-dot domain, whitespace, empty; accepts valid and lowercases in `internal/identity/email_test.go`
- [X] T011 [P] [US1] Integration test (testcontainers): `RegisterOrAttach` creates a new account when the email is free; attaches the password to an existing OAuth account when the email matches (Q3), preserving `google_sub`/`github_id`; a uniqueness-constraint race resolves to exactly one account in `internal/identity/account_test.go`
- [X] T012 [P] [US1] Security assertion test: after a successful registration, no log line or response body in the captured run contains the submitted plain-text password (grep-based) in `internal/identity/account_test.go`

### Implementation for User Story 1

- [X] T013 [US1] `internal/identity/account.go` (extend): `RegisterOrAttach(ctx, store, email, plainPassword) → (Account, created, error)` — validate email + password, hash, find-by-email, attach-or-create per Q3
- [X] T014 [US1] apid `POST /auth/register` handler in `cmd/apid/auth_handlers.go`: validate, call `RegisterOrAttach`, establish session via the existing `SessionStore`, set session+CSRF cookies, redirect to `/dashboard`; distinct errors per `contracts/apid-auth.md` (bad_email_format, weak_password_*, email_taken when an existing password is already set)
- [X] T015 [US1] Register the route `POST /auth/register` in `cmd/apid/router.go`
- [X] T016 [US1] web `/register` page in `web/app/register/page.tsx`: email + password form, per-error rendering, link to `/signin` and `/login`; success lands on `/dashboard`
- [X] T017 [US1] Add a "register with email" link to the existing `web/app/signin/page.tsx` pointing at `/register`

**Checkpoint**: US1 functional — a visitor can register and land signed-in; the password is hashed

---

## Phase 4: User Story 2 - Log in (Priority: P2)

**Goal**: A returning user logs in with email + password; unregistered-email and wrong-password failures are indistinguishable (Q2 enumeration resistance); failed logins are rate-limited per email

**Independent Test**: Register, log out, log back in with the correct credentials and land on `/dashboard`; then attempt login with a wrong password and an unregistered email and confirm both yield the identical generic message with indistinguishable timing

### Tests for User Story 2 (MANDATORY — write first, ensure they FAIL) ⚠️

- [X] T018 [P] [US2] Unit test: `Authenticate` returns the same generic failure for an unregistered email and a wrong password, and the dummy-compare path runs in time comparable to a real verify in `internal/identity/account_test.go`
- [X] T019 [P] [US2] Integration test (testcontainers): `POST /auth/login` succeeds and sets the session cookie; wrong password and unregistered email both return `401 invalid_credentials` with identical wording; bad email format returns `400 bad_email_format` in `cmd/apid/auth_test.go`
- [X] T020 [P] [US2] Integration test (testcontainers): 6th failed login against one email in an hour returns `429 rate_limited` with a concrete `Retry-After` (reuses the `SlidingWindow` pattern) in `cmd/apid/auth_test.go`

### Implementation for User Story 2

- [X] T021 [US2] `internal/identity/account.go` (extend): `Authenticate(ctx, store, email, plainPassword) → (Account, ok, error)` — validate email, find-by-email; if not found, run `DummyCompare()` then return `ok=false`; if found, `VerifyPassword` and return `ok` accordingly
- [X] T022 [US2] apid `POST /auth/login` handler in `cmd/apid/auth_handlers.go`: validate email, apply the failed-login rate limit (reuse `redisx.NewSlidingWindow`, keyed by normalized email, prefix `rl:login`), call `Authenticate`; on success establish session + cookies; on failure return the generic `401 invalid_credentials` message; on rate-limit return `429` + `Retry-After`
- [X] T023 [US2] Register the route `POST /auth/login` in `cmd/apid/router.go`; wire the login rate limiter into `buildApp` (new `SlidingWindow` keyed by email, config-overridable threshold)
- [X] T024 [US2] web `/login` page in `web/app/login/page.tsx`: email + password form, generic error rendering for `invalid_credentials`, specific rendering for `bad_email_format` and `rate_limited`; link to `/register` and `/signin`

**Checkpoint**: US2 functional — returning users can log in; enumeration is resisted; brute force is throttled

---

## Phase 5: User Story 3 - Log out (Priority: P3)

**Goal**: A signed-in user logs out and the session ends immediately; the back button cannot reach protected pages

**Independent Test**: Log in, log out, then use the back button and confirm a protected page redirects to login

### Tests for User Story 3 (MANDATORY — write first, ensure they FAIL) ⚠️

- [X] T025 [P] [US3] Integration test (testcontainers): `POST /auth/logout` revokes the session (reuses the existing `SessionStore.Revoke`); a subsequent request to a protected endpoint returns `401` in `cmd/apid/auth_test.go`
- [X] T026 [P] [US3] Playwright e2e: register → `/dashboard` → log out → back button → protected page redirects to login in `web/e2e/auth.spec.ts`

### Implementation for User Story 3

- [X] T027 [US3] Confirm the existing `POST /auth/logout` handler (from `specs/001-…` US2) serves the password-auth session unchanged — no new code unless the e2e exposes a gap; if a gap is found, fix it in `cmd/apid/auth_handlers.go`
- [X] T028 [US3] Add a visible "Sign out" control to the password-authenticated dashboard state in `web/app/dashboard/page.tsx` (the existing one is reused; verify it works for password-auth sessions, not just OAuth)

**Checkpoint**: US3 functional — logout ends the session and the back button can't bypass it

---

## Phase 6: Polish & Cross-Cutting Concerns

- [X] T029 [P] Observability: structured logs + metrics for register (by outcome: created / attached-to-existing / rejected-weak / rejected-duplicate / rate-limited) and login (by outcome: success / failed-generic / rate-limited) in `cmd/apid/auth_handlers.go` + `internal/platform/obs`; verify no log line contains the plain-text password
- [X] T030 [P] Playwright e2e: the full register → logout → login journey with SC-001/SC-002 timing asserts and specific-error rendering in `web/e2e/auth.spec.ts`
- [X] T031 [P] Lint/format/typecheck: `gofmt`, `golangci-lint`, `eslint`, `prettier`, `tsc --noEmit` clean for the new files
- [X] T032 Full-suite verification: `make test` green with 80% coverage floor on `internal/` (SC-012); `govulncheck` clean (covers the new `x/crypto/bcrypt`)
- [X] T033 [P] Privacy-page update: extend `web/app/privacy/page.tsx` (from `specs/001-…`) to disclose password-credential handling — what's hashed (bcrypt), that the plain-text is never stored/logged, and that an account may have a password alongside OAuth — and update the privacy content test in `web/e2e/privacy.spec.ts` to assert the new disclosure
- [X] T034 Land the FR-015 amendment PR to `specs/001-urlbase-url-shortener/spec.md` (rationale + impact assessment, per the constitution's Governance section) — **blocking prerequisite before this feature can merge** (Constitution Principle I)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies
- **Foundational (Phase 2)**: depends on Setup (T001 for bcrypt, T002 for the column)
- **US1 Register (Phase 3)**: after Foundational
- **US2 Login (Phase 4)**: after Foundational; reuses US1's `RegisterOrAttach` in its own test setup
- **US3 Logout (Phase 5)**: after US1 or US2 (needs a session to end)
- **Polish (Phase 6)**: after the desired stories

### Within Each User Story

- Tests MUST be written and FAIL before implementation
- Domain packages (`internal/identity`) before handlers (`cmd/apid`) before web UI (`web/app`)
- Story complete (tests green, checkpoint verified) before moving to the next priority

### Parallel Opportunities

- All test tasks within a story phase are [P] — different files
- T002/T003 (migration + ADR) in Phase 1
- T004/T005 (password + email validation) in Phase 2 after T001
- T008/T009/T010 (password/email unit tests) in Phase 3

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Phase 1 → Phase 2 → Phase 3 (US1)
2. **STOP and VALIDATE**: a visitor can register and land signed-in; the stored row holds a bcrypt hash
3. Deployable as a second sign-in method (once the FR-015 amendment lands)

### Incremental Delivery

1. US1 → validate → registration works
2. US2 → validate → returning users can log in; enumeration resisted; brute force throttled
3. US3 → validate → logout ends the session
4. Polish → observability, e2e, privacy-page update, amendment

---

## Notes

- Verify each story's tests fail before implementing; no task is complete until its tests pass (Constitution III)
- Commit after each task or logical group; agents work in small reviewable increments (Constitution Quality Gates)
- The FR-015 amendment (T034) is a blocking prerequisite for merge — the feature can be built on the branch but cannot merge until `specs/001-…` FR-015 is amended and the privacy page is updated (T033)
- The `x/crypto/bcrypt` dependency is the only new external import; `govulncheck` (T032) covers it
