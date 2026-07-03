# ADR-008: Two Go binaries instead of one

**Status**: Accepted · 2026-07-03

## Context

The redirect path carries materially stricter obligations than the rest of the
product: 50ms p95 / 120ms p99 latency (SC-002), 99.9% availability (SC-004)
versus 99.5% for the dashboard. Constitution Principle IV: components with
materially stricter latency or availability obligations MUST be isolated as
separate deployables so they form independent failure domains.

## Options

- **One binary**: simplest deploy, but dashboard/API load, OAuth outages, and
  deploys of write-path features all share the redirect path's fate and
  budget.
- **Two binaries (chosen)**: `redirectd` (redirect, preview, gone pages, click
  emission) and `apid` (auth, writes, safety, analytics queries), plus the
  `opsctl` CLI.

## Decision

Two service binaries in one Go module sharing `internal/` domain packages.
redirectd's dependency surface is deliberately smaller (no OAuth, no session
store) and it keeps serving from cache + PostgreSQL when Redis or apid are
down.

## Consequences

- redirectd deploys/restarts are independent of write-path changes — the
  99.9% budget is not spent on dashboard releases.
- Shared domain logic stays in `internal/` — no code duplication.
- Two containers to operate instead of one (accepted; ADR-009 covers posture).
