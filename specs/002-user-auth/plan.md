# Implementation Plan: Email & Password Authentication

**Branch**: `002-user-auth` | **Date**: 2026-07-03 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/002-user-auth/spec.md`

## Summary

Email/password authentication is added as a **second sign-in method alongside the existing Google/GitHub OAuth** (per the maintainer's Q1 decision to amend FR-015). It reuses the existing URLBase stack — Go/Gin apid, PostgreSQL, Redis sessions (ADR-006), Next.js web — and adds three pieces: a `password_hash` column on `accounts`, a `golang.org/x/crypto/bcrypt`-based credential path in `internal/identity`, and register/login endpoints + pages. Passwords are stored only as bcrypt hashes; the existing enumeration-resistant login message and failed-login rate limiting reuse the patterns already in the codebase.

**Blocking prerequisite (Constitution Principle I)**: the amendment to `specs/001-…/spec.md` FR-015 ("no passwords exist anywhere in the product") MUST land before this feature is implemented. The spec is written to the maintainer's "allow passwords" decision; the amendment makes the ratified spec consistent. The privacy page (FR-040) must also be updated to disclose password-credential handling. Planning proceeds; implementation does not, until the amendment lands.

## Technical Context

**Language/Version**: Go 1.25.x (apid); TypeScript 5.x strict (web) — unchanged from the existing stack.

**Primary Dependencies**:
- `golang.org/x/crypto/bcrypt` — password hashing (industry standard, user-requested). The only new dependency.
- Existing, reused: Gin, `pgx`, `go-redis`, `hashicorp/golang-lru/v2`, `x/oauth2` (unchanged), the Redis `SessionStore` (ADR-006).

**Storage**: PostgreSQL — a nullable `password_hash` column on the existing `accounts` table (migration `0002`). Redis — the existing session store, reused unchanged.

**Testing**: table-driven unit tests for the identity package (hash/verify, enumeration-resistant login, account-merge); testcontainers integration tests for the register/login endpoints against PostgreSQL + Redis; Playwright e2e for the register → logout → login journey.

**Target Platform**: unchanged (Linux containers, single-region).

**Project Type**: extension to an existing web-service monorepo.

**Performance Goals**: registration and login each complete in well under 1 second (bcrypt's deliberate cost dominates; the budget is generous). No redirect-path impact — auth is apid-only.

**Constraints**: passwords hashed only (never plain-text persisted/logged/returned); login failures for "unregistered email" and "incorrect password" indistinguishable in wording and timing; failed-login rate limit per email.

**Scale/Scope**: one new column, one new dependency, three new endpoints, two new pages, one new identity function. No new deployable.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

**I. Spec-Driven Development (NON-NEGOTIABLE)** — **CONDITIONAL PASS**. The 002 spec is complete and clarified (3 clarifications encoded). It explicitly flags the conflict with `specs/001-…` FR-015 and records the amendment as a prerequisite. The conflict is not silent (Principle I's actual requirement). **Implementation is blocked until the FR-015 amendment lands**; planning proceeds because the spec is written to a recorded maintainer decision.

**II. Simplicity First** — PASS. One new dependency (`x/crypto/bcrypt`) justified by FR-005. No new deployable, no new storage engine, no auth framework — the existing Redis session store is reused (ADR-006 already justifies sessions over tokens). The email/password path is a thin addition to the existing `internal/identity` package.

**III. Test-First Quality (NON-NEGOTIABLE)** — PASS. Test pyramid mapped in Testing Strategy; behavior tasks carry tests in the same change; the 80% coverage floor (SC-012) applies to the new code in `internal/identity`; the screening-fake pattern is reused (no live third party). Every listed edge case has a named test.

**IV. Clean Architecture, Explicit Boundaries** — PASS. The password-hashing and verification logic lives in `internal/identity` (domain), imports no web framework or SQL driver, and is unit-testable without a running server. The bcrypt adapter is a stdlib `x/crypto` subpackage — no third-party client to wrap. One ADR (ADR-010) records the bcrypt choice and the enumeration-resistant dummy-hash technique.

**V. Idiomatic, Consistent Code** — PASS. gofmt + golangci-lint and eslint + prettier are already merge-blocking; strict TypeScript, no `any`. Errors are values — every auth failure returns a wrapped, coded error (reusing the `links.DomainError` pattern). No panics on the request path. All I/O propagates `context.Context`.

**VI. Measured Quality Budgets** — PASS. Failed-login rate-limit hits, bcrypt verify latency, and auth-failure-by-reason are observable in structured logs/metrics (reusing `internal/platform/obs`). The enumeration-resistance invariant (identical timing for unregistered vs wrong-password) is asserted by a test.

**Post-Phase-1 re-check** — PASS. The design adds one column and one function; no new layers or speculative abstraction.

### Dependency Justification (Principle II)

| Dependency | Concrete requirement |
|------------|---------------------|
| `golang.org/x/crypto/bcrypt` | FR-005 (passwords hashed with a deliberately slow, salted scheme). Bcrypt is the user-requested industry standard; `x/crypto` is the Go ecosystem's canonical home for it. |
| (existing) Redis `SessionStore` | FR-010/011 (logout ends session immediately; ADR-006 already justifies server-side revocation). Reused, not re-added. |

## Architecture: Extension to apid + web

The feature touches two existing deployables and the shared `internal/identity` domain. No new deployable.

### apid (Go, Gin) — new endpoints

- **`POST /auth/register`** — accepts `{email, password}`, validates email format and password strength, hashes the password with bcrypt, and either creates a new account or attaches the password to an existing OAuth account with the same verified email (Q3 decision). Establishes a session and sets the session cookies. Distinct errors for bad email format, weak password, and the rate-limit case.
- **`POST /auth/login`** — accepts `{email, password}`, validates email format, then looks up the account. For a well-formed but unregistered email, runs a **dummy bcrypt compare** (to match the timing of a real wrong-password check) and returns the same generic "that email and password combination didn't match an account" message as a wrong-password failure (Q2 enumeration resistance). On success, establishes a session.
- **`POST /auth/logout`** — already exists from US2; reused unchanged.
- **Failed-login rate limit** — reuses the existing `redisx.SlidingWindow` limiter, keyed by email, with the spec's default threshold (5/hour, config-overridable). Returns 429 + `Retry-After` + the "slow down" message (FR-013).

### internal/identity — new domain logic

- **`PasswordCredential`** — the hashed password and its parameters; stored on the account.
- **`HashPassword(plain) → hash`** and **`VerifyPassword(plain, hash) → bool`** — thin wrappers over `x/crypto/bcrypt` kept behind package-internal functions so the domain stays testable and the bcrypt import is localized.
- **`RegisterOrAttach(ctx, store, email, password)`** — the Q3 account-merge logic: find by email; if found, set the password hash on the existing account; if not, create one. The uniqueness constraint on email is the authority for concurrent-registration ties.
- **`Authenticate(ctx, store, email, password)`** — returns `(account, ok, err)`; the caller renders the generic message on any failure. The unregistered-email path runs a dummy compare so timing matches.

### web (Next.js) — new pages

- **`/register`** — email + password form, specific error rendering per FR-002/003/004.
- **`/login`** — email + password form (alongside the existing `/signin` OAuth page; a link between them). Generic error rendering per FR-012.
- The existing `/signin` page gains a "or register with email" link; the existing `/dashboard` is the post-auth landing (unchanged).

### Data model delta

- **`accounts.password_hash`** — nullable `text` column (migration `0002`). Nullable because OAuth-only accounts have no password; an account may have any combination of OAuth identities and a password (Q3).
- No other schema changes. Sessions, rate-limit counters, and audit trails reuse the existing Redis keyspace and PostgreSQL tables.

## Project Structure

### Documentation (this feature)

```text
specs/002-user-auth/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output (delta over 001)
├── quickstart.md        # Phase 1 output (delta)
├── contracts/
│   └── apid-auth.md     # Phase 1 output (register/login endpoints)
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created here)
```

### Source Code (repository root — existing files extended)

```text
internal/identity/
├── account.go           # extended: PasswordCredential, RegisterOrAttach, Authenticate
├── account_test.go      # extended: hash/verify, merge, enumeration-resistance
├── password.go          # NEW: bcrypt wrappers (HashPassword, VerifyPassword, dummy)
└── password_test.go     # NEW: round-trip, timing, strength-rule unit tests
cmd/apid/
├── auth_handlers.go     # extended: handleRegister, handleLogin (logout exists)
├── auth_test.go         # extended: register/login integration tests
└── router.go            # extended: POST /auth/register, POST /auth/login routes
deploy/migrations/
└── 0002_password_hash.up.sql   # NEW: accounts.password_hash column
web/app/
├── register/page.tsx    # NEW
└── login/page.tsx       # NEW (email/password; /signin stays for OAuth)
docs/adr/
└── 010-password-auth.md # NEW: bcrypt, enumeration-resistant dummy hash, account merge
```

**Structure Decision**: no new packages or deployables. The password path is a natural extension of `internal/identity`; the handlers extend the existing `cmd/apid` auth layer; the pages extend the existing `web/app`. The constitution's "no interface with a single implementation" rule (Principle II) is respected — `password.go`'s wrappers are kept only because they localize the bcrypt import and give the timing tests a seam; if a second scheme never appears, the wrappers collapse to direct calls (an accepted, small simplification).

## Architecture Decision Records

| ADR | Decision | Core rationale |
|-----|----------|----------------|
| ADR-010 | bcrypt for password hashing; enumeration-resistant dummy-hash for unregistered emails; attach-password-to-existing-account on email collision | FR-005 (bcrypt is the user-requested standard); FR-012 (identical timing/wording); Q3 (one account per email, FR-019) |

(ADRs 001–009 from `specs/001-…` remain in force; this feature adds only ADR-010.)

## Testing Strategy (Principle III)

- **Unit (table-driven, `internal/identity`)**: hash/verify round-trip; wrong-password returns false; password-strength rule rejects each failing class; `RegisterOrAttach` creates a new account vs attaches to an existing OAuth account (Q3); `Authenticate` returns the same generic failure for unregistered-email and wrong-password; the dummy-hash path runs in comparable time to a real verify.
- **Integration (testcontainers: PostgreSQL, Redis)**: the register → logout → login journey end to end; duplicate-email registration attaches the password; failed-login rate limit throttles with `Retry-After`; the session is revoked on logout (reuses the existing session-revocation test pattern).
- **E2E (Playwright)**: register on `/register`, land on `/dashboard`, log out, log back in on `/login`; specific error rendering for bad email / weak password; the generic message for wrong password and unregistered email.
- **Security assertion**: no log line or response body contains the submitted plain-text password (a grep-based test over the integration run's output).

## CI Quality Gates (merge-blocking — unchanged from 001)

gofmt + golangci-lint; eslint + prettier; full test suite with 80% coverage floor on `internal/` (SC-012); `govulncheck` + `npm audit`; the new `x/crypto/bcrypt` is covered by the vulnerability scan.

## Observability (Principle VI)

Structured logs + metrics for: registration attempts (by outcome: created / attached-to-existing / rejected-weak / rejected-duplicate / rate-limited), login attempts (by outcome: success / failed-generic / rate-limited), bcrypt verify latency (histogram, to confirm the dummy-compare timing match). **No log line ever contains the plain-text password or the email's plaintext beyond what the request already carries** — the assertion test guards this.

## Complexity Tracking

> No unjustified complexity. The one addition (the `password.go` wrapper) is noted.

| Addition | Why needed | Simpler alternative rejected because |
|----------|------------|--------------------------------------|
| `password.go` bcrypt wrappers | Localizes the `x/crypto/bcrypt` import and gives the enumeration-resistance timing tests a seam | Calling bcrypt inline in `account.go` would couple the domain to the import and make the dummy-compare timing harder to assert |
| `accounts.password_hash` column | FR-005 requires a stored verifier; nullable because OAuth-only accounts exist (Q3) | A separate `credentials` table is a layer with one consumer (Principle II) |

## Traceability Walk

| Spec item | Owner |
|-----------|-------|
| FR-001 (register) | apid `POST /auth/register` + web `/register` |
| FR-002 (email format validation) | `identity.ValidateEmail` + unit tests |
| FR-003 (password strength) | `identity.PasswordStrength` + unit tests |
| FR-004 (duplicate email → attach to existing, Q3) | `identity.RegisterOrAttach` + integration test |
| FR-005 (hashed only) | `identity.HashPassword` (bcrypt) + the no-plain-text security assertion |
| FR-006 (login) | apid `POST /auth/login` + web `/login` |
| FR-007 (email format at login) | `identity.ValidateEmail` |
| FR-008/009 (unregistered email / wrong password — identical message) | `identity.Authenticate` + dummy-hash + integration test |
| FR-010/011 (logout, back-button) | existing `POST /auth/logout` (US2) + session revocation; back-button e2e |
| FR-012 (enumeration-resistant) | `identity.Authenticate` generic message + timing test |
| FR-013 (failed-login rate limit) | `redisx.SlidingWindow` keyed by email + 429 |
| SC-001 (register ≤30s) | Playwright timed journey |
| SC-002 (login ≤15s) | Playwright timed journey |
| SC-003 (distinct specific errors) | unit + e2e assertions per error code |
| SC-004 (no plain-text persisted/logged) | grep-based security assertion |
| SC-005 (brute-force throttle) | integration test of the rate limit |

### Gaps flagged for review

1. **FR-015 amendment**: the prerequisite amendment to `specs/001-…` is the maintainer's to land; this plan cannot make it so. Flagged, not silently assumed.
2. **Password-strength thresholds**: the spec's assumption (≥8 chars, ≥2 character classes) is a reasonable default; the exact thresholds are fixed in `research.md` and enforced by `PasswordStrength`. Review if you want different rules.
3. **Email verification**: explicitly out of scope per the spec. Without it, someone can register with an email they don't control — but Q3's attach-to-existing requires the registration to attach to an existing *verified* OAuth account only when the email matches; a brand-new email/password registration is accepted unverified (the spec's documented trade-off). Flagged for review if this matters for your threat model.

## Phase 0 / Phase 1 artifacts

- [research.md](./research.md) — bcrypt cost, password-strength rules, failed-login rate limit, enumeration-resistant dummy-hash, account-merge semantics
- [data-model.md](./data-model.md) — the `password_hash` delta over the existing schema
- [contracts/apid-auth.md](./contracts/apid-auth.md) — register/login endpoint contracts
- [quickstart.md](./quickstart.md) — how to run the auth flow locally
