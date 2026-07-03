# ADR-005: Click pipeline — shape, flush bound, loss semantics

**Status**: Accepted · 2026-07-03

## Context

Redirects must be counted (FR-033–038) but recording a click must never delay
the redirect (FR-038), and fresh clicks must be queryable within a minute
(FR-037, SC-010). The redirect path's 50ms p95 budget (SC-002) leaves no room
for a synchronous database write per click. No per-visitor identifier may be
stored (FR-035).

## Decision

**Buffered in-process async worker.** redirectd holds an `analytics.Worker`
with a bounded channel (capacity 10,000) and a single flusher goroutine that
writes batches (≤500) into PostgreSQL on a **10-second flush interval** or
when a batch fills — whichever comes first.

- **Never delays the redirect**: `Emit` is a non-blocking channel send. When
  the buffer is full, the click is dropped (counted via `Dropped()`) rather
  than blocking the caller.
- **Freshness ≤ 60s**: the 10s flush interval keeps fresh clicks queryable
  well inside SC-010's one-minute budget, with margin for a single batch
  insert.
- **Explicit lifecycle**: `Run` drains until `ctx` is cancelled, then
  flushes the remaining buffer on shutdown (Principle V). Graceful drain
  loses nothing; an abnormal crash loses at most the last 10s of buffered
  clicks — the accepted trade-off for never delaying redirects (FR-038).
- **No identifiers**: the `ClickEvent` carries only `{link_id, clicked_at,
  source, country}`; the `click_events` schema has no IP/UA/session column,
  and the visitor's address is used in-request for geo lookup only (FR-035,
  R17). Crawler clicks are dropped at emission (FR-036).

## Alternatives considered

- **Synchronous write per click**: spends the redirect latency budget on a
  DB round trip; rejected (FR-038).
- **External message broker (Kafka/Redis Streams)**: at 100 rps the
  in-process buffer is sufficient; a broker adds operational complexity with
  no justifying requirement (Principle II).
- **ClickHouse / columnar store**: premature; PostgreSQL handles the query
  volumes and the window indices. A daily-rollup table is deferred until
  measurement shows window queries breaching budgets.

## Consequences

- A crash may lose up to 10s of clicks; the `urlbase_resolve_errors_total`
  counter and the worker's drop counter make this observable (Principle VI).
- The `total_clicks` lifetime counter on the `links` row is updated in the
  same batch transaction, so it stays consistent with the events table.
