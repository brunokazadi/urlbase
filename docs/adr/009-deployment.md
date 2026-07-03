# ADR-009: Single-region deployment risk posture

**Status**: Accepted · 2026-07-03

## Context

SC-004 requires 99.9% redirect availability and 99.5% dashboard availability.
The initial deployment is a single region (Fly.io or equivalent) with managed
PostgreSQL and Redis. Principle II demands that complexity — here,
multi-region replication — only land when a concrete requirement justifies it.

## Decision

**Single-region now, with an explicit risk note and a multi-region trigger.**

- **Mitigation posture**: provider SLA on managed PostgreSQL/Redis, health
  checks on every service, and an automatic restart policy. redirectd degrades
  gracefully when Redis is lost (LRU → PostgreSQL), so a Redis incident does
  not take the redirect path down.
- **Risk accepted**: a regional incident (the provider's entire region
  unavailable) leaves no headroom against the 99.9% redirect target. Over a
  calendar month, 99.9% allows ~43 minutes of unavailability; a single
  regional outage would blow that budget for the month it occurs in.
- **Multi-region trigger**: move to multi-region when *either* (a) measured
  availability over a rolling 90 days breaches 99.9% for redirects, or (b)
  sustained traffic growth pushes the single region past ~70% of its
  throughput headroom against SC-003's 100 req/s target. Either signal makes
  the added complexity a justified requirement (Principle II).
- **External uptime monitoring (plan Gap #2)**: 99.9%/99.5% cannot be
  *measured* by the services themselves. An external uptime monitor
  (e.g. Pingdom, Better Stack, or the provider's status page API) must be
  chosen before launch; SC-004 is unverifiable without it. This is a launch
  gate, not an implementation blocker.

## Alternatives considered

- **Multi-region from day one**: no justifying requirement yet; doubles
  operational complexity and cost for traffic that is well inside the single-
  region budget.
- **Self-hosted PostgreSQL/Redis**: loses the provider SLA that underpins the
  mitigation posture; rejected.

## Consequences

- The redirect path's 99.9% budget has no regional-failure headroom until the
  trigger fires; this is a documented, accepted risk.
- The external uptime monitor is a launch prerequisite (T078), not a
  post-launch improvement.
