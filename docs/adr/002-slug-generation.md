# ADR-002: Slug generation — alphabet, length, sizing, collision retry

**Status**: Accepted · 2026-07-03

## Context

Slugs must be 8 characters or fewer from an alphabet excluding look-alike
characters (FR-004), never collide with platform page addresses (FR-005),
resolve simultaneous collisions invisibly (FR-006), and — because retirement
is permanent (ADR-001) — the namespace must absorb every slug ever issued.

## Decision

- **Alphabet**: `abcdefghjkmnpqrstuvwxyz23456789` — lowercase a–z minus
  `i`, `l`, `o`; digits 2–9. 31 characters; every classic confusable pair
  (0/o, 1/l/i) is gone, so slugs survive being read aloud or retyped.
- **Length**: fixed 7. Namespace 31⁷ ≈ 27.5 billion. At 10M lifetime links
  the per-generation collision odds are ~0.04%; even at 100M they stay
  ~0.4% — retries remain invisible noise.
- **Generation**: crypto/rand, uniform over the alphabet.
- **Collision handling**: the database UNIQUE constraint over *all* rows
  (including tombstones) is the only collision authority. On conflict the
  insert is retried with a fresh slug, bounded at 5 attempts; more than one
  retry fires a metric because it means something systemic.
- **Platform-page guarantee**: a reserved-path list (`api`, `auth`, `about`,
  `privacy`, `dashboard`, `robots.txt`, …) is checked at generation, and edge
  routing sends reserved paths to web/apid before slug resolution — two
  independent defenses. Structurally, no current reserved word is even
  producible (each contains an excluded character or has length ≠ 7).

## Alternatives considered

- Crockford base32 (keeps 0/1 — rejected for look-alikes); base58 (mixed
  case — rejected for verbal sharing); length 8 (no need — 7 already leaves
  4 orders of magnitude headroom against retirement).
- Pre-checking slug existence before insert: TOCTOU race; the constraint is
  still required, so the pre-check adds latency and nothing else.

## Consequences

- Slug validation is a pure shape check (`length == 7`, chars in alphabet),
  letting redirectd route malformed paths to the never-existed page with no
  lookup.
- Growing the namespace later (length 8) is a forward-compatible change:
  existing 7-char slugs stay valid.
