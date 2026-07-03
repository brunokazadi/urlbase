<!--
Sync Impact Report
==================
Version change: [unfilled template] → 2.0.0
  (Initial concrete adoption. Version 2.0.0 supplied explicitly by user input;
  treated as the ratified baseline rather than deriving 1.0.0.)

Modified principles: n/a — initial adoption; all template placeholders replaced.

Added sections:
  - Core Principles (I. Spec-Driven Development, II. Simplicity First,
    III. Test-First Quality, IV. Clean Architecture / Explicit Boundaries,
    V. Idiomatic Consistent Code, VI. Measured Quality Budgets)
  - Quality Gates
  - Governance (amendment procedure, semantic versioning, default decision rules)

Removed sections:
  - Template placeholder slots [SECTION_2_NAME] and [SECTION_3_NAME]
    (consolidated into the single Quality Gates section; the constitution
    defines 6 principles vs. the template's 5 slots)

Templates:
  - ✅ .specify/templates/plan-template.md — Constitution Check gate is populated
    per-feature from this file; Complexity Tracking table already supports the
    Principle II justification requirement. No changes needed.
  - ✅ .specify/templates/spec-template.md — Success Criteria (mandatory) section
    hosts the measurable coverage/performance/accessibility/security/privacy
    budgets required by Principles III and VI. No changes needed.
  - ✅ .specify/templates/tasks-template.md — UPDATED: test tasks changed from
    "OPTIONAL - only if requested" to mandatory for behavior-affecting work,
    per Principle III (Test-First Quality, NON-NEGOTIABLE).
  - ✅ .specify/templates/checklist-template.md — generic scaffold populated per
    feature at generation time. No changes needed.
  - ⚠ .specify/templates/commands/*.md — directory does not exist in this
    project; command guidance lives in .claude/skills/. Nothing to update.

Follow-up TODOs: none.
-->

# URLBase Constitution

## Core Principles

### I. Spec-Driven Development (NON-NEGOTIABLE)

The specification is the source of truth for behavior; the plan is the source of
truth for design. Code and artifacts MUST NOT silently diverge: when they
conflict, either the code is corrected or the artifact is formally amended.
Every requirement and edge case in a spec MUST be traceable to at least one
task and one automated test. Features reach implementation only through the
full gate sequence (specify → clarify → plan → tasks → analyze → implement).

*Rationale: In an AI-agent-driven workflow, the artifacts are the only durable
record of intent. Untracked divergence turns them into fiction and removes the
basis for review.*

### II. Simplicity First

Choose the simplest design that satisfies current requirements. Speculative
abstraction is prohibited: no interface with a single implementation, no layer
without a second consumer, no configuration for hypothetical futures. Every
dependency MUST be justified by a concrete requirement; prefer the standard
library and boring, proven technology. Complexity is permitted only when a
requirement demands it, and the justification MUST be recorded in the plan or
an ADR.

*Rationale: Complexity is the dominant long-term cost of software. It is
cheaper to add structure when needed than to carry unused structure forever.*

### III. Test-First Quality (NON-NEGOTIABLE)

Behavior and its tests are inseparable: no change that adds or alters behavior
merges without tests in the same change, and no task is complete until its
tests pass. Core flows MUST maintain the coverage threshold defined in the
active spec, enforced in CI. Follow the test pyramid: unit tests for domain
logic, integration tests at storage and external-service boundaries, few
end-to-end tests for critical journeys. Tests MUST be deterministic and MUST
NOT call live third-party services. Every bug fix begins with a failing
regression test.

*Rationale: Tests are the executable form of the specification and the only
scalable review mechanism for generated code.*

### IV. Clean Architecture, Explicit Boundaries

Dependencies point inward: domain logic MUST NOT import web frameworks,
database drivers, or third-party service clients, and MUST be testable without
a running server. External systems are integrated behind interfaces owned by
the consuming module, with test fakes provided. Modules interact only through
their public interfaces — never through another module's storage or internals.
Components with materially stricter latency or availability obligations MUST be
isolated as separate deployables so they form independent failure domains.
Every non-obvious architectural decision MUST be recorded as an ADR (context,
options, decision, consequences).

*Rationale: Boundaries are what keep change local. Isolation enforced by the
runtime outlives isolation enforced by convention.*

### V. Idiomatic, Consistent Code

Code MUST pass the project's formatters and linters with zero warnings; style
is settled by tooling, not review debate. Code is written for the next reader:
intention-revealing names, small cohesive units, comments that explain why.
Dead code, commented-out code, and TODOs without linked issues do not merge.

**Go:** Errors are values — every error is handled or returned wrapped with
context; none are discarded. No panics in request-handling paths. All I/O and
request-scoped work accepts and propagates `context.Context`. Interfaces are
small and defined by the consumer. Concurrency requires clear ownership:
every goroutine has a defined lifecycle and shutdown path.

**TypeScript:** Strict compiler mode always; `any` is prohibited — use
`unknown` with narrowing. Exported boundaries carry explicit types. Model
alternatives as discriminated unions with exhaustive handling. Prefer
immutable data and pure functions; every promise is awaited or explicitly
handled.

*Rationale: Consistency is a maintainability feature. Idiomatic code is what
future maintainers — human or agent — can safely extend.*

### VI. Measured Quality Budgets

Performance, accessibility, security, and privacy targets defined in the
active spec are acceptance criteria, not aspirations: they MUST be measured,
and a change that regresses a budget does not merge. Claims about performance
MUST rest on instrumentation or benchmarks, never assumption. Every failure
mode defined in a spec MUST be observable in structured logs or metrics, and
user-facing failures MUST surface as specific, actionable messages — silent
failure is a defect.

*Rationale: Unmeasured quality attributes decay invisibly. Budgets with
enforcement are the only form that survives iteration.*

## Quality Gates

Every merge MUST pass CI: formatting, linting, the full test suite with
coverage thresholds, dependency vulnerability scanning, and the budget checks
defined by the active spec. Every change is reviewed by the human maintainer
before merge; agent-generated code receives no exemption — the maintainer owns
every merged line. Agents MUST work in small, reviewable increments, MUST NOT
mark tasks complete without passing tests, and MUST flag ambiguities or
artifact conflicts rather than resolving them silently.

## Governance

This constitution supersedes all other practices. The `/speckit.analyze`
command MUST treat violations of NON-NEGOTIABLE principles as critical
findings that block implementation.

Amendments are proposed as pull requests to this file with rationale and an
impact assessment, and take effect on maintainer approval. Versioning is
semantic: MAJOR for principle removals or redefinitions, MINOR for new or
materially expanded principles, PATCH for clarifications. Where this document
is silent, decisions default to: simpler over cleverer, measured over assumed,
explicit over implicit, reversible over irreversible.

**Version**: 2.0.0 | **Ratified**: 2026-07-02 | **Last Amended**: 2026-07-02
