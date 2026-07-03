# URLBase

A URL shortener whose promise is that every short link is **fast, safe, and
honest**: it resolves near-instantly, it can be inspected before visiting, and
it counts clicks without surveilling the people who click.

## What's here

A Go + TypeScript monorepo with three deployables:

- **redirectd** (`cmd/redirectd`) — the isolated fast path: redirect
  resolution, preview pages (`+` suffix), gone pages, click emission.
- **apid** (`cmd/apid`) — the write path and query API: OAuth, sessions, link
  management, safety screening, reports, analytics queries.
- **web** (`web/`) — Next.js marketing pages (static) + client-rendered
  dashboard.
- **opsctl** (`cmd/opsctl`) — the minimal operator CLI.

Shared domain packages live in `internal/` (`links`, `analytics`, `safety`,
`identity`) and import no web framework, SQL driver, or third-party client
(Constitution Principle IV).

## Quick start

```sh
make dev-stack        # PostgreSQL + Redis via docker compose
make migrate          # apply schema
make dev-redirectd    # :8080
make dev-apid         # :8081 (in another shell)
cd web && npm ci && npm run dev   # :3000
```

See [specs/001-urlbase-url-shortener/quickstart.md](specs/001-urlbase-url-shortener/quickstart.md)
for the full local-dev and test workflow.

## Tests

```sh
make test-unit        # table-driven Go domain tests
make test-integration # testcontainers: PostgreSQL + Redis boundaries
make test-e2e         # Playwright: journeys, keyboard, axe
make coverage         # 80% floor on internal/ (SC-012)
make loadtest         # k6: SC-002/SC-003 latency + throughput
```

Integration and e2e suites require a Docker daemon; they run as merge gates
in CI.

## Spec-driven pipeline

Everything is spec-driven (Constitution Principle I). The artifacts live in
[specs/001-urlbase-url-shortener/](specs/001-urlbase-url-shortener/):
constitution, spec, plan, research, data model, contracts, tasks, and
checklists. ADRs are in [docs/adr/](docs/adr/); the operator runbook is
[docs/OPERATIONS.md](docs/OPERATIONS.md).
