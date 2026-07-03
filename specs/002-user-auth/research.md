# Phase 0 Research: Email & Password Authentication

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-07-03

Each entry: Decision / Rationale / Alternatives considered.

## R1. Password hashing scheme (feeds ADR-010, FR-005)

- **Decision**: bcrypt via `golang.org/x/crypto/bcrypt`, cost 12.
- **Rationale**: bcrypt is the user-requested industry standard; `x/crypto` is the Go ecosystem's canonical, audited home. Cost 12 (~250ms verify on 2026 hardware) is the current sweet spot — slow enough to blunt offline attacks on a stolen hash, fast enough that login stays well under the 1s budget. bcrypt salts internally, so no separate salt column is needed.
- **Alternatives**: Argon2id (stronger against GPU/ASIC attacks, but `x/crypto` doesn't ship it — would need a third-party module, rejected per Principle II unless justified); scrypt (fine, less ubiquitous); SHA-256/SHA-3 (rejected — too fast, no memory hardness).

## R2. Password strength rules (feeds FR-003)

- **Decision**: minimum 8 characters, drawn from at least 2 of the 4 character classes (lowercase, uppercase, digits, symbols). Maximum 1024 characters (bcrypt truncates at 72 bytes; the cap prevents DoS via huge inputs and documents the truncation).
- **Rationale**: the spec's documented default; meets a reasonable baseline without imposing the hostile complexity of mandatory mixed-everything rules. The 72-byte bcrypt truncation is real — passwords longer than 72 bytes are effectively truncated, so the cap is honest about that.
- **Alternatives**: NIST-style "length only, no composition rules" (simpler, but the spec's acceptance scenario names "missing a required character class" — so a class rule is in scope); 12+ chars (rejected — harsher on users without a justifying threat model).

## R3. Enumeration-resistant login (feeds FR-012, ADR-010)

- **Decision**: the unregistered-email login path runs a dummy `bcrypt.CompareHashString` against a fixed throwaway hash before returning the generic failure, so its timing matches a real wrong-password verify. The response wording is identical for both cases.
- **Rationale**: an attacker timing login responses can distinguish "email exists, wrong password" (slow, bcrypt runs) from "email doesn't exist" (fast, no bcrypt) — the dummy compare closes that gap. The generic message ("that email and password combination didn't match an account") reveals nothing.
- **Alternatives**: distinct messages (rejected — Q2 chose generic); constant-time everything including the DB lookup (over-engineering — the bcrypt cost dominates and the dummy compare is sufficient).

## R4. Account-merge on email collision (feeds FR-004, Q3)

- **Decision**: `RegisterOrAttach` finds the account by email first; if it exists, it sets `password_hash` on it (preserving any OAuth identities); if not, it creates a new account. The UNIQUE constraint on `accounts.email` is the authority for concurrent-registration ties.
- **Rationale**: Q3's decision keeps the one-account-per-email invariant (FR-019 in `specs/001-…`). A user who signed in via Google can later set a password and sign in either way.
- **Alternatives**: refuse and invite an OAuth-then-settings flow (rejected — Q3 chose attach); create a separate password-only account (rejected — breaks FR-019).

## R5. Failed-login rate limit (feeds FR-013)

- **Decision**: 5 failed attempts per email per rolling hour, reusing the existing `redisx.SlidingWindow` limiter (R5 from `specs/001-…`), keyed by normalized email. 429 + `Retry-After` + "slow down — you can try again in X minutes." Successful login does not reset the counter (a real attacker shouldn't get a fresh budget by one success).
- **Rationale**: mirrors the existing anonymous-creation limit's mechanics; the spec left the number tunable and 5/hour is the same default.
- **Alternatives**: per-IP limiting (rejected — NAT-shared addresses punish honest users, and email-keyed is more precise for password-guessing); CAPTCHA (out of scope — adds a third-party dependency and a UX cost).

## R6. Session management (feeds FR-010/011)

- **Decision**: reuse the existing Redis `SessionStore` (ADR-006 from `specs/001-…`). Register and login both call `sessions.Create(accountID)` and set the same `urlbase_session` + `urlbase_csrf` cookies; logout calls `sessions.Revoke`. No new session machinery.
- **Rationale**: ADR-006 already justifies server-side sessions over stateless tokens (revocation on logout, account deletion, operator bans). Adding a second auth method doesn't change that.
- **Alternatives**: JWT (rejected in ADR-006 — no server-side revocation).

## R7. Email validation (feeds FR-002/007)

- **Decision**: a pragmatic well-formedness check — must contain exactly one `@`, the local part non-empty, the domain a parsable host with at least one dot (or a localhost override for dev), no whitespace. Deliverability is not checked (email verification is out of scope).
- **Rationale**: catches the spec's "badly formatted email" cases (missing `@`, invalid domain, trailing spaces) without a heavyweight RFC 5322 parser. Normalized to lowercase before storage (consistent with the existing `identity.SignIn` email handling).
- **Alternatives**: `net/mail.ParseAddress` (accepts display-name forms the spec doesn't want); a full regex (rejected — RFC 5322 regexes are famously wrong).

## R8. The password-hash column (feeds data-model.md)

- **Decision**: nullable `text` column `accounts.password_hash`, added by migration `0002`. Nullable because OAuth-only accounts have no password; an account may carry any combination of OAuth identities and a password.
- **Rationale**: one column on the existing table is simpler than a separate `credentials` table (Principle II — a separate table is a layer with one consumer). `text` because bcrypt hashes are ASCII strings.
- **Alternatives**: `bytea` (works, but bcrypt output is ASCII so `text` reads better); a separate `credentials` table (rejected above).
