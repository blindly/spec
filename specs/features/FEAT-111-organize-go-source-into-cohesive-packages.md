---
covers: [main.go, internal/cli/report.go, internal/cli/ps.go, internal/repo/repo.go, internal/repo/agent.go, internal/cmdspec/apply.go, internal/cmdspec/flow.go, internal/cmdreport/status.go, internal/cmdcheck/check.go, internal/cmdskill/init.go, internal/cmdweb/web.go, internal/testutil/testutil.go, internal/testutil/temp_linux.go, internal/testutil/repofixture/repo.go, main_test.go, internal/cmdspec/flow_test.go, internal/cmdskill/skill_test.go, skills/payload.go]
created: 2026-12-13
id: FEAT-111
status: implemented
title: Organize Go source into cohesive packages
type: feature
verified: 5e92335627e517fe51684ff4dd0eac41589142e3
---

# Organize Go source into cohesive packages

## Summary

Reorganize the root-level Go source into cohesive internal packages without changing the CLI, its observable behavior, or the module path. Split `commands.go` by command family and retain a small root entry point.

Move spec coverage alongside the code: `covers:` entries name concrete paths, so each phase must preserve the relationship between living specs and the code they describe.

## Motivation

The original flat `package main` mixed unrelated command families in large files, especially `commands.go`. This made code harder to find and forced command tests that change process state to run serially in one test binary.

A mechanical move can also create widespread spec drift. Many specs cover `commands.go` or other root files; splitting or relocating those files without updating coverage would obscure meaningful drift. Compilation and tests help detect regressions, but do not by themselves prove CLI compatibility or coverage accuracy.

The file and spec counts in earlier planning are a snapshot, not a constraint. Inventory the current tree and coverage before implementation.

## Requirements

Addresses: none. This is a structural refactor and does not introduce a new project requirement.

The reorganized source must:

- Preserve existing commands, flags, exit behavior, output contracts, and documented interfaces, including the JSON contract in ADR-006.
- Remain buildable from the repository root with `go build -o spec .`, using the existing module path and no new dependencies.
- Place implementation code in cohesive `internal/` packages, with a root entry point that wires them together.
- Preserve accurate spec coverage for moved and split code throughout the migration.

## Design

### Planning and prior phases

Before moving code, inventory package dependencies, shared test helpers, embedded assets, and affected `covers:` entries. Write and agree on a package map and phase order based on that inventory. Identify dependency direction and resolve potential import cycles before each move; the package names below are candidates, not a mandate to create unnecessary layers:

- `internal/spec`: loading, frontmatter, store, and templates.
- `internal/git`: repository, drift, and Git plumbing.
- `internal/agent`: agent resolution and execution, apply, review, and acceptance.
- `internal/skills`: skill management.
- `internal/web`: HTTP UI, server, and associated assets.
- `internal/cli`: command dispatch and command families.

Split `commands.go` by command family as a distinct phase. Keep each phase small enough to compile and verify independently. The agreed map may combine or adjust candidates where existing dependencies make that more cohesive.

### Pre-move inventory (TASK-024, 2026-12-13 snapshot)

The inventory below grounds the map and phase order. Re-check it at
execution time; it is a snapshot, not a fixed plan.

- **Shared core types are cycle-critical.** `Config` (`config.go`) and
  `Store`/`Spec` (`store.go`) are used by nearly every cluster and must sit in
  a bottom layer with no upward dependencies; `agent` depends on `Config`, and
  the `main.go` `commands` map touches every command. The 586 exported root
  funcs and 152 package-level vars mean visibility decisions are the main
  work, not file moves.
- **Test coupling breaks a naive split.** `setupRepo` is defined in
  `spec_test.go` but called by 55 test files; other shared helpers
  (`writeFile`, `slurp`, `writeGlobalConfig`, `setupWeb`) are similarly
  cross-file. There is no `TestMain`. Extract these into `internal/testutil`
  as phase 0, before moving any code.
- **Four `go:embed` sites pin file placement.** `VERSION` (`skillownership.go`),
  `skills/...` (`templates.go`), `assets/...` (`web.go`), and test data
  (`devin_models_test.go`). Moving those files moves their embed trees or
  requires rewriting the directives; treat skills and web as asset-owning.
- **`commands.go` dominates coverage risk.** 64 of 114 `covers:`-bearing specs
  describe code in `commands.go`, and a per-family split fans one path out to
  many with different mappings per spec. Give the split its own phase(s) with
  per-spec review. Most-referenced files overall: `help.go` (91), `commands.go`
  (64), `main.go` (50), `spec_test.go` (40), `completion.go` (37).

Historical phase order through the initial command pilot (TASK-024):

0. Scaffold `internal/testutil` and repoint shared test helpers; establish a
   green, drift-clean baseline.
1. `internal/spec` core (store, frontmatter, templates + skills embed,
   placeholders, specdiff).
1b. `internal/config` (the `Config` model, loader, agent settings, and
   verify-check parsing/globbing). It sits below the command layer and above
   `internal/spec`; do this as its own phase because Go methods cannot live on
   an aliased type, so `Config` must move as a unit (tracked as TASK-025,
   done: `internal/config/{config,agent,verify}.go`).
2. `internal/git` (drift, commit, push, prepush, worktree plumbing).
   Done: store-independent plumbing (`Out`/`Must`/`Run`, `SplitArgs`,
   push-command parsing, attestation predicates) is in `internal/git/git.go`;
   the drift engine (`drift.go`) is in `internal/git/drift.go` and the
   hook scripts, pre-push/commit-msg checks, and hooks-dir resolution
   (`prepush.go`) are in `internal/git/hooks.go`; the push coverage gate
   and worktree patch helpers are in `internal/git/{coverage,worktree}.go`.
   Each keeps a thin root delegation layer. `commit.go` is command
   orchestration over store/config/agent and moves with those layers.
   Tracked in TASK-024.
3. `internal/skills` (`skill*.go` + embedded skill dirs).
   In progress: the skill diff renderer and LCS engine live in
   `internal/skills/diff.go`; the ownership inventory model, tree hashing,
   install measurement, and path canonicalization live in
   `internal/skills/inventory.go`; and filesystem-only skill/tree helpers
   (file-set read/compare/write, install permissions, directory listing,
   target path resolution) live in `internal/skills/files.go`. Pure agent
   directory maps and user-level target resolution live in
   `internal/skills/agents.go`. SKILL.md description extraction and lint
   inspection live in `internal/skills/inspect.go`. Link-target selection,
   install status classification, and link/copy installation live in
   `internal/skills/install.go`, taking resolution primitives rather than
   the root source struct. The resolved-source record itself lives in
   `internal/skills/source.go`, aliased in root. The install/global/readable
   resolution chains live in `internal/skills/resolve.go` behind a small
   policy/layout hook struct. The tracked-generated-install audit lives in
   `internal/skills/tracked.go`, taking a git runner. The advisory
   cross-repo registry lives in `internal/skills/registry.go`. Root keeps
   embedded `VERSION` and payload lookup, layout/config wiring,
   config-reading target selection, load/save wiring, reconciliation, and
   command composition.
4. `internal/agent` (agent, apply, review, acceptance, preapply).
   In progress: the LLM-output adapters (markdown body and SKILL.md
   extraction, type-suggestion stripping, agent-output diagnostics, and
   case-insensitive doc lookup for README/AGENTS excerpts) live in
   `internal/agent/output.go`. Adapter tables, per-class resolution,
   structured model/effort injection, prompt delivery (argv/stdin/prompt
   file), bounded execution with timeout, and minimal-env/secret-grant
   construction live in `internal/agent/run.go`, with the repo's secret
   loader injected via a hook. The adapter model-catalog table, verified
   read-only catalog discovery (bounded subprocess), and per-adapter output
   parsing live in `internal/agent/catalog.go`. Repository-context assembly
   (spec listing, facts, secret keys, README excerpt, project requirements,
   due reminders, dev role) and the draft/bootstrap/apply/refine prompt
   templates live in `internal/agent/prompt.go`, with facts, reminders, and
   role supplied through package hooks. The apply-run journal (durable
   gitignored JSON entries, prompt hashing, read/format/projection helpers)
   lives in `internal/agent/journal.go`. Root keeps thin wrappers and the
   rest of the agent/apply/review command flow; the review, acceptance, and
   pre-apply-hook orchestration remain in root and move with the CLI phase
   because they compose Store/Config/git. See TASK-024.
5. `internal/web` (`web.go`, `view.go`, `assets/`).
   In progress: the pure rendering layer and vendored assets moved to
   `internal/web/render.go` + `internal/web/assets/` — the embedded asset
   filesystem, page chrome, document/markdown rendering, promote form,
   suggested badge, leading-H1 split, drift notice, and remote-URL repo-name
   parsing. Root `web.go` keeps auth/secrets, the orchestration-heavy
   `webHandler`/`cmdWeb`, and `projectIdent`/`projectName`/`remoteRepoName`
   (fact/config/spec/git dependent), delegating rendering to thin wrappers.
   `view.go` stays root command orchestration and moves with the CLI phase.
6. `internal/cli` split of `commands.go` by command family, one family per
   sub-phase, migrating the 64 affected specs per family.
   Pilot (read-only reporting family): `list`/`ls`, `search`, `export`, and
   `trace` moved to `internal/cli/report.go`. Each command takes a
   `spec.Store` plus writers; root `commands.go` keeps thin wrappers that
   call `mustStore()` first, so the command table and call sites are
   unchanged. The `spec ls --json` projection (`JSONSpec`/`LSJSON`,
   `BuildLSJSON`, `writeJSON`, `relSlash`) now lives in the package, with a
   root `lsJSON` alias for tests. This established the boundary: commands
   receive a resolved `Store`/writer set and never discover the root
   themselves. The pilot is a template for later families; further splits
   proceed only where the boundary stays this clean, otherwise the finding
   is recorded rather than forced.
   Probe (queue family): `ps` moved to `internal/cli/ps.go` cleanly —
   `InFlightSpecs`, `LastJournalByTarget`, and the `spec ps --json`
   projection take `Store`/`Config`/journal entries, all importable. `status`
   was deliberately left in root: it reaches into seven root-only helpers
   (`roleFor`, `gitStatusLines`, `writerIsTerminal`, `colorGitState`,
   `specHooksSummary`, `statusSkillTargetProblems`, `findCycle`) plus the
   skill-resolution stack, so moving it would need facades over most of the
   root command layer. Finding: further `commands.go` splits are only
   worthwhile where the family already depends on `Store`/`Config`/git/agent
   packages (like `ps`); orchestration-heavy status/apply/review families
   stay in root. Phase 6 is treated as pilot-complete rather than forcing the
   remaining 60+ specs through a facade-heavy split. The decision and its
   rationale are recorded in ADR-007 (accepted).

### Command and test packages (TASK-039)

`main.go` owns dispatch, process exit, and the embedded build stamp;
commands parse their own arguments below that boundary. The command families
and their tests are organized as follows:

| Package | Responsibility |
| --- | --- |
| `internal/cmdspec` | Spec creation, lifecycle, inbox, refinement, apply and flow |
| `internal/cmdreview` | Review, acceptance review, diff and drift |
| `internal/cmdreport` | Status, queue, list, roadmap, graph, advice and other reports |
| `internal/cmdcheck` | Validation, repository checks, lint and imports |
| `internal/cmdconfig` | Initialization, configuration, presets and repository descriptions |
| `internal/cmdskill` | Managed skills, synchronization and hooks |
| `internal/cmdgit` | Commit, push and release |
| `internal/maintenance` | Verify, precheck, build, deploy, audit and clean |
| `internal/cmdweb`, `internal/cmdupdate` | Web/view commands and self-update |
| `internal/cmddoc`, `internal/cmdhelp` | Help text and shell completion |

Repository discovery, repository-scoped facts, templates, agent context,
roles, and reminders live in `internal/repo`. `internal/repoinfo` inspects
repository files; `internal/buildinfo` holds version metadata and stamping.
Core `spec`, `config`, `agent`, `git`, `skills`, `web`, and `cli` packages
remain importable. The managed skill payload is embedded directly from the
existing `skills/` tree. Command packages use one-way imports; none calls
back into the executable. The root wrappers left by the pilot are gone.

Command tests run beside their implementations, with shared isolated Git,
repository, and fake-agent fixtures in `internal/testutil`. Dispatch and
selected cross-command tests stay at the root. Go runs package test binaries
in parallel without using `t.Parallel` for tests that change process state.
Tests use a minimal repository fixture unless they need installed skills.
On Linux with the default `/tmp`, repository fixtures can use executable
`/dev/shm` tmpfs to avoid contending over disk syncs; other environments
use the standard test temporary directory.

### Package-boundary mechanics

- Prefer `internal/` packages and narrow interfaces; export identifiers only where another package needs them. Do not introduce facades solely for appearance.
- Move tests with the code they exercise. Place genuinely shared helpers in `internal/testutil` where appropriate, or keep small package-local helpers.
- Preserve embedded asset availability and runtime lookup behavior when relocating files. Adjust build and test references as needed.
- Keep `main.go` at the root as the executable entry point. Root-level dispatch tests may remain in `package main`. Production command implementation belongs under `internal/`; embedded skill assets retain their existing paths.

### Coverage migration

For each phase:

1. Record its scope and intended Spec Impact before moving code, including this feature and every spec whose coverage will change.
2. Inventory affected `covers:` paths before the move. Map each old path to the new file or files containing the code that each spec actually describes. A split file may require different mappings for different specs.
3. Move the code and update affected coverage in the same change. Do not remove coverage merely to silence drift; retain all relevant coverage, including any code that remains at the old path.
4. Update living specs if their descriptions become inaccurate. For specs whose described behavior remains accurate after relocation, use `spec verified` as appropriate to acknowledge drift.
5. Run the phase checks below before starting the next phase. Review remaining drift and resolve or verify it rather than masking it.

Do not combine overlapping coverage migrations unless the agreed phase plan explains how the mappings and verification remain reviewable.

### Verification

At the end of each phase:

- Format changed Go files and confirm `gofmt -l .` reports no unformatted Go files.
- Run `go vet ./...` and `go test ./...`.
- Build the root binary and run `PATH="$PWD:$PATH" ./spec verify` so nested checks use the rebuilt binary.
- Run `spec check` and `spec drift`; investigate new warnings and drift.
- Compare representative CLI behavior against the pre-move baseline, including help, error and exit behavior, and ADR-006 JSON output. Add or retain regression tests for contracts not otherwise covered.

Record the checks and any unresolved issues with the phase. A failed check blocks the next phase.

### Non-goals

- Changing behavior or the CLI surface.
- Adding abstraction layers purely for cleanliness.
- Changing dependencies or the `github.com/blindly/spec` module path.
- Redesigning the application rather than moving and splitting its existing implementation.

## Acceptance Criteria

- [x] An agreed package map, dependency direction, coverage inventory, and phase order are written before code moves begin.
- [x] Each phase records its intended Spec Impact, moves a cohesive scope, and passes the phase verification checks before the next phase begins.
- [x] Every affected spec covers the relevant destination files in the same change as the move or split; no coverage is removed merely to suppress drift. New drift is resolved or explicitly verified, and `spec check` has no new unresolved warnings.
- [x] Command orchestration is split by family into internal packages, without facades back into `package main`.
- [x] The root executable remains buildable with `go build -o spec .`; command implementations live in `internal/` packages.
- [x] Existing tests pass, and regression checks demonstrate unchanged commands, flags, exit behavior, output contracts, and ADR-006 JSON behavior.

## Outcome

The initial phases extracted the core packages and piloted the reporting
and queue boundary (ADR-007). TASK-039 completed the command-layer split by
moving the shared orchestration with its callers rather than introducing
root facades. Only executable wiring and selected integration tests remain
at the root. Repository-local tests run in multiple processes while the
CLI, module path, and covered behaviors stay the same.
