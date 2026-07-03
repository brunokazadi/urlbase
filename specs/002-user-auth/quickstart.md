# Quickstart: Email & Password Authentication (delta over 001)

**Plan**: [plan.md](./plan.md) | **Contracts**: [contracts/apid-auth.md](./contracts/apid-auth.md)

This extends the existing [001 quickstart](../001-urlbase-url-shortener/quickstart.md). The stack, env, and test tiers are unchanged; only the auth flow is new.

## Prerequisites (unchanged)

- Go 1.25.x, Node 22 LTS, Docker (for compose + testcontainers)
- The existing `.env` (no new variables; bcrypt cost and rate-limit defaults are code constants, the rate limit reuses `RATE_*` overrides)

## Apply the migration

```bash
make migrate   # runs 0001 (existing) + 0002 (accounts.password_hash)
```

## Run the auth flow locally

```bash
make dev-stack && make migrate
make dev-apid         # :8081
make dev-redirectd    # :8080 (unchanged; no redirect-path changes)
cd web && npm ci && npm run dev   # :3000
```

Smoke check the new endpoints:

```bash
# Register a new account.
curl -i -XPOST localhost:8081/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"me@example.com","password":"correct-horse-7"}'

# Log in (wrong password → generic 401).
curl -i -XPOST localhost:8081/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"me@example.com","password":"wrong"}'

# Bad email format → specific 400.
curl -i -XPOST localhost:8081/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"not-an-email","password":"correct-horse-7"}'
```

## Tests (run before marking any task complete)

```bash
make test-unit         # identity: hash/verify, strength, merge, enumeration-resistance
make test-integration  # register → logout → login; rate limit; session revocation
make test-e2e          # Playwright: register, logout, login, error rendering
make coverage          # 80% floor on internal/ (SC-012)
```

## Security assertion

The no-plain-text invariant (SC-004) is verified by a grep over the
integration test run's captured logs and response bodies: no line may
contain the submitted password string. Run:

```bash
go test -run SecurityNoPlaintext ./cmd/apid/...
```
