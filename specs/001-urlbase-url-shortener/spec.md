# Feature Specification: URLBase — Fast, Safe, Honest URL Shortener

**Feature Branch**: `001-urlbase-url-shortener`

**Created**: 2026-07-02

**Status**: Draft

**Input**: User description: "Build URLBase, a URL shortener whose promise is that every short link is fast, safe, and honest: it resolves near-instantly, it can be inspected before visiting, and it counts clicks without surveilling the people who click." (Full prioritized stories, edge cases, success criteria, and scope exclusions provided in the invocation; custom slugs are excluded from scope, and signed-in creators gain an optional expiry date on their links.)

## Clarifications

### Session 2026-07-02

- Q: When the same person signs in with Google and with GitHub using the same email address, is that one URLBase account or two? → A: One account — providers sharing a verified email resolve to the same account.
- Q: Can a creator change or remove a link's expiry date after creation? → A: Editable while the link is active; once expired, a link stays expired and cannot be revived.
- Q: How long is click data retained beyond the 7/30-day viewing windows? → A: All click aggregates (daily counts with source and country breakdowns) are retained indefinitely; they contain no personal data.
- Q: What is the anonymous creation limit per visitor? → A: 5 links per rolling hour per visitor.
- Q: How many reports suspend a link pending operator review? → A: 5 reports.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Shorten and Redirect (Priority: P1)

A visitor with no account pastes a long web link on the landing page and receives a
working short link in at most three actions: paste, submit, copy. Anyone who clicks
an active short link lands on the destination with no perceptible delay, with no
cookies set and no script required. This is the product's heartbeat: with only this
story implemented, URLBase is already a usable, honest shortener.

**Why this priority**: Every other story decorates this one. If shortening or
redirecting fails, nothing else in the product matters.

**Independent Test**: On a fresh visit with no account, paste a valid long URL,
submit, copy the short link, open it in a clean browser session, and land on the
destination — verifying no cookies were set and the page works with scripting
disabled.

**Acceptance Scenarios**:

1. **Given** a visitor on the landing page, **When** they paste a valid http or
   https URL of at most 2048 characters and submit, **Then** a working short link
   is displayed with a one-click copy action, completing the journey in at most
   three actions (paste, submit, copy).
2. **Given** an anonymous visitor completing link creation, **When** the short
   link is shown, **Then** the 30-day expiry of anonymous links is stated clearly
   alongside an invitation to sign in for permanence.
3. **Given** an active short link, **When** anyone clicks it, **Then** they land
   on the destination with no perceptible delay, no cookies are set, and no
   script is required for the redirect to work.
4. **Given** a visitor submits input that is not a valid http/https URL (wrong
   scheme, malformed, or over 2048 characters), **When** they submit, **Then**
   they see a specific, human-readable error naming what is wrong with their
   input — not a generic failure.
5. **Given** a visitor who has exceeded the anonymous creation limit, **When**
   they submit another link, **Then** they see a clear "slow down, retry after X"
   message with a concrete wait time — never a silent failure.
6. **Given** a visitor submits a destination that points back at URLBase itself,
   **When** they submit, **Then** creation is refused with a specific message
   explaining that self-referential links are not allowed.

---

### User Story 2 - Accounts and Link Management (Priority: P2)

A creator signs in with Google or GitHub — no passwords exist anywhere in the
product — and manages their links from a dashboard: permanent by default,
optionally expiring, searchable, copyable, deactivatable, reactivatable, and
deletable. The creator can also delete their account entirely.

**Why this priority**: Permanence and management are what make URLBase worth
signing in for, and they gate everything owner-scoped (safety re-checks,
analytics). It builds directly on Story 1's creation and redirect behavior.

**Independent Test**: Sign in with a provider for the first time, land on an
empty dashboard, create a link with an expiry date, verify it appears in the list
with all its attributes, deactivate it and confirm it stops resolving within
seconds, reactivate it, delete it, and confirm the short address now shows the
"deleted" page.

**Acceptance Scenarios**:

1. **Given** a person who has never signed in, **When** they complete sign-in
   with Google or GitHub, **Then** an account is created and they land on an
   empty dashboard with an obvious next step for creating their first link.
2. **Given** a sign-in attempt that fails or is cancelled, **When** the person
   returns to URLBase, **Then** what happened is explained in plain language and
   a retry is offered.
3. **Given** a signed-in creator, **When** they create a link, **Then** the
   generated slug is 8 characters or fewer, drawn from an alphabet excluding
   look-alike characters, and can never collide with the platform's own page
   addresses.
4. **Given** a signed-in creator creating a link, **When** they optionally set an
   expiry date, **Then** the link resolves until that date and afterwards stops
   resolving and shows the expired page; with no expiry set, the link is
   permanent.
5. **Given** a creator with existing links, **When** they open the dashboard,
   **Then** they see each link's destination, status, creation date, expiry date
   when one is set, and click count, and can search, copy with one click,
   deactivate, reactivate, delete, and change or remove the expiry date of a
   link that has not yet expired.
6. **Given** an active link, **When** its creator deactivates it, **Then** the
   link stops resolving within seconds and clicking it shows the deactivated
   page.
7. **Given** a creator deleting a link, **When** they confirm the deletion,
   **Then** the deletion is permanent and its slug is never reissued to anyone.
8. **Given** a signed-in creator, **When** they request account deletion,
   **Then** a confirmation names the consequences — all their links stop
   resolving and their personal data is removed — and only after confirmation is
   the account deleted.

---

### User Story 3 - Trust and Safety (Priority: P3)

Every destination is screened at creation against a malicious-URL reputation
source. Anyone can inspect a short link before visiting by appending "+", and
anyone can report a link without an account. The operator has a minimal,
documented way to review reports and permanently disable links and accounts.

**Why this priority**: "Safe and honest" is the product's promise, but safety
mechanisms are only meaningful once links can be created (Story 1) and owned
(Story 2).

**Independent Test**: Attempt to shorten a known-flagged destination and receive
a refusal with explanation and contact path; append "+" to an existing short link
and see the full destination, creation date, continue action, and report action;
submit a report without an account and verify the operator can review it through
the documented process.

**Acceptance Scenarios**:

1. **Given** any link creation, **When** the destination is flagged by the
   malicious-URL reputation source, **Then** creation is refused with a
   non-accusatory explanation and a contact path for disputing the refusal.
2. **Given** the reputation source is unavailable, **When** a signed-in creator
   submits a link, **Then** creation succeeds and the link is re-checked when the
   source recovers; **When** an anonymous visitor submits a link, **Then**
   creation is refused with a transparent message explaining why.
3. **Given** any short link, **When** anyone appends "+" to it, **Then** instead
   of redirecting they see a preview showing the full destination (with
   internationalized domains rendered so their true form is visible), the
   creation date, a continue action, and a report action.
4. **Given** a destination whose domain uses look-alike characters to imitate
   another site, **When** its preview page is viewed, **Then** the domain is
   rendered so its true form is visible for what it is.
5. **Given** any visitor without an account, **When** they report a link,
   **Then** the report is accepted and queued for the operator; report
   submission is limited per visitor with a clear message when the limit is
   reached.
6. **Given** a link accumulating reports, **When** the fifth report arrives,
   **Then** the link stops resolving pending operator review.
7. **Given** queued reports, **When** the operator follows the documented review
   process, **Then** they can permanently disable links and accounts — without
   needing a full administrative interface.

---

### User Story 4 - Private Analytics (Priority: P4)

A link's owner sees how their link performs — clicks over 7-day and 30-day
windows, traffic sources, and countries — counted without cookies,
fingerprinting, or any per-visitor identifier.

**Why this priority**: Analytics deliver the "counts clicks without surveilling"
half of the promise, but only matter once owned links exist and are being
clicked.

**Independent Test**: Click an owned link from a few distinct sources, open the
link's analytics as its owner within a minute, and verify counts, source
breakdown, and country breakdown appear — while confirming no cookie or
identifier was set on the clicking browser.

**Acceptance Scenarios**:

1. **Given** an owned link with clicks, **When** the owner views its analytics,
   **Then** they see click counts over 7-day and 30-day windows, a breakdown by
   traffic source with unknown sources grouped as "direct", and a breakdown by
   country.
2. **Given** any click on a short link, **When** it is counted, **Then** no
   cookie, fingerprint, or per-visitor identifier is created; the visitor's
   address is used only momentarily to derive a country and is never stored.
3. **Given** a click from a known automated crawler, **When** counting occurs,
   **Then** that click is excluded from all counts.
4. **Given** a fresh click, **When** the owner views analytics, **Then** the
   click is visible within one minute.
5. **Given** any click, **When** it is recorded, **Then** recording never delays
   the click's redirect.

---

### Edge Cases

- **Simultaneous slug collision**: two links generated at the same moment collide
  on the same slug — exactly one is kept and generation retries invisibly for the
  other; no creator ever sees a duplicate-slug failure.
- **Self-referential destination**: a destination pointing back at URLBase itself
  is refused at creation with a specific message.
- **Oversized or malformed input**: rejected with specific messages naming the
  problem (scheme not http/https, malformed URL, over 2048 characters) — never a
  generic error.
- **Distinct "gone" states**: expired, deactivated, deleted, and never-existed
  short links each show a distinct, human-readable page with correct "gone"
  semantics — never a silent success, and a slug once assigned is never reused
  for a different destination.
- **Click at the expiry moment**: a click arriving at the moment a link expires
  resolves consistently — it either completes to the destination or shows the
  expired page, never a partial or contradictory outcome.
- **Concurrent edits**: the same account editing one link from two sessions
  resolves predictably — last write wins.
- **Sign-in provider outage**: a provider outage is explained in plain language
  with the alternative provider suggested.
- **Deceptive look-alike destinations**: internationalized or look-alike domains
  are rendered on the preview page so their true form is visible.
- **Reputation source recovers**: links created by signed-in creators during a
  reputation-source outage are re-checked on recovery; a link flagged on re-check
  stops resolving pending review (see Assumptions).
- **Preview of a non-resolving link**: appending "+" to an expired, deactivated,
  deleted, or disabled link shows that link's status rather than redirecting, and
  does not reveal the destination of a link that no longer resolves (see
  Assumptions).
- **Account deletion aftermath**: after account deletion, the former account's
  short links stop resolving with correct "gone" semantics and their slugs are
  never reissued, while the person's personal data is removed.

## Requirements *(mandatory)*

### Functional Requirements

#### Link creation and validation

- **FR-001**: The system MUST let any visitor — anonymous or signed in — shorten
  a destination URL that uses the http or https scheme and is at most 2048
  characters long, including destinations whose domain is internationalized
  (validated in normalized form).
- **FR-002**: The system MUST reject invalid input (unsupported scheme, malformed
  URL, over-length URL) with a specific, human-readable error that names what is
  wrong; it MUST never fail silently or generically.
- **FR-003**: The system MUST refuse, at creation, any destination that points
  back at URLBase itself, with a specific explanation. Only the submitted
  destination is evaluated; onward redirect chains are not followed at
  creation.
- **FR-004**: The system MUST generate slugs of 8 characters or fewer from an
  alphabet that excludes look-alike characters — at minimum the mutually
  confusable set 0/o and 1/l/i.
- **FR-005**: Generated slugs MUST never collide with the platform's own page
  addresses.
- **FR-006**: When two simultaneous creations collide on the same slug, exactly
  one MUST be kept and the other MUST retry invisibly; no creator ever sees a
  duplicate-slug failure.
- **FR-007**: A slug, once assigned, MUST never be reissued to anyone — not after
  expiry (including the 30-day anonymous expiry), deactivation, deletion, or
  account deletion.
- **FR-008**: Anonymous links MUST expire 30 days after creation; this MUST be
  stated clearly at creation — naming the concrete expiry date — alongside an
  invitation to sign in for permanence.
- **FR-009**: Links created by signed-in creators MUST be permanent by default;
  at creation, the creator MAY set an optional expiry date. The creator MAY
  change or remove the expiry date at any time before it passes; once a link
  has expired, it stays expired and cannot be revived. After expiry the link
  stops resolving and shows the expired page. The expiry instant is the end of
  the chosen calendar day in UTC, stored once and governing every place the
  expiry is evaluated or displayed.
- **FR-010**: Anonymous creation MUST be limited to 5 links per rolling hour per
  visitor; exceeding the limit MUST produce a clear "slow down, retry after X"
  message with a concrete wait time — never a silent failure. Visitors are
  identified for limiting purposes by network address — transient operational
  data disclosed on the privacy page; visitors sharing an address share the
  limit (an accepted limitation).
- **FR-011**: The anonymous creation journey MUST complete in at most three
  actions: paste, submit, copy. An action is a single discrete user input —
  the paste, one submit activation, one copy activation.

#### Redirect behavior

- **FR-012**: Clicking an active short link MUST land the visitor on the
  destination with no perceptible delay (bounded by SC-002), MUST set no
  cookies, and MUST require no script. The same no-cookie, no-script guarantee
  applies to preview pages and link-status pages.
- **FR-013**: Expired, deactivated, deleted, and never-existed short links MUST
  each show a distinct, human-readable page — never a silent success.
  Never-existed and deactivated links signal "not found" (a deactivated link
  may return); expired and deleted links signal "permanently gone". Links
  suspended pending review or disabled by the operator show a fifth distinct
  "unavailable" page revealing neither the destination nor review detail.
- **FR-014**: A click arriving at the moment a link expires MUST resolve
  consistently: either the destination or the expired page, never a partial or
  contradictory outcome.

#### Accounts

- **FR-015**: Sign-in MUST be available through Google or GitHub. Email and
  password sign-in is also available as a second method (`002-user-auth`,
  amended 2026-07-03); an account may carry any combination of OAuth
  identities and a password. Passwords MUST be stored only as salted,
  deliberately slow hashes (bcrypt); the plain-text password MUST never be
  persisted, logged, or returned in any response.

  *Amendment rationale (2026-07-03)*: the original wording ("no passwords
  exist anywhere in the product") prohibited password auth entirely. The
  maintainer decided to add email/password as a second sign-in method to
  broaden access for visitors who prefer not to use an OAuth provider. The
  `002-user-auth` feature implements it with enumeration-resistant login
  failures, per-email failed-login rate limiting, and bcrypt hashing; its
  privacy-page disclosure (FR-040) was extended to cover password-credential
  handling. See `specs/002-user-auth/` for the full design and the impact
  assessment.
- **FR-016**: A first successful sign-in MUST create the account and land the
  creator on an empty dashboard with an obvious next step — a clearly labeled
  action to create their first link.
- **FR-017**: A failed or cancelled sign-in MUST be explained in plain language
  with a retry offered.
- **FR-018**: When one sign-in provider is unavailable, the explanation MUST
  suggest the alternative provider; when both are unavailable, the sign-in
  page MUST say so plainly and invite a later retry.
- **FR-019**: Sign-ins from Google and from GitHub that carry the same verified
  email address MUST resolve to the same URLBase account, so a creator reaches
  the same dashboard and links through either provider. Sign-ins presenting an
  email address the provider has not verified MUST be refused with a
  plain-language explanation.
- **FR-020**: Account deletion MUST require a confirmation that names the
  consequences — all the creator's links stop resolving and their personal data
  is removed — and MUST honor those consequences upon confirmation.

#### Link management (dashboard)

- **FR-021**: The dashboard MUST list the creator's links — newest first — with
  destination, status, creation date, expiry date when one is set, and click
  count. Suspended and operator-disabled links MUST be visible with that
  status and a contact path, and no further review detail; no out-of-band
  notification exists in the product.
- **FR-022**: The dashboard MUST support search, one-click copy, deactivate,
  reactivate, delete, and — for links that have not yet expired — changing or
  removing the expiry date. Search matches against destination and slug and is
  the primary means of locating links in large collections.
- **FR-023**: Deactivating a link MUST stop it resolving within seconds; the
  authoritative bound is SC-011 (10 seconds).
- **FR-024**: Deleting a link MUST require confirmation and be permanent.
- **FR-025**: Concurrent changes to the same link from two sessions of the same
  account MUST resolve predictably: last write wins. Deletion is terminal and
  prevails over any concurrent edit; safety suspensions and operator actions
  override owner changes until resolved.

#### Trust and safety

- **FR-026**: Every destination MUST be checked against a malicious-URL
  reputation source at creation; flagged destinations MUST be refused with a
  non-accusatory explanation — one that names the failed check without
  asserting intent — and a clearly identified way to contact the operator to
  dispute the refusal.
- **FR-027**: While the reputation source is unavailable, signed-in creators MUST
  still be able to create links, which MUST be re-checked when the source
  recovers; anonymous creation MUST be refused with a transparent message during
  the outage. "Unavailable" means any failure to obtain a definitive verdict —
  timeout, error, or quota exhaustion.
- **FR-028**: A link flagged by the post-recovery re-check MUST stop resolving
  pending review; the suspension is visible on the owner's dashboard per
  FR-021.
- **FR-029**: Appending "+" to any short link MUST show a preview instead of
  redirecting, containing: the full destination with internationalized domains
  rendered so their true form is visible, the creation date, a continue action,
  and a report action.
- **FR-030**: Anyone MUST be able to report a link without an account —
  including links that no longer resolve; reports MUST be limited per visitor
  (identified by network address, as in FR-010) and queued for the operator.
  Reports are deliberately not deduplicated per visitor: deduplication would
  require storing visitor identifiers; the rate limit and operator review
  bound abuse.
- **FR-031**: A link accumulating 5 or more reports MUST stop resolving pending
  review.
- **FR-032**: The operator MUST have a minimal, documented way to review reports
  and permanently disable links and accounts — a full administrative interface is
  explicitly not required. Dismissing a suspension returns the link to
  resolving within the SC-011 propagation bound; operator disabling of links
  and accounts is permanent.

#### Private analytics

- **FR-033**: A link's owner MUST be able to see its clicks over 7-day and 30-day
  windows; the dashboard's click count reflects the link's lifetime total. Click
  aggregates (daily counts with their source and country breakdowns) MUST be
  retained indefinitely — they contain no personal data. A link with no clicks
  MUST show zeroed windows and breakdowns, not an error.
- **FR-034**: Analytics MUST include breakdowns by traffic source and by
  country. A traffic source is the referring site's registrable domain as
  provided by the visitor's browser; absent or unusable referrer information
  groups the click as "direct". Clicks whose country cannot be derived are
  grouped as "unknown".
- **FR-035**: Counting MUST work without cookies, fingerprinting, or any
  per-visitor identifier; visitor addresses MUST be used only during the
  handling of that click's request to derive a country, and never stored.
- **FR-036**: Clicks from known automated crawlers MUST be excluded from counts.
  Exclusion is by a maintained list of known crawler signatures, updatable
  without changing any other behavior.
- **FR-037**: Fresh clicks MUST appear in the owner's analytics within one
  minute.
- **FR-038**: Recording a click MUST never delay that click's redirect. Click
  counting is durable in normal operation — including deploys and graceful
  shutdowns, which drain pending clicks — while an abnormal crash MAY lose at
  most the last 10 seconds of unrecorded clicks: the accepted trade-off for
  never delaying redirects.

#### Public pages and disclosure

- **FR-039**: The product MUST provide marketing pages (landing, about, privacy)
  that are indexable by search engines; short-link and preview pages MUST be
  excluded from search indexing.
- **FR-040**: The privacy page MUST state in plain language exactly what is and
  is not collected — including at minimum: the transient use of network
  addresses for rate limiting, the indefinite retention of non-personal click
  aggregates, and the retention of disabled-account records needed to enforce
  bans.
- **FR-041**: All surfaces MUST meet WCAG 2.1 AA, including full keyboard
  operation of every core journey.

#### Sessions and anonymous-link boundaries

- **FR-042**: A signed-in creator MUST be able to sign out at any time.
  Sessions MUST expire after 30 days of inactivity and MUST be revocable
  server-side; account deletion and operator disabling revoke all of an
  account's sessions immediately.
- **FR-043**: Anonymous links have no creator-facing management: once created,
  no one can edit, deactivate, or delete them through the product; they
  resolve until their 30-day expiry (safety suspensions and operator actions
  still apply).

### Key Entities

- **Short Link**: the central object — a never-reused slug bound to a destination
  URL, with a status (active, expired, deactivated, deleted, disabled-pending-
  review, permanently disabled), a creation date, an optional expiry date, and an
  owner (a creator account, or no owner for anonymous links).
- **Creator Account**: an identity established through Google or GitHub sign-in,
  keyed by verified email so both providers reach the same account; owns links;
  holds only the personal data needed to operate the dashboard; can be deleted
  with its data removed.
- **Click Aggregate**: counts of clicks per link over time windows, broken down
  by traffic source and country; contains no per-visitor identifier of any kind
  and is retained indefinitely.
- **Report**: an accountless complaint about a short link, queued for the
  operator; accumulating reports can suspend a link pending review.
- **Reputation Check**: the recorded outcome of screening a destination against
  the malicious-URL source (passed, flagged, or deferred during an outage and
  pending re-check).
- **Operator**: the person who reviews reports through a minimal documented
  process and can permanently disable links and accounts.

### Out of Scope

Custom slugs, custom domains, developer API, link-in-bio pages, QR codes, teams,
bulk import, monetization, and any form of visitor tracking.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A first-time visitor goes from landing on the site to a copied
  short link in under 10 seconds, measured from the landing page request to
  the moment the copy action completes.
- **SC-002**: Redirects of frequently used links complete within 50ms at the 95th
  percentile and 120ms at the 99th; rarely used links complete within 250ms at
  the 99th percentile. "Frequently used" means links in a hot working set
  accessed repeatedly within the measurement period; "rarely used" means links
  receiving their first access in the period; both are measured at the service
  boundary under the SC-003 load.
- **SC-003**: The system sustains 100 redirects per second without degrading the
  targets in SC-002.
- **SC-004**: Redirects meet 99.9% availability; the dashboard meets 99.5% —
  each measured over a calendar month by monitoring external to the system
  itself.
- **SC-005**: Marketing pages (landing, about, privacy) are indexable by search
  engines, score at least 95 in all Lighthouse categories, and reach largest
  contentful paint under 1.5 seconds on a simulated 4G connection, using
  Lighthouse's default mobile emulation profile.
- **SC-006**: Short-link and preview pages are excluded from search indexing.
- **SC-007**: All surfaces meet WCAG 2.1 AA, and every core journey is fully
  operable by keyboard alone.
- **SC-008**: The privacy page states exactly what is and is not collected, in
  plain language.
- **SC-009**: Zero confirmed malicious links survive longer than 24 hours after
  being reported; the clock starts at the first report against the link, and
  "confirmed" means the operator or the reputation source has confirmed
  maliciousness.
- **SC-010**: A fresh click is visible in its owner's analytics within one
  minute of occurring.
- **SC-011**: A deactivated link stops resolving within 10 seconds of
  deactivation.
- **SC-012**: Automated test coverage of the core behavior modules stays at or
  above 80%, enforced as a merge gate.

## Assumptions

- **Slug scheme is uniform**: anonymous and signed-in links use the same slug
  generation scheme (8 characters or fewer, look-alike-free alphabet, never
  colliding with platform pages). The exact alphabet is a design-phase decision.
- **English-only surfaces**: all pages and messages are English-only in this
  feature; localization is out of scope.
- **Per-visitor reporting limit is policy**: the number of reports one visitor
  may submit in a period remains an operator-tunable policy value to be fixed
  during planning; the spec constrains its behavior (a clear message when the
  limit is reached), not its number. The anonymous creation limit and the
  report-suspension threshold were fixed by clarification (FR-010, FR-031).
- **Flagged on re-check**: a link that fails the post-outage re-check stops
  resolving pending review through the same suspension state used for
  report-threshold suspension (FR-028, FR-031).
- **Preview of non-resolving links**: the "+" preview of an expired,
  deactivated, deleted, or disabled link shows that status and does not reveal
  the destination, since revealing suspended destinations would undermine the
  safety purpose of suspension.
- **Country accuracy is best-effort**: country derivation uses a periodically
  updated geolocation dataset; its accuracy limits are accepted and no
  per-click correction is attempted.
- **Account deletion tombstones**: deleting an account removes personal data but
  retains the minimum non-personal record needed to honor "slugs are never
  reissued" (FR-007).
- **Signed-in creation limits**: no per-creator creation limit is specified and
  none is added; abuse by signed-in creators is handled through the trust and
  safety mechanisms (reports, operator disable).
- **Anonymous link analytics**: clicks on anonymous links have no viewing
  surface (there is no owner); the privacy guarantees of FR-035 apply to every
  click regardless.
