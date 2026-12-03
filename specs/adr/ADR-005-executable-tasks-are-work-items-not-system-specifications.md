---
created: 2026-12-02
id: ADR-005
status: accepted
title: Executable tasks are work items, not system specifications
type: adr
---

# Executable tasks are work items, not system specifications

## Context

The type system intentionally has no bug type. A bug is not normally a
new piece of desired system behavior: either the code violates behavior a
spec already describes, the spec itself is wrong or incomplete, or the bug
reveals a missing requirement that belongs in the project and feature
specs. Using feature specs to record every defect would fill the living
documentation with historical breakage rather than durable descriptions
of how the system works.

That rule protects the meaning of PROJ and FEAT specs, but it leaves a
workflow gap. Users often need to plan and execute spec-neutral work —
bug fixes, investigations, refactors, migrations, and chores — through the
same approval and external-agent pipeline as feature work. Today the only
agent-executable objects are project and feature specs. An ad-hoc prompt
can execute the work, but it is not captured in the repo, does not pass
through `spec accept`, does not appear in the work queue, and has no
standard acceptance criteria or verification contract.

Alternatives considered:

- **Use feature specs for bugs.** This makes defects executable, but
  pollutes implemented feature specs with temporary breakage and confusing
  negative behavior ("the system used to crash here"). It blurs the line
  between durable behavior and work history.
- **Use inbox ideas as executable tasks.** Ideas are deliberately untyped
  input and are never applied. Making refined ideas executable would mix
  triage with execution and weaken the promotion decision.
- **Use an external issue tracker.** That is appropriate for some projects,
  but spec is offline-first and already owns acceptance, application,
  verification, and repository-local review. Requiring an external tracker
  fragments the workflow.
- **Call the new object a plan.** A plan is only one section of the work.
  The object being approved and executed is a unit of work, not merely a
  planning document.

## Decision

Introduce a first-class **task** work-item type, with `TASK-xxx` ids,
managed by spec but distinct from living system documentation.

Tasks capture transient executable work: bug fixes, investigations,
refactors, migrations, chores, and other changes that may not themselves
be new system behavior. A task contains the problem or goal, evidence or
context where useful, an execution plan, explicit spec impact, and
acceptance criteria. Tasks can be refined, accepted, listed as in-flight
work, and passed to the configured external agent through `spec apply`.

Tasks are not behavioral specifications:

- They do not own or satisfy project `REQ-xxx` requirements.
- They are not feature coverage in `spec trace`.
- Implemented tasks are execution history, not living documentation, and
  do not belong in the system view of current behavior.
- A completed task must not be treated as a substitute for updating the
  PROJ/FEAT specs when behavior actually changed.

The name is `task`, not `plan`. The object is the executable unit of work;
its `## Plan` section is merely the proposed execution strategy.

Tasks live under `specs/tasks/` because they are repository-reviewed
objects managed by the spec tool. This follows the inbox precedent: the
`specs/` tree contains objects managed by the workflow, not only durable
system specifications. Their type and tooling semantics — not their mere
location — determine whether they are living documentation.

The spec-coverage invariant remains unchanged: if a task changes behavior,
the corresponding project or feature spec must be created or updated in
the same change. Spec-neutral tasks may attest through the existing
conventional-commit or `Spec-Exempt:` mechanisms. Tasks therefore add an
execution and planning layer; they do not bypass spec-driven development.

## Consequences

- Bug fixes, refactors, investigations, migrations, and chores gain a
  repository-local, reviewable, agent-executable representation without
  pretending to be features.
- The existing lifecycle machinery becomes more useful: humans can review
  and accept tasks, `spec ps` can show them as in-flight work, and
  `spec apply` can execute them with the same verification expectations.
- Feature specs remain cleaner because they describe durable behavior
  rather than every defect ever repaired.
- Users must still decide whether work is spec-neutral or behavioral. The
  task's spec-impact section makes that decision explicit and reviewable,
  but tooling cannot prove it in every case.
- Implemented tasks require different presentation semantics from
  implemented features: they are history rather than current system
  documentation. Treating them the same would recreate the noise this
  decision is meant to avoid.
- The type system becomes slightly larger, and commands that previously
  assumed "non-feature record" types must treat executable tasks as a
  distinct category.
