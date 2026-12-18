---
created: 2026-12-14
id: ADR-007
status: accepted
title: Split commands.go only where families are package-clean
type: adr
---

# Split commands.go only where families are package-clean

## Context

FEAT-111 reorganizes the Go source into cohesive `internal/` packages. The
first phases (core spec/store, config, git, skills, agent, web) moved code
whose dependencies already lived in packages or could be supplied through
narrow hooks (secret loader, fact/reminder/role providers, git runners). Those
moves were mechanical and behavior-preserving.

Phase 6 is different: split the 2,380-line `commands.go` by command family
into `internal/cli`, migrating the ~64 specs that cover it. Two contrasting
results came out of piloting this:

- **Package-clean families move without friction.** The read-only reporting
  family (`list`/`ls`, `search`, `export`, `trace`) and the queue family
  (`ps`) depend only on `Store`, `Config`, packaged journal entries, and
  writers. They moved to `internal/cli/` with a thin root wrapper that calls
  `mustStore()` and passes the resolved `Store`/`Config`/writers in. Command
  signatures, the `commands` table, and CLI behavior were unchanged, and the
  moves needed only type aliases in `jsonout.go` for tests.
- **Orchestration-heavy families do not.** `status` alone reaches seven
  root-only helpers (`roleFor`, `gitStatusLines`, `writerIsTerminal`,
  `colorGitState`, `specHooksSummary`, `statusSkillTargetProblems`,
  `findCycle`) plus the skill-resolution stack. `apply`, `review`,
  `acceptance`, `validate`, `new`/`bootstrap`, and `commit`/`push`/`release`
  compose `Store`/`Config`/git/agent/skill-hook flows in the same way. Moving
  any of them would require building facades back over most of the root
  command layer — introducing the very indirection FEAT-111's non-goals
  forbid — in exchange for zero behavior change across dozens of specs.

The motivating tension: a structural cleanup is worth doing only while it
reduces coupling at low risk. Past the point where a move needs facades to
relocate already-entangled command code, it adds surface, churns specs, and
provides no behavioral benefit.

Alternatives considered:

- **Finish the full split anyway.** Treat every family equally and move all
  of `commands.go`. This satisfies the letter of "split commands.go" but
  produces `internal/cli` files that are still orchestration over the same
  root helpers, reached through new facades — more layers, same coupling, and
  ~60 spec edits with no behavior change.
- **Leave `commands.go` untouched and stop at web.** Simplest, but discards
  the clean wins already demonstrated by the reporting and queue families and
  leaves genuinely package-clean code in the monolithic file.
- **Move to `internal/cli` only the families whose dependencies are already
  packages, keep the rest in root.** Preserves the low-risk structural win
  where it is real and avoids facades where it is not.

## Decision

Split `commands.go` into `internal/cli` one command family at a time, and
only where the family already depends on importable packages
(`Store`/`Config`/git/agent) rather than on root-only orchestration helpers.
Each moved command takes its dependencies (a resolved `Store`, `Config`,
writers, and any packaged data) as arguments and never discovers the root
itself; the root command package keeps the `commands` table and thin wrappers
that acquire the `Store` first.

Families that compose many root-only helpers — `status`, `apply`, `review`,
`acceptance`, `validate`, `new`/`bootstrap`, `commit`/`push`/`release` —
**stay in the root command package**. Their internal text may still be
reorganized within root, but they are not forced into `internal/cli` behind
facades.

Phase 6 is therefore pilot-complete: the reporting and queue families are
moved, and the remaining families are a deliberate stop rather than an
unfinished migration. If a later change makes a blocked family package-clean
on its own (e.g. its helpers move to packages for independent reasons), it can
be moved then under the same rule.

## Consequences

- `internal/cli` gains the genuinely reusable, low-coupling command logic
  (`list`/`search`/`export`/`trace`, `ps`) with unchanged behavior and only
  thin root wrappers.
- `commands.go` remains larger than a "fully split" version would be, but it
  no longer mixes the package-clean reporting code into the orchestration
  monolith, and no facade layer is introduced to chase symmetry.
- FEAT-111's acceptance criterion "`commands.go` is split by command family"
  is interpreted as "split where cohesive and package-clean," not "every
  family relocated." The remaining families are orchestration that belongs in
  the command layer, consistent with how `commit.go`-style flows were already
  scoped during the earlier phases.
- The ~60 orchestration-heavy specs are not churned for a no-behavior-change
  move; their coverage stays accurate where it is.
- Future contributors have a clear test for a candidate move: does the family
  already depend on packages rather than root helper functions? If yes, move
  it; if no, leave it in root.

## Follow-up (TASK-039, 2026-12-18)

The pilot above records the original dependency boundary. TASK-039
removed the remaining root-only dependencies by moving shared policy and
orchestration into importable packages together. Command families can now
move without a facade back into the executable. The requirement that a move
not introduce a root facade still applies; the earlier decision to leave
orchestration in the root no longer describes the implemented layout. See
FEAT-111 for the current package map.
