# ADR-001: Link lifecycle and slug retirement (tombstoning)

**Status**: Accepted · 2026-07-03

## Context

The spec makes three promises that interact: deleted links show a distinct
"deleted" page with correct gone semantics (FR-013), a slug once assigned is
never reissued to anyone (FR-007), and slug generation resolves collisions
invisibly (FR-006). Separately, expiry must evaluate consistently at the
boundary instant with no invalidation event (FR-009/FR-014).

## Decision

**Links are never physically deleted.** A link row carries a stored status
(`active`, `deactivated`, `suspended`, `disabled`, `deleted`) and deletion is
a tombstoning transition: `destination` and `owner_account_id` are scrubbed
to NULL; the slug, status, and creation date survive permanently. The UNIQUE
constraint on `slug` therefore keeps holding against tombstones, which
delivers all three promises with one mechanism. Anonymous links past their
30-day expiry follow the same rule: the slug is retired, never reclaimed.

**Expiry is a derived state, not a stored one.** `expired-by-date` is
computed at read time as `now >= expires_at` (the boundary instant counts as
expired, deterministically). The stored value is one absolute UTC instant —
the end of the creator's chosen calendar day (midnight of the following day,
UTC) — and that same instant governs redirect evaluation, dashboard display,
and the expired page. Expired links accept no transitions except deletion.

## Alternatives considered

- Physical deletion + a separate retired-slugs table: two mechanisms to keep
  consistent where one suffices; the uniqueness guarantee would depend on
  application discipline instead of a single constraint.
- Stored `expired` status materialized by a sweeper: needs a scheduled job
  and an invalidation event per expiry, and a click racing the sweeper reads
  inconsistently — exactly what FR-014 forbids.

## Consequences

- The links table grows monotonically; rows are small and the namespace is
  sized for it (ADR-002).
- Account deletion composes naturally: tombstone every owned link, then
  erase the account — scrubbed tombstones preserve retirement (FR-020).
- Every state change that is an *event* (deactivate, delete, suspend,
  disable, and reversals) must invalidate caches (ADR-003); expiry needs
  nothing.
