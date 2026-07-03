# Quickstart: URLBase local development

**Plan**: [plan.md](./plan.md) | **Contracts**: [contracts/](./contracts/)

## Prerequisites

- Go 1.25.x, Node 22 LTS, Docker (for compose + testcontainers)
- MaxMind GeoLite2-Country.mmdb (free license) at `deploy/geoip/` — a tiny
  test fixture .mmdb is checked in for tests
- OAuth client credentials (Google + GitHub) for manual auth testing — all
  automated tests use fakes and never need them

## Run the stack

```bash
docker compose -f deploy/docker-compose.yml up -d   # PostgreSQL + Redis
make migrate                                        # apply schema (data-model.md)
make dev-apid                                       # apid on :8081 (screening=fake by default)
make dev-redirectd                                  # redirectd on :8080
cd web && npm ci && npm run dev                     # web on :3000, proxying /api + /auth to :8081
```

Environment (see `deploy/example.env`): `DATABASE_URL`, `REDIS_URL`,
`PUBLIC_BASE_URL`, `GOOGLE_OAUTH_*`, `GITHUB_OAUTH_*`,
`SAFE_BROWSING_API_KEY` (empty ⇒ fake screener), `GEOIP_DB_PATH`,
`URLBASE_OPS_TOKEN`, rate-limit overrides (`RATE_CREATE_PER_HOUR=5`,
`RATE_REPORT_PER_HOUR=5`, `REPORT_SUSPEND_THRESHOLD=5`).

Smoke check:

```bash
curl -s -XPOST localhost:8081/api/links -d '{"destination":"https://example.com"}' | jq .
curl -sI localhost:8080/<slug>      # expect 302 + Location, no Set-Cookie
curl -s  localhost:8080/<slug>+     # preview page
```

## Tests (Principle III — run before marking any task complete)

```bash
make test-unit          # go test ./internal/... (table-driven; no containers)
make test-integration   # testcontainers: PostgreSQL + Redis boundaries
make test-web           # web unit/lint/typecheck (strict TS)
make test-e2e           # Playwright: journeys, keyboard-only, axe (starts full stack)
make test               # all of the above; enforces 80% coverage on internal/
```

Load test (SC-002/SC-003 — needs the stack running):

```bash
make loadtest           # k6: hot set at 50ms p95/120ms p99, cold at 250ms p99, ≥100 rps
```

Lighthouse budgets (SC-005):

```bash
cd web && npm run build && npm run lighthouse   # ≥95 all categories, LCP <1.5s simulated 4G
```

## Operator workflow (see docs/OPERATIONS.md once implemented)

```bash
export URLBASE_OPS_TOKEN=...
opsctl reports list
opsctl link show <slug>
opsctl link disable <slug> --reason "confirmed phishing"
```

## CI gates (all merge-blocking)

gofmt, golangci-lint, eslint, prettier, `make test` (with coverage floor),
govulncheck + npm audit, Lighthouse budgets. See constitution Quality Gates.
