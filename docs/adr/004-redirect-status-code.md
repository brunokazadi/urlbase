# ADR-004: Redirect status code — 302, never 301

**Status**: Accepted · 2026-07-03

## Context

Shorteners conventionally choose between 301 (permanent) and 302/307
(temporary) redirects. URLBase promises click counting (FR-033–038) and a
deactivation kill-switch that propagates in seconds (FR-023), and safety
suspension that stops resolution (FR-031).

## Decision

**302 Found, with `Cache-Control: private, no-cache`. Never 301 (or 308).**

A permanent redirect is cached indefinitely by browsers and intermediaries:
subsequent clicks bypass URLBase entirely, which would silently break click
counting, deactivation, suspension, and expiry for every visitor who ever
followed the link once. 302 keeps the origin in the loop on every click; the
Cache-Control header stops intermediaries from replaying even the temporary
redirect.

307 is an acceptable equivalent for GET; 302 is chosen as the widely
understood convention. The SEO argument for 301 (link equity) is explicitly
not a product goal — short links are noindex by design (SC-006).

## Consequences

- Every click costs one round trip to redirectd — this is the point, and
  SC-002's budgets are set for it.
- The kill-switch and analytics work for all visitors, always.
