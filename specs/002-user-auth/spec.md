# Feature Specification: Email & Password Authentication

**Feature Branch**: `002-user-auth`

**Created**: 2026-07-03

**Status**: Draft

**Input**: User description: "Add user authentication with email and password login. Users should be able to register, log in, and log out. Passwords must be securely hashed. Include error handling for incorrect passwords, unregistered emails, and badly formatted email addresses."

> **⚠️ Artifact conflict — resolved by clarification; amendment pending (Constitution Principle I).**
>
> The ratified URLBase specification (`specs/001-urlbase-url-shortener/spec.md`, FR-015) states:
> *"Sign-in MUST be available only through Google or GitHub; no passwords exist anywhere in the product."*
>
> This feature adds email/password auth, which contradicts FR-015. The maintainer has decided (see Clarifications, Q1) to **amend FR-015 to allow passwords alongside Google/GitHub**. Per the constitution's Governance section, that amendment is a separate PR to `specs/001-…/spec.md` with rationale and an impact assessment, and it MUST land before this feature is implemented — otherwise implementing it would violate Principle I (code/artifacts MUST NOT silently diverge). The privacy page (FR-040) must also be updated to disclose password-credential handling.
>
> This spec proceeds on the maintainer's decision; the amendment is recorded as a prerequisite in Assumptions.

## Clarifications

### Session 2026-07-03

- Q: This feature contradicts FR-015 ("no passwords exist anywhere in the product"). How should the conflict be resolved? → A: Amend FR-015 to allow passwords alongside Google/GitHub. The amendment is a separate PR to `specs/001-…/spec.md` (rationale + impact assessment) and MUST land before implementation; the privacy page (FR-040) is updated to disclose password-credential handling.
- Q: Should login reveal whether an email is registered (the account-enumeration trade-off)? → A: Generic enumeration-resistant message — login failures for "unregistered email" and "incorrect password" use identical wording and indistinguishable timing, so an attacker cannot confirm whether an email is registered.
- Q: When a password registration uses an email that already has an OAuth account, what happens? → A: Attach the password to the existing account (one account per email, consistent with `specs/001-…` FR-019). The user can then sign in either way; no second account is created.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Register (Priority: P1)

A new visitor chooses to sign up with an email address and a password they pick, and immediately becomes a signed-in user.

**Why this priority**: Registration is the entry point for the other two actions; without it, login has no accounts to log into.

**Independent Test**: On a fresh visit, register with a valid email and a reasonably strong password, and land on the authenticated home/dashboard screen as a signed-in user.

**Acceptance Scenarios**:

1. **Given** a visitor on the registration page, **When** they submit a valid, not-yet-registered email and a password that meets the strength rules, **Then** an account is created and they are signed in immediately.
2. **Given** a registration attempt with a badly formatted email address (missing `@`, invalid domain, trailing spaces), **When** the visitor submits, **Then** they see a specific, human-readable error naming the problem with the email — not a generic failure.
3. **Given** a registration attempt with an email that is already registered, **When** the visitor submits, **Then** they see a clear message that an account already exists for that email and an invitation to sign in instead.
4. **Given** a registration attempt with a password that does not meet the strength rules, **When** the visitor submits, **Then** they see a specific message stating which rule the password failed (e.g., too short, missing a required character class).
5. **Given** a successful registration, **When** the account is created, **Then** the password is stored only in hashed form — the plain-text password is never persisted or logged.

---

### User Story 2 - Log in (Priority: P2)

A returning user enters their email and password to establish a signed-in session.

**Why this priority**: Login is the recurring action; it depends on registration existing.

**Independent Test**: Register, sign out, then log back in with the same credentials and land on the authenticated screen.

**Acceptance Scenarios**:

1. **Given** a returning user on the login page, **When** they submit a registered email and the correct password, **Then** they are signed in and land on the authenticated home/dashboard.
2. **Given** a login attempt with a badly formatted email, **When** the visitor submits, **Then** they see a specific error naming the formatting problem.
3. **Given** a login attempt with a well-formed but unregistered email, **When** the visitor submits, **Then** they see the same generic "that email and password combination didn't match an account" message as an incorrect-password attempt, with indistinguishable timing.
4. **Given** a login attempt with a registered email but an incorrect password, **When** the visitor submits, **Then** they see the same generic message as the unregistered-email case — an attacker cannot tell the two apart.
5. **Given** a successful login, **Then** the password is never sent back to the browser and never appears in logs or responses.

---

### User Story 3 - Log out (Priority: P3)

A signed-in user ends their session.

**Why this priority**: Lowest priority — it is the safety valve, not the entry point.

**Independent Test**: Log in, then log out, and confirm the next request to a protected page redirects to login.

**Acceptance Scenarios**:

1. **Given** a signed-in user, **When** they activate the log-out action, **Then** their session ends immediately and a subsequent visit to a protected page requires signing in again.
2. **Given** a logged-out user, **When** they use the browser's back button, **Then** protected pages are not reachable without re-authenticating (no caching of the authenticated state).

---

### Edge Cases

- **Badly formatted email**: rejected at both registration and login with a specific message (not a generic "invalid" or a silent accept).
- **Password too weak**: rejected at registration with the failed rule named.
- **Duplicate email on registration**: refused with a sign-in invitation (no partial account created).
- **Incorrect password on login**: refused; the message does not confirm or deny the email's existence to an attacker (see Assumptions on enumeration resistance).
- **Concurrent registration of the same email**: exactly one account is kept; the other registrant is told the email is taken.
- **Password added to an existing OAuth account**: a visitor who signs in via Google and later registers with the same email + a password gets the password attached to their existing account; they can then sign in either way. No second account is created, and the OAuth identity is preserved.
- **Session expiry**: an expired session behaves like a logged-out user — protected pages redirect to login.
- **Empty or whitespace-only fields**: rejected with a specific "this field is required" message.
- **Very long inputs**: rejected with a specific length message rather than crashing or truncating.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The system MUST allow a visitor to register an account by submitting an email address and a password.
- **FR-002**: The system MUST validate the email format at registration and reject badly formatted addresses with a specific, human-readable message naming the problem.
- **FR-003**: The system MUST enforce password strength rules at registration and reject weak passwords with a specific message stating which rule was failed.
- **FR-004**: The system MUST refuse to create a second account for an already-registered email, with a message that invites the visitor to sign in instead. If the existing account was created via OAuth (Google/GitHub) and the visitor now registers with the same email and a password, the system MUST attach the password to that existing account rather than create a new one — one account per email, consistent with `specs/001-…` FR-019. **Note**: the attach path runs only when the email matches an existing account whose OAuth identity was already verified by the provider at sign-in time; standalone email/password registration for a brand-new address is accepted unverified (email verification is out of scope, per the Out of Scope section). This trade-off is recorded in the plan's "Gaps flagged for review."
- **FR-005**: The system MUST store passwords only in hashed form using a deliberately slow, salted hashing approach; the plain-text password MUST never be persisted, logged, or returned in any response.
- **FR-006**: The system MUST allow a registered user to log in by submitting their email and password.
- **FR-007**: The system MUST validate the email format at login and reject badly formatted addresses with a specific message.
- **FR-008**: The system MUST reject a login for a well-formed but unregistered email with the **same generic `invalid_credentials` message used for an incorrect password** (see FR-012) — no register-invitation is shown at login, so an attacker cannot confirm whether an email is registered. The invitation to register lives only on the registration page's duplicate-email path (FR-004).
- **FR-009**: The system MUST reject a login for a registered email with an incorrect password.
- **FR-010**: The system MUST allow a signed-in user to log out, ending their session immediately.
- **FR-011**: After logout, the system MUST require re-authentication for any protected page, including when the browser's back button is used.
- **FR-012**: Every authentication failure MUST surface as a specific, human-readable message — never a silent success or a generic "something went wrong". For login, the "unregistered email" and "incorrect password" cases MUST use **identical wording and indistinguishable timing** (a generic "that email and password combination didn't match an account" message), so an attacker cannot confirm whether an email is registered. Badly formatted emails, weak passwords at registration, and duplicate emails at registration remain distinct, specific messages because they help a legitimate user without enabling enumeration.
- **FR-013**: The system MUST rate-limit repeated failed login attempts against a single email to blunt password-guessing attacks, with a clear "slow down, retry after X" message when the limit is reached.

### Key Entities

- **User Account**: an identity keyed by a unique email address, holding an optional hashed password and optional OAuth provider identities (Google/GitHub). One account per email; an account may carry any combination of these sign-in methods.
- **Session**: the signed-in state established after login or registration, revocable on logout.
- **Credential (hashed password)**: the stored verifier — a salted hash of the password; never the password itself.

### Out of Scope

- Password reset / forgotten-password flows (a follow-up feature; this spec covers register, login, logout only).
- Email verification of new addresses.
- Changing a registered email address.
- Two-factor authentication.
- Social/OAuth sign-in (already covered by the existing URLBase spec where applicable).
- Account deletion (covered elsewhere where it exists).

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A first-time visitor can register and reach the authenticated screen in under 30 seconds.
- **SC-002**: A returning visitor can log in and reach the authenticated screen in under 15 seconds.
- **SC-003**: Every malformed email, weak password, and duplicate-email-at-registration case yields a distinct, human-readable error that names the specific problem; the incorrect-password and unregistered-email login cases yield the **identical** generic `invalid_credentials` message (per FR-012) — verifiable by inspecting each error message and asserting the two login-failure messages are byte-identical.
- **SC-004**: Zero plain-text passwords are ever persisted, logged, or returned in any response — verifiable by an audit that no storage or log line contains the submitted password.
- **SC-005**: A brute-force attacker making more than the rate limit of failed login attempts against a single email is throttled with a concrete retry-after wait.

## Assumptions

- **Session-based auth**: the default for web authentication is a server-side session with a cookie; the existing URLBase codebase already uses Redis-backed sessions (ADR-006) and this feature would reuse that rather than introduce stateless tokens.
- **Password strength**: a reasonable default is a minimum length (e.g., 8 characters) with at least two character classes; the exact thresholds are a design decision, but some explicit rule is required (FR-003).
- **Hashing**: a deliberately slow, salted hash (e.g., Argon2id or bcrypt) is the industry default for password storage; the specific algorithm is a design decision in `/speckit-plan`.
- **Email format**: validated for well-formedness (a single `@`, a domain with a dot, no spaces); deliverability is not checked at registration (out of scope: email verification).
- **Enumeration resistance**: login failures for "unregistered email" and "incorrect password" use identical wording and indistinguishable timing (per FR-012); only badly-formatted-email, weak-password, and duplicate-email-at-registration cases give distinct messages.
- **Attach-to-existing verification**: the FR-004 attach path relies on the OAuth provider's prior email verification (Google/GitHub both verify at sign-in time); the feature performs no independent email verification. A brand-new email/password registration is accepted unverified — the documented trade-off (see plan, "Gaps flagged for review" #3).
- **Concurrent registration**: a uniqueness constraint on email is the authority; ties resolve to exactly one account (mirrors the existing slug-collision pattern).
- **Conflict with existing spec**: this feature contradicts `specs/001-…/spec.md` FR-015 ("no passwords exist anywhere in the product"). The conflict is flagged above; resolving it is a prerequisite for implementation.
