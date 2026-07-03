# Contract: apid auth endpoints (email & password)

Extends the existing `specs/001-…/contracts/apid-http.md`. The existing
`/auth/{provider}/start|callback` (OAuth) and `POST /auth/logout` are
unchanged. This adds `POST /auth/register` and `POST /auth/login`.

All responses use the existing error-body shape:

```json
{ "error": { "code": "machine_readable_code", "message": "human-readable, specific" } }
```

Session cookies: same `urlbase_session` (httpOnly, Secure, SameSite=Lax) +
`urlbase_csrf` as the OAuth flow. CSRF guard applies to state-changing routes
(register and login establish a session; logout is already CSRF-guarded).

## POST /auth/register

Body: `{"email": "...", "password": "..."}`

- `201` — account created or password attached to an existing OAuth account
  (Q3). Sets session + CSRF cookies. Body: `{"account": {"email": "...",
  "created_at": "..."}}`. Redirects the browser to `/dashboard`.
- `400 bad_email_format` — "That doesn't look like a valid email address.
  It needs an @ and a domain with a dot."
- `400 weak_password` — specific per failed rule:
  - `weak_password_too_short` — "Passwords must be at least 8 characters."
  - `weak_password_no_classes` — "Passwords must use at least two of:
  lowercase, uppercase, digits, symbols."
  - `weak_password_too_long` — "Passwords must be at most 1024 characters."
- `409 email_taken` — "An account with that email already exists. Sign in
  instead?" (This case is for when the existing account *already has a
  password* — the visitor should sign in, not re-register. When the existing
  account is OAuth-only, the password is attached and the response is `201`.)
- `429 rate_limited` + `Retry-After` — "Slow down — you can try again in X
  minutes." (Registration is also rate-limited per IP to blunt abuse.)
- The plain-text password NEVER appears in any response, log, or persisted
  row (FR-005, SC-004).

## POST /auth/login

Body: `{"email": "...", "password": "..."}`

- `200` — session established. Sets session + CSRF cookies. Body:
  `{"account": {"email": "...", "created_at": "..."}}`.
- `400 bad_email_format` — "That doesn't look like a valid email address."
- `401 invalid_credentials` — **the generic message** for both
  unregistered-email and wrong-password (FR-008/009/FR-012): "That email and
  password combination didn't match an account." The timing is
  indistinguishable between the two cases (dummy bcrypt compare on the
  unregistered-email path).
- `429 rate_limited` + `Retry-After` — "Slow down — you can try again in X
  minutes." Keyed by email; 5 failed attempts per rolling hour.

## POST /auth/logout (unchanged from 001)

`204`, CSRF-guarded, revokes the session.

## Behavior notes

- Register and login both establish a session via the existing
  `SessionStore.Create`; the browser sees the same cookies the OAuth flow
  sets.
- The failed-login rate limit is keyed by **normalized email**, not IP — an
  attacker guessing passwords against one account is the threat, and
  email-keyed limiting is precise. (Registration remains IP-keyed to match
  the existing anonymous-creation limit.)
- The dummy-compare on the unregistered-email login path is observable only
  in metrics (bcrypt verify latency histogram); it produces no
  account-specific side effect.
