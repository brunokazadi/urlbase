# Contract: opsctl CLI (operator review path)

Minimal by design (FR-032): no admin UI. Authenticated by an operator token
supplied via environment (`URLBASE_OPS_TOKEN`), talking to apid's private
operator routes (not exposed publicly). Full usage documented in
`docs/OPERATIONS.md`, including the ≤ 24h takedown expectation (SC-009).

## Commands

```text
opsctl reports list [--status queued]      # queued reports, oldest first:
                                           # report id, slug, reason, age, link report_count

opsctl link show <slug>                    # status, effective status, screening_status,
                                           # created_at, expires_at, report history, owner (id only)

opsctl link disable <slug> --reason "..."  # → status=disabled (permanent), cache invalidated,
                                           # relevant reports → actioned

opsctl link clear <slug>                   # suspended → active (reports dismissed),
                                           # cache invalidated

opsctl account disable <email|id> --reason "..."
                                           # account status=disabled, all sessions revoked,
                                           # all owned links → disabled

opsctl report dismiss <report-id>          # single report → dismissed
```

## Behavior

- Every command prints what changed and exits non-zero on failure with a
  specific message (no silent failures — Constitution VI).
- `link disable` and `account disable` are permanent (spec: operator can
  *permanently* disable); reversal is deliberately not a command — it would
  be a manual, documented database operation, keeping the destructive path
  one-way and auditable.
- All mutations are logged server-side (structured, with reason) — the audit
  trail for SC-009 verification.
