# ADR-010: Password authentication (bcrypt, enumeration resistance, account merge)

**Date**: 2026-07-03 | **Status**: Accepted | **Supersedes**: none

## Context

Feature `002-user-auth` adds email/password authentication as a **second
sign-in method** alongside the existing Google/GitHub OAuth (per the
maintainer's decision to amend `specs/001-…` FR-015, recorded as a blocking
prerequisite in the spec). Three decisions need a record:

1. **Hashing scheme** (FR-005): passwords must be stored only as a
   deliberately slow, salted hash; the plain-text password is never
   persisted, logged, or returned.
2. **Enumeration resistance** (FR-012): login failures for "unregistered
   email" and "incorrect password" must use identical wording and
   indistinguishable timing, so an attacker cannot confirm whether an email
   is registered.
3. **Account merge on email collision** (Q3 / FR-004): a password
   registration using an email that already has an OAuth account attaches the
   password to that existing account — one account per email (FR-019).

## Options considered

### Hashing scheme

- **bcrypt via `golang.org/x/crypto/bcrypt`, cost 12** — the user-requested
  industry standard; `x/crypto` is the Go ecosystem's canonical, audited
  home. Cost 12 (~250 ms verify on 2026 hardware) is the current sweet spot:
  slow enough to blunt offline attacks on a stolen hash, fast enough that
  login stays well under the 1 s budget. bcrypt salts internally, so no
  separate salt column is needed.
- Argon2id — stronger against GPU/ASIC attacks, but `x/crypto` does not ship
  it; would need a third-party module (rejected per Constitution Principle
  II unless justified).
- scrypt — fine, less ubiquitous.
- SHA-256/SHA-3 — rejected: too fast, no memory hardness.

### Enumeration resistance

- **Dummy bcrypt compare on the unregistered-email path** — run a real
  `bcrypt.CompareHashAndPassword` against a fixed throwaway hash before
  returning the generic failure, so the unregistered-email timing matches a
  real wrong-password verify. The response wording is identical for both
  cases ("that email and password combination didn't match an account").
- Distinct messages — rejected (Q2 chose generic).
- Constant-time everything including the DB lookup — over-engineering; the
  bcrypt cost dominates and the dummy compare is sufficient.

### Account merge

- **Find by email, then set `password_hash` on the existing account
  (preserving OAuth identities) or create a new one** — keeps the
  one-account-per-email invariant (FR-019). The UNIQUE constraint on
  `accounts.email` is the authority for concurrent-registration ties.
- Refuse and invite an OAuth-then-settings flow — rejected (Q3 chose attach).
- Create a separate password-only account — rejected (breaks FR-019).

## Decision

1. **bcrypt, cost 12**, via `golang.org/x/crypto/bcrypt`. The import is
   localized to `internal/identity/password.go` so the domain stays testable
   and the timing tests have a seam.
2. The unregistered-email login path runs a **dummy `bcrypt.CompareHashAndPassword`
   against a fixed throwaway hash** before returning the generic failure.
3. `RegisterOrAttach` finds by email first; if found, it sets `password_hash`
   on the existing account (preserving OAuth identities); otherwise it
   creates a new account. The attach path relies on the OAuth provider's
   prior email verification — a brand-new email/password registration is
   accepted unverified (email verification is out of scope; documented
   trade-off in the plan's "Gaps flagged for review").

## Consequences

- **One new dependency**: `golang.org/x/crypto` (the only new external
  import; covered by `govulncheck`). A `password_hash text` column is added
  to `accounts` (migration `0002`); nullable because OAuth-only accounts
  carry no password.
- **Performance**: bcrypt verify dominates login latency (~250 ms at cost
  12). The dummy compare on the unregistered-email path costs the same,
  which is the point — observable in the bcrypt verify latency histogram.
- **Security**: the no-plain-text invariant is asserted by a grep-based
  security test over the integration run's captured logs and response bodies
  (SC-004). The enumeration-resistance invariant (identical timing for
  unregistered vs. wrong-password) is asserted by a unit test.
- **Simplicity**: a separate `credentials` table was rejected — a layer with
  one consumer (Principle II). The `password.go` wrappers are kept only to
  localize the bcrypt import and give the timing tests a seam; if a second
  scheme never appears, the wrappers collapse to direct calls.
