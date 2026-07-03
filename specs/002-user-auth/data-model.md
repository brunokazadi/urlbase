# Data Model Delta: Email & Password Authentication

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md)

This is a **delta over the existing schema** (`specs/001-…/data-model.md`). It adds one column and the semantics around it; everything else (links, click_events, reports, sessions, rate-limit counters) is unchanged.

## Migration 0002: accounts.password_hash

```sql
ALTER TABLE accounts ADD COLUMN password_hash text;
```

- **Nullable**: an account created via OAuth (Google/GitHub) has no password; `password_hash` is NULL until the owner sets one. An account may carry any combination of OAuth identities (`google_sub`, `github_id`) and a password (Q3).
- **Format**: a bcrypt hash string (cost 12, salt embedded). Never the plain-text password.
- **No new index**: lookups are by the existing `accounts.email` UNIQUE constraint; `password_hash` is only read after the account is found by email.

## Entity: accounts (extended)

| Column | Type | Constraints | Notes |
|--------|------|-------------|-------|
| (existing) id, email, google_sub, github_id, display_name, status, created_at | — | — | unchanged from `specs/001-…` |
| **password_hash** | text | NULL | NEW. The bcrypt verifier. NULL for OAuth-only accounts. |

**Uniqueness**: `email` remains UNIQUE (the one-account-per-email invariant, FR-019 in `specs/001-…`). `password_hash` has no uniqueness constraint — many accounts can share a hash without implication.

## Lifecycle: password credential

```text
   register (new email) ─────────────► account created, password_hash SET
   register (existing OAuth email) ───► password_hash SET on existing account (Q3)
                  │
   login correct password ───────────► session established
   login wrong password   ───────────► generic failure (dummy compare run)
   login unregistered email ─────────► generic failure (dummy compare run)
                  │
   OAuth sign-in on an account with a password_hash ──► still works (Q3: either method)
```

- Setting `password_hash` is an upsert: `RegisterOrAttach` finds by email, then either inserts a new row or updates `password_hash` on the existing row (preserving OAuth identities).
- There is no "change password" or "remove password" flow in this feature (out of scope); a password, once set, persists until the account is deleted.

## Validation rules (enforced in `internal/identity`)

- **Email** (FR-002/007): exactly one `@`, non-empty local part, a host with at least one dot (or a dev override), no whitespace; normalized to lowercase before lookup/storage.
- **Password** (FR-003): 8–1024 characters, at least 2 of {lowercase, uppercase, digits, symbols}. Each failing rule yields its own message.
- **Hash** (FR-005): `HashPassword` produces a bcrypt hash; `VerifyPassword` compares; the plain-text is never stored, logged, or returned.

## No other schema changes

- Sessions: reuse the Redis `session:{id}` / `account_sessions:{id}` keyspace from `specs/001-…`.
- Rate limiting: reuse the `ratelimit:login:{email}` sliding-window key (new prefix, same `SlidingWindow` mechanics).
- No new PostgreSQL tables; no new Redis key prefixes beyond `ratelimit:login:`.

## Down migration

```sql
ALTER TABLE accounts DROP COLUMN password_hash;
```
