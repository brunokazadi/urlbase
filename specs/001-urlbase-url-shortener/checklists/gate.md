# Pre-Implementation Gate Checklist: URLBase — Requirements Quality

**Purpose**: Formal requirements-quality gate ("unit tests for the spec") run before `/speckit-tasks` and `/speckit-analyze` — validates that requirements are complete, clear, consistent, and measurable. It does not test the implementation.
**Created**: 2026-07-03
**Feature**: [spec.md](../spec.md) (plan: [plan.md](../plan.md))
**Status**: All 47 items dispositioned 2026-07-03 — 46 resolved by spec amendment, 1 accepted with rationale (CHK044).

## Requirement Completeness

- [x] CHK001 Are post-creation abilities for anonymous creators (none: no manage/delete) stated as a requirement rather than only as an assumption? [Completeness, Spec §Assumptions] — resolved: promoted to new FR-043.
- [x] CHK002 Are requirements defined for the case where BOTH sign-in providers are unavailable, beyond the single-provider outage of FR-018? [Gap, Spec §FR-018] — resolved: FR-018 now covers the both-down case (plain statement + retry later).
- [x] CHK003 Are owner-facing requirements defined for a link that gets suspended or operator-disabled (does the owner see the state, its reason, or an appeal path on the dashboard)? [Gap, Spec §FR-031/§FR-032] — resolved: FR-021 now requires visible status + contact path, no review detail.
- [x] CHK004 Are requirements defined for the outcome of an operator dismissing reports — does a suspended link resume resolving, and within what propagation bound? [Gap, Spec §FR-032] — resolved: FR-032 now states dismissal restores resolution within the SC-011 bound; disabling is permanent.
- [x] CHK005 Is duplicate reporting of the same link by the same visitor addressed (counts once vs. accumulates toward the 5-report threshold)? [Gap, Spec §FR-030/§FR-031] — resolved: FR-030 states reports are deliberately not deduplicated (dedup would need visitor identifiers); rate limit + operator review bound abuse. **Judgment call — see summary.**
- [x] CHK006 Is the "contact path" for refused destinations specified (its form, and any response expectation)? [Completeness, Spec §FR-026] — resolved: FR-026 now requires a clearly identified way to contact the operator to dispute; no response-time promise added (deliberate).
- [x] CHK007 Are dashboard search semantics specified — searched fields (destination, slug) and match behavior? [Completeness, Spec §FR-022] — resolved: FR-022 names destination + slug as searched fields.
- [x] CHK008 Are dashboard requirements defined for large link collections (ordering, pagination/scrolling expectations)? [Gap, Spec §FR-021] — resolved: FR-021 orders newest-first; FR-022 names search as the scaling mechanism; pagination left to design.
- [x] CHK009 Are session requirements specified at spec level (sign-out, session lifetime/idle expiry), or intentionally delegated to the plan? [Gap] — resolved: new FR-042 (sign-out, 30-day inactivity expiry, server-side revocation).
- [x] CHK010 Are language/localization expectations stated for all "plain language" and "human-readable" surfaces (single language assumed?)? [Gap] — resolved: new assumption "English-only surfaces".
- [x] CHK011 Are owner-notification requirements defined when a fail-open link is flagged by the post-recovery re-check and stops resolving? [Gap, Spec §FR-028] — resolved: FR-028 cross-references dashboard visibility (FR-021); FR-021 states no out-of-band notification exists.

## Requirement Clarity

- [x] CHK012 Is "no perceptible delay" (FR-012) explicitly tied to the SC-002 latency budgets so it has one authoritative definition? [Clarity, Spec §FR-012/§SC-002] — resolved: FR-012 now says "(bounded by SC-002)".
- [x] CHK013 Is the "look-alike characters" exclusion enumerated (which characters), or delegated with acceptance criteria a reviewer can check? [Clarity, Spec §FR-004] — resolved: FR-004 names the minimum excluded set (0/o, 1/l/i); full alphabet stays a design decision (plan R1).
- [x] CHK014 Is "known automated crawlers" given a maintainable inclusion criterion (list ownership, update expectations)? [Clarity, Spec §FR-036] — resolved: FR-036 requires a maintained signature list updatable in isolation.
- [x] CHK015 Is "per visitor" identification for rate limiting defined at requirement level (is a network-address proxy acceptable, and is that disclosed)? [Ambiguity, Spec §FR-010/§FR-030] — resolved: FR-010 defines network-address identification, privacy-page disclosure, shared-address limitation.
- [x] CHK016 Is "traffic source" defined — what constitutes a distinct source and at what granularity (domain, page, campaign)? [Clarity, Spec §FR-034] — resolved: FR-034 defines source = referring site's registrable domain; absent/unusable → "direct".
- [x] CHK017 Is "momentarily" for visitor-address use bounded to a verifiable scope (within request handling only)? [Clarity, Spec §FR-035] — resolved: FR-035 now says "only during the handling of that click's request".
- [x] CHK018 Is "correct 'gone' semantics" (FR-013) pinned to specific observable behavior per state, or left to interpretation? [Ambiguity, Spec §FR-013] — resolved: FR-013 pins not-found (never-existed, deactivated) vs. permanently-gone (expired, deleted).
- [x] CHK019 Is an "action" in the three-action journey (paste, submit, copy) defined precisely enough to count objectively? [Clarity, Spec §FR-011] — resolved: FR-011 defines an action as a single discrete user input.
- [x] CHK020 Is the anonymous-expiry statement's required content specified (must it name the date, the 30-day term, or both)? [Clarity, Spec §FR-008] — resolved: FR-008 requires naming the concrete expiry date.

## Requirement Consistency

- [x] CHK021 Do the four distinct gone pages (FR-013) reconcile with the additional suspended/disabled non-resolving states introduced by FR-031/FR-032 (which page do those show)? [Conflict, Spec §FR-013/§FR-031/§FR-032] — resolved: FR-013 adds the fifth "unavailable" page (destination and review detail withheld). **Was plan-only; now spec-level.**
- [x] CHK022 Does the no-cookies/no-script guarantee stated for redirects (FR-012) also govern preview pages and gone pages, where the spec is silent? [Consistency, Spec §FR-012/§FR-029] — resolved: FR-012 extends the guarantee to preview and status pages (matches redirectd contract).
- [x] CHK023 Is one expiry instant consistently required across creation input, dashboard display, redirect-time evaluation, and the expired page? [Consistency, Spec §FR-009/§FR-014/§Assumptions] — resolved: end-of-day-UTC instant promoted from Assumptions into FR-009 as the single governing value.
- [x] CHK024 Are FR-023 ("within seconds") and SC-011 ("within 10 seconds") explicitly linked so deactivation propagation has a single authoritative bound? [Consistency, Spec §FR-023/§SC-011] — resolved: FR-023 cites SC-011 as authoritative; redundant assumption removed.
- [x] CHK025 Do FR-007 (slugs never reissued) and FR-008 (anonymous 30-day expiry) state together that expired anonymous slugs are retired, not reclaimed? [Consistency, Spec §FR-007/§FR-008] — resolved: FR-007 now names the 30-day anonymous expiry explicitly.
- [x] CHK026 Does the privacy page requirement (FR-040) enumerate everything the rest of the spec/clarifications imply is collected? [Consistency, Spec §FR-040/§FR-035/§Clarifications] — resolved: FR-040 enumerates transient rate-limit addresses, indefinite aggregates, ban-enforcement records.
- [x] CHK027 Are the two "limited per visitor" mechanisms (creation FR-010, reports FR-030) required to use consistent visitor identification and messaging? [Consistency, Spec §FR-010/§FR-030] — resolved: FR-030 references FR-010's identification method.
- [x] CHK028 Does FR-033's lifetime click count reconcile with the 7/30-day windows in the same requirement? [Consistency, Spec §FR-033/§FR-021] — resolved: already distinguished by the retention clarification; zero-state sentence added for completeness.

## Acceptance Criteria Quality

- [x] CHK029 Are SC-002's percentile targets accompanied by measurement conditions — load level, cache state ("frequently used" definition), and measurement point? [Measurability, Spec §SC-002/§SC-003] — resolved: SC-002 defines hot working set vs. first-access, measured at service boundary under SC-003 load.
- [x] CHK030 Is SC-004 availability given an observation window and measurement method? [Measurability, Spec §SC-004] — resolved: calendar-month window, external monitoring. Tool choice remains plan Gap #2.
- [x] CHK031 Are SC-001's start and stop boundaries defined? [Measurability, Spec §SC-001] — resolved: landing page request → copy action completes.
- [x] CHK032 Does SC-009 define "confirmed malicious" and when the 24-hour clock starts? [Ambiguity, Spec §SC-009] — resolved: clock starts at first report; confirmation by operator or reputation source. **Judgment call — see summary.**
- [x] CHK033 Are SC-005's Lighthouse/LCP conditions pinned (device class, throttling profile, page set)? [Measurability, Spec §SC-005] — resolved: default Lighthouse mobile emulation profile named; page set already enumerated.
- [x] CHK034 Is the CI coverage threshold the constitution requires ("defined in the active spec") actually recorded in the spec rather than only in the plan? [Gap, Constitution §III] — resolved: new SC-012 (80%, merge gate) — constitution-compliance fix.
- [x] CHK035 Can "obvious next step" and "non-accusatory explanation" be objectively reviewed? [Measurability, Spec §FR-016/§FR-026] — resolved: FR-016 = clearly labeled create action; FR-026 = names the failed check without asserting intent.

## Scenario & Edge Case Coverage

- [x] CHK036 Are concurrent-edit requirements scoped beyond same-account two-session edits — e.g., an edit racing a delete, or racing suspension? [Coverage, Spec §FR-025] — resolved: FR-025 adds delete-is-terminal and safety-overrides-owner rules.
- [x] CHK037 Is indirect self-reference addressed (a destination that redirects onward to URLBase)? [Edge Case, Spec §FR-003] — resolved: FR-003 explicitly scopes to the submitted destination; chains not followed (documented limitation).
- [x] CHK038 Are internationalized/unicode destination URLs addressed at creation? [Edge Case, Spec §FR-001/§FR-029] — resolved: FR-001 admits IDN destinations validated in normalized form.
- [x] CHK039 Is behavior specified when a click's country cannot be derived? [Edge Case, Spec §FR-034] — resolved: FR-034 groups them as "unknown".
- [x] CHK040 Are zero-state analytics requirements defined? [Edge Case, Spec §FR-033] — resolved: FR-033 requires zeroed windows/breakdowns, not an error.
- [x] CHK041 Are requirements defined for reports filed against already-gone links? [Edge Case, Spec §FR-030] — resolved: FR-030 accepts reports on links that no longer resolve.
- [x] CHK042 Does any requirement state the acceptable click-loss tolerance, given FR-038 forbids delaying redirects and the plan's pipeline accepts bounded loss on crash? [Conflict, Spec §FR-038 vs Plan ADR-005] — resolved: FR-038 grants explicit tolerance — durable in normal operation (drain on shutdown), ≤ 10 seconds of clicks lost on abnormal crash. **Judgment call — see summary.**
- [x] CHK043 Is fairness under shared network addresses (NAT/campus) considered for the 5-per-hour anonymous limit? [Edge Case, Spec §FR-010] — resolved: FR-010 names shared-address limit sharing as an accepted limitation.

## Dependencies & Assumptions

- [x] CHK044 Are all Assumptions either promoted to requirements, validated, or explicitly accepted as provisional by the maintainer? [Assumption, Spec §Assumptions] — **accepted**: three assumptions promoted (anonymous-unmanaged → FR-043, expiry moment → FR-009, "within seconds" → FR-023/SC-011) and two added (English-only, geo accuracy); the remaining seven stand as consciously accepted maintainer positions.
- [x] CHK045 Is the unverified-provider-email case reflected as a spec-level requirement? [Gap, Spec §FR-015/§FR-019, Plan §R14] — resolved: FR-019 refuses unverified emails with plain-language explanation.
- [x] CHK046 Is the reputation-source dependency's failure taxonomy complete at requirement level? [Dependency, Spec §FR-027] — resolved: FR-027 defines "unavailable" = timeout, error, or quota exhaustion.
- [x] CHK047 Is the GeoIP data dependency acknowledged anywhere requirements-adjacent? [Dependency, Gap, Spec §FR-034] — resolved: new assumption "Country accuracy is best-effort".

## Notes

- Gate complete: 47/47 dispositioned. Spec amended same day (FR-001–FR-043,
  SC-001–SC-012, Assumptions); plan traceability table extended for FR-042,
  FR-043, SC-012.
- Judgment calls encoded in the spec that the maintainer may veto: CHK005
  (no report dedup — a patient single visitor can reach the threshold; operator
  review is the remedy), CHK021 (fifth "unavailable" page), CHK032 (SC-009
  clock at first report), CHK042 (≤ 10s crash-loss tolerance for clicks),
  FR-042's 30-day session expiry (promoted from plan R13).
