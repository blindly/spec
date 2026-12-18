---
covers: [internal/web/render.go, internal/agent/catalog.go, internal/agent/output.go, internal/agent/run.go, internal/repo/agent.go, internal/cmdspec/apply_test.go, internal/cmdspec/archive.go, internal/repo/repo.go, internal/cmdspec/new.go, internal/cmdspec/accept.go, internal/cmdspec/apply.go, internal/cmdcheck/validate.go, internal/cmdreport/roadmap.go, internal/cmdreport/report.go, internal/cmdhelp/completion.go, internal/config/config.go, internal/git/drift.go, internal/cmddoc/help.go, internal/cmdspec/inbox.go, internal/repo/metadata.go, main.go, internal/repo/store.go, internal/spec/spec.go, internal/spec/store.go, internal/cmdreview/system.go, internal/cmdhelp/task_test.go, internal/cmdspec/task_test.go, internal/cmdweb/task_test.go, task_test.go, internal/repo/templates.go, skills/payload.go, internal/cmdweb/web.go, README.md, AGENTS.md, skills/spec/SKILL.md]
created: 2026-12-02
depends_on: ADR-005
id: FEAT-055
status: implemented
title: Executable task work items
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Executable task work items

## Summary

Add a first-class `task` object type for transient executable work —
bug fixes, investigations, refactors, migrations, and chores — without
pretending those items are durable feature specifications. Tasks use
`TASK-xxx` ids, live in `specs/tasks/`, carry a problem, plan, explicit
spec impact, and acceptance criteria, and can be reviewed, accepted, and
executed through `spec apply` like approved feature work. Implemented
tasks are execution history, not living system documentation.

## Motivation

Spec currently has no executable object for spec-neutral work. A bug fix
that restores already-specified behavior does not need a new FEAT spec,
but users still need a repository-local way to plan that fix, approve it,
hand it to the configured external agent, and verify the result. Using a
FEAT spec for every defect pollutes living documentation with historical
breakage; using ad-hoc prompts loses review, queue visibility, and a
stable acceptance contract. ADR-005 decides that tasks are work items,
not system specifications. This feature defines the concrete object
model and workflow.

## Requirements

Addresses: REQ-001, REQ-004, REQ-005, REQ-011, REQ-013

- Users can create a task with `spec new task <title>`, receiving a
  `TASK-xxx` id in `specs/tasks/` and a template with sections for the
  problem, execution plan, spec impact, and acceptance criteria.
- `spec validate` enforces the task id prefix, directory, configured
  status, and required sections, while task bodies remain outside
  REQ-to-feature traceability.
- Accepted or proposed tasks can be executed explicitly with
  `spec apply TASK-xxx`; bare `spec apply` includes accepted tasks in the
  confirmed execution scope alongside accepted project and feature specs.
- The task application prompt makes the `Spec Impact` section binding:
  spec-neutral work must not manufacture fake feature documentation,
  while behavior-changing work must create or update the appropriate
  PROJ/FEAT spec in the same change.
- Tasks participate in review and queue workflows (`spec refine`,
  `spec accept`, `spec ps`, board/status output, search, edit, view, and
  completion) as executable work items.
- Implemented tasks are finished history. They do not appear in the
  system view, do not count as requirement coverage, and are not treated
  as living documentation for drift purposes.
- Inbox ideas about bugs, fixes, refactors, investigations, migrations,
  or chores can be promoted to tasks; refinement may suggest `task` as
  the target type.

## Design

### Object model

- Add `task` as a valid creatable type with id prefix `TASK` and directory
  `specs/tasks/` (`specs/archive/tasks/` after archiving). The type is
  fixed at creation like other types.
- The task template is:

  ```markdown
  # <title>

  ## Problem

  TODO: what needs doing and why.

  ## Plan

  1. TODO

  ## Spec Impact

  TODO: state whether this is spec-neutral, or name the PROJ/FEAT specs
  that must be created or updated when behavior changes.

  ## Acceptance Criteria

  - [x] TODO

  ## Outcome

  TODO: record what changed when the task is done.
  ```

- Required sections for validation are `Problem`, `Plan`, `Spec Impact`,
  `Acceptance Criteria`, and `Outcome`. Additional sections such as
  `Evidence` or `Context` are allowed but not required.
- Tasks reuse the configured non-idea statuses. `draft` and `proposed`
  represent planning, `accepted` means human-approved for execution, and
  `implemented` means the work completed. `deprecated`/`rejected` remain
  the configured terminal statuses for abandoned or invalid tasks. No
  task-specific status configuration is introduced.
- Task frontmatter carries `kind:` (`bug`, `refactor`, `migration`,
  `investigation`, or `chore`) to classify the work; `spec done` records
  `completed:`, `commit:`, and optional `result:` metadata for human-run
  completions (FEAT-057).
- Multi-phase feature delivery is modeled by behavioral decomposition, not
  progress statuses. Independently shippable behavior belongs in separate
  feature specs ordered with `depends_on`; implementation-only steps remain
  one feature whose plan, acceptance checklist, or supporting tasks
  coordinate the work. Statuses never mean partial implementation:
  `implemented` means the feature description is true of the current system.
- `depends_on` continues to express dependencies between objects and is
  validated normally. Tasks do not use an `Addresses:` line and never
  satisfy project requirements in `spec trace`.

### Execution semantics

- `spec apply` eligibility becomes accepted/proposed project, feature,
  or task objects. Explicit ids retain the existing confirmation-free
  behavior; bare `spec apply` targets only accepted objects and still
  requires confirmation or `--yes`.
- Applying a task uses a task-specific prompt rather than calling the
  object a feature specification. The prompt instructs the agent to:
  - implement the task's acceptance criteria with focused changes and
    tests where applicable;
  - treat `## Spec Impact` as a reviewed statement of the intended spec
    effect;
  - avoid creating or updating behavior specs for genuinely spec-neutral
    work merely to satisfy coverage;
  - create or update the appropriate PROJ/FEAT spec in the same change
    when the work does alter behavior;
  - leave the task status unchanged if the work cannot be completed, and
    set it to `implemented` only when complete.
- Existing `spec apply` verification, outcome reporting, automatic
  `covers:` recording, and post-apply drift review still apply. A task's
  own `covers:` entries are execution history only; because tasks are not
  system documentation, they are never drift-checked as living specs.
- `spec apply --print` prints task prompts without requiring an agent,
  as it does for feature and project specs.

### Queue and presentation semantics

- `spec ps` treats draft/proposed/accepted tasks as in-flight work.
  Unlike ADRs and imported docs, an accepted task is not settled — it is
  approved work awaiting execution. Implemented or done-status tasks are
  not in flight.
- `spec status` counts tasks as their own type. Requirement coverage and
  `spec trace` remain strictly PROJ→FEAT; tasks neither increase nor
  satisfy requirement coverage.
- The web board shows unimplemented tasks with other work in progress.
  The system view excludes all tasks, including implemented ones.
  Implemented tasks are finished execution records and do not appear as
  active board work; they remain available through search, `spec ls`,
  direct view, and the archive if filed there. Done-status tasks follow
  the board's existing finished-status visibility rules.
- `spec ls`, search, view, and edit treat tasks as first-class objects;
  no separate task-listing command is introduced.
- `spec roadmap` treats unimplemented tasks as active work and omits
  implemented tasks because they are completed execution history rather
  than future or current behavior documentation. Since FEAT-063, active
  tasks are grouped by dependency readiness rather than status in the
  default roadmap.
- Web creation/editing understands the task type and validates its
  required sections against the task template. The type remains fixed in
  the editor.

### Inbox integration

- `spec promote <IDEA-id> task` is valid. `task` joins the set of types
  an idea can be promoted or demoted to, while imported docs remain
  non-promotable.
- Idea refinement prompts and heuristic type suggestions recognize task
  language such as bug, fix, regression, investigate, refactor, migrate,
  upgrade, chore, and cleanup. Behavior-changing proposals should still
  suggest `feature`; decisions should still suggest `adr`.
- Draft/proposed/accepted tasks can be demoted back to the inbox through
  the existing demotion rules. Implemented tasks cannot be demoted: they
  record completed work.

### Archival semantics

- Tasks in done statuses archive like other invalid or abandoned objects.
- `spec archive` accepts implemented tasks without `--force` because
  they are completed execution records, not living documentation. The
  force protection remains unchanged for implemented project and feature
  specs.
- Archived tasks keep their ids and remain searchable history. They do
  not return to active queues unless explicitly unarchived.

### Documentation and project requirements

Implementing this feature updates the project spec in the same change:
REQ-001's type enumeration gains `task`/`TASK`, and any requirement text
that currently equates every typed object with living system documentation
is qualified. README, per-command help, shell completion, generated agent
instructions, and the managed spec skill describe when to use tasks versus
features, including the rule that a behavior-changing task still requires
a PROJ/FEAT update.

## Acceptance Criteria

- [x] `spec new task "Fix validate panic"` creates `specs/tasks/TASK-xxx-…`
      with the required `Problem`, `Plan`, `Spec Impact`,
      `Acceptance Criteria`, and `Outcome` sections; validate accepts a
      well-formed task and rejects wrong prefix/directory/missing sections.
- [x] `spec promote <IDEA-id> task` works, refinement can suggest `task`
      for bug/fix/refactor/investigation ideas, and non-implemented tasks
      can be demoted through the existing inbox flow.
- [x] `spec apply TASK-xxx` accepts accepted/proposed tasks, uses a
      task-specific prompt with the spec-impact rules, requires completion
      plus verification before success, and directs ideas to promotion.
      ADRs and imported docs require `--force` for explicit application.
- [x] Bare `spec apply` includes accepted tasks in the confirmed scope
      alongside accepted project/feature specs, and `--print` handles
      tasks without starting an agent.
- [x] `spec ps` shows accepted tasks as in-flight; implemented tasks do
      not appear there. `spec status` reports tasks as their own type
      without changing REQ coverage numbers.
- [x] The web board shows active tasks; `/system` contains no tasks, even
      implemented ones; implemented tasks do not linger as active board
      columns.
- [x] Tasks do not satisfy or reference REQ coverage in `spec trace` or
      validation, and REQ validation remains feature-only.
- [x] Implemented tasks archive without `--force`; implemented project
      and feature specs retain the existing force protection.
- [x] PROJ-001, README, help, completion, generated agent instructions,
      and the managed spec skill describe the task type and its
      relationship to living specs.
- [x] Tests cover creation/validation, promotion suggestions, apply
      eligibility and prompt content, queue/system presentation,
      archiving, and REQ-trace exclusion.
