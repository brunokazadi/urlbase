# ADR-006: Redis sessions over stateless tokens

**Status**: Accepted · 2026-07-03

## Context

Signed-in creators need a session. The spec requires that account deletion
(FR-020) and operator disabling (FR-032) take effect immediately — every
session of that account must stop working right away — and that a creator can
sign out (FR-042). Stateful revocation is a stated reason this choice exists.

## Options

- **Stateless JWTs**: cryptographically signed, no server store. Revocation
  needs a denylist (a server store after all) or short TTLs + refresh churn.
  Account deletion would leave live tokens valid until they expire — a real
  window where a deleted account's session still works.
- **Opaque server-side sessions in Redis**: a random unguessable token points
  at a server record; revocation is `DEL`. A per-account index enables
  revoke-all in one round trip.

## Decision

Opaque, Redis-backed sessions with a per-account set index. Cookie:
httpOnly, Secure, SameSite=Lax, 30-day rolling TTL refreshed on read. CSRF:
double-submit token (header mirrors cookie) on every state-changing route —
SameSite=Lax alone doesn't cover every cross-site POST vector.

## Consequences

- Account deletion composes: `RevokeAll(accountID)` before the erasure
  transaction commits, so no session survives the account (FR-020).
- Operator disabling revokes every session immediately (FR-032).
- Redis is a hard dependency for apid (redirectd degrades without it; apid
  does not — sessions and rate limiting cannot function without it).
- The session store is trivially faked in tests; no JWT library or key
  rotation to maintain (Principle II: one less dependency).
