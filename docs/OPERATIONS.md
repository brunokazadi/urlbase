# OPERATIONS — URLBase operator runbook

The operator path is deliberately minimal (FR-032): a CLI and this runbook, no
admin UI. All actions go through `opsctl`, which authenticates with the
`URLBASE_OPS_TOKEN` bearer token against apid's private `/ops/*` routes.

## Setup

```sh
export URLBASE_OPS_TOKEN="<the shared operator token>"
export URLBASE_APID_ORIGIN="https://api.your-urlbase.example"
```

## Reviewing the report queue

```sh
opsctl reports list
```

Lists queued reports oldest-first with the slug, reason, and age. A link with
5+ reports is auto-suspended (FR-031) and no longer resolves; it appears in
the queue as a report against that slug.

## Resolving a reported link

1. Inspect the destination by visiting `https://your-urlbase.example/<slug>+`
   (the preview page — no redirect, no script).
2. If the link is safe, dismiss the reports and clear the suspension:
   ```sh
   opsctl report dismiss <id>
   opsctl link clear <slug>
   ```
   The link resumes resolving within the SC-011 bound (10 seconds).
3. If the link is malicious, permanently disable it:
   ```sh
   opsctl link disable <slug>
   ```
   Disabling is permanent: the slug never resolves again and is never
   reissued. Disabling also marks the link's queued reports as actioned.

## Disabling an account

When a creator is the source of repeated malicious links:

```sh
opsctl account disable <id>
```

This permanently disables every link the account owns, revokes all the
account's sessions immediately, and prevents re-registration (the disabled
account row is retained so the ban holds). The operator should record the
reason in their local incident log; the server logs the action with the
operator token identity.

## Response expectation (SC-009)

Zero confirmed malicious links survive longer than 24 hours after being
reported. The clock starts at the first report against the link. "Confirmed"
means the operator or the reputation source has confirmed maliciousness.
Software delivers auto-suspension at the 5-report threshold and this runbook's
disable path; the 24-hour bound is an operator process commitment, not a
machine-enforced one.

## Disable reversal policy

`link disable` and `account disable` are one-way. Reversal is deliberately
not a command — it would require a manual, documented database operation
reviewed by the operator, keeping the destructive path auditable. If a link
was disabled in error, restore the destination from the pre-deletion backup
and create a new link (the retired slug is never reused).

## Screening outage

When the Safe Browsing source is unavailable (FR-027):

- Anonymous creation is refused with `503 screening_unavailable`.
- Signed-in creation proceeds with `screening_status = pending_recheck`.
- The re-check worker (`apid`) re-screens pending links hourly once the
  source recovers; a flagged link is auto-suspended (FR-028).

Check the `/metrics` endpoint for `urlbase_resolve_errors_total` and the
re-check queue depth during an outage.
