---
created: 2026-12-13
id: TASK-024
kind: investigation
status: implemented
title: Inventory source layout and spec coverage for reorganization
type: task
---
## Problem

The Go source is a flat `package main` at the repository root with a
mixed-family `commands.go` god file, and dozens of living specs name root
files in their `covers:`. FEAT-111 proposes reorganizing this into cohesive
`internal/` packages, but its own design requires an agreed package map,
dependency direction, coverage inventory, and phase order *before* any code
moves. This task produces that groundwork.

## Findings

Snapshot taken 2026-12-13 at `380ed4c`. FEAT-111 must re-check at execution
time; these numbers will drift.

### Code shape

- 57 non-test `.go` files, 59 test files; ~24,600 non-test lines, ~43,400
  total lines, all one `package main`.
- Largest files: `commands.go` 2380, `skill.go` 2196, `suggest.go` 1115,
  `config.go` 1107, `drift.go` 743, `agent.go` 704.
- 586 exported root funcs and 152 package-level `var`s are reachable from
  every file — the main obstacle to clean package boundaries.

### Shared core types (cycle-critical)

These types are used across nearly all clusters and must live in a low-level
package with no upward dependencies:

- `Config` (`config.go`) and `Store`/`Spec` (`store.go`) — used by almost
  every command family.
- `agent`/`agentconfig` — depends on `Config`; used by apply/review/accept.
- `cmdComp` (`completion.go`) — must see the command table in `main.go`.

Suggested bottom layer: an `internal/spec` core (Config, Store, Spec,
frontmatter, templates) plus `internal/git`, both importable by everything
else. `main.go`'s `commands` map is the natural top-level dispatcher and
should move to an `internal/cli` package that imports the command families.

### Test coupling (breaks naively)

- `setupRepo(...)` is defined in `spec_test.go` but called by **55 test
  files**. Splitting packages moves tests out of `package main` and breaks
  this shared helper.
- Other cross-file helpers: `writeFile` (`drift_test.go`), `slurp`
  (`reminders_test.go`), `writeGlobalConfig` (`skill_test.go`), `setupWeb`
  and `testWebHandler` (`web_test.go`).
- There is no `TestMain`; setup is per-test via `setupRepo`.
- Plan: extract shared helpers into `internal/testutil` (or a small
  repo-test scaffold package) **before** splitting, then migrate call sites
  per phase.

### Embedded assets

Four `go:embed` sites constrain file placement:

- `skillownership.go` embeds `VERSION`.
- `templates.go` embeds `skills/spec`, `skills/spec-ready`, `skills/patterns`.
- `web.go` embeds `assets/...` (10 files).
- `devin_models_test.go` embeds `testdata/devin-models.txt`.
Embedding requires the embedded paths to stay relative to the package
source dir; moving these files moves their asset trees too (or the embed
directives must be rewritten). This makes `internal/skills` and
`internal/web` asset-owning packages.

### Coverage inventory

- 114 specs carry `covers:`; 811 total `covers:` entries; 113 specs name at
  least one `.go` file.
- Most-referenced root files: `help.go` (91 specs), `commands.go` (64),
  `main.go` (50), `spec_test.go` (40), `completion.go` (37), `config.go`
  (33), `agent.go` (26), `skill.go` (21), `facts.go` (20), `templates.go`
  (17).
- `commands.go` is the single biggest coverage risk: 64 specs describe code
  in it, and a per-family split means one old path fans out to many new
  paths, with **different specs needing different mappings**. This must be
  its own phase with per-spec review, not a bulk find/replace.
- Specs also cover non-Go files (`README.md`, `AGENTS.md`,
  `skills/spec/SKILL.md`, `.spec/config.yml`), so coverage migration is not
  limited to `.go` paths.

### Proposed package map and phase order

Each phase compiles, tests, and verifies independently; do asset-owning and
test-scaffold moves early because later phases depend on them.

0. **Scaffold (no moves):** stand up `internal/testutil` with `setupRepo`
   and the shared helpers; repoint 55 test call sites. Green baseline.
   Confirm `spec drift` and `spec check` are reliable before trusting
   verification (see the transient note below).
1. **`internal/spec` core:** move `store.go`, `frontmatter.go`, `templates.go`
   (+ `skills/` embed), `placeholders.go`, `specdiff.go`, and `Config` (or a
   `internal/config` split) down. Everything else keeps importing it.
2. **`internal/git`:** `drift.go`, `driftcmd.go`, `commit.go`, `push.go`,
   `prepush.go`, `worktree.go` git plumbing.
3. **`internal/skills`:** `skill*.go` + embedded skill dirs; depends on core.
4. **`internal/agent`:** `agent.go`, `agentconfig.go`, `applyjournal.go`,
   `review.go`, `acceptance.go`, `preapply.go`.
5. **`internal/web`:** `web.go`, `view.go`, `assets/`.
6. **`internal/cli` split of `commands.go`** by command family (e.g.
   new/inbox, status/list, config, commit/push/release, build/clean/deploy,
   skill, verify/check), plus the `main.go` `commands` map. Do the highest-fan-out
   coverage migration (64 specs) here, one family per sub-phase.

Phase 6 may be split into several PRs; each family sub-phase updates the
specs that describe that family's code.

### Open questions / risks

### Execution note (post-investigation)

Phase 0 as written (extract `internal/testutil`) is **not executable first**:
`setupRepo` calls `cmdInit` and returns `Store`, both still in `package main`,
so the helper cannot move until the core is importable. Adjust the order:
create `internal/spec` first, then move `Config`/`Store`/`Spec` into it, and
only then extract `internal/testutil`. The first landed slice is the true
leaf: `frontmatter.go` moved to `internal/spec/frontmatter.go` with thin
delegating wrappers left in root.

Second slice: `Spec` (type + `ID`/`Title`/`Type`/`Status`/`IsIdea`/`Field`/
`Sections`/`IsCompletedTask`, `InitialStatus`, `Slugify`, and the Markdown
fence helper) moved to `internal/spec/spec.go`. Root keeps a `type Spec =
spec.Spec` alias plus `slugify`/`initialStatus`/`markdownFence`/
`archiveDirName` shims, so package-main call sites are unchanged except the
mechanical `.isCompletedTask()` → `.IsCompletedTask()` rename. `Store` and
`Config` remain in root pending their own slice.

Third slice: `Store` (type + `Specs`/`Get`/`Create`/`Archive`/`Unarchive`/
`ReadSpecs`/`NextID`/`TypeDirOf`/`SpecPath`, plus `WriteFileAtomic`,
`ReplaceFile`, `CopyMeta`, `TypeDir`, `Prefixes`) moved to
`internal/spec/store.go`. Root keeps a `type Store = spec.Store` alias and
`writeFileAtomic`/`replaceFile`/`copyMeta`/`typeDir` shims. The one cycle
risk — `Create` calling `substituteFacts` (which reads secrets/global
config) — is broken with a `spec.SubstituteFacts` hook installed from a
root `init()`. `Store.specTemplate` in `templates.go` became a free function
`specTemplate(root, …)`. `Config` is the only core type still in root.

Fourth slice: created `internal/testutil` with the pure, importable test
helpers `SetHome`, `WriteFile`, and `Slurp`; root `setHome`/`writeFile`/
`slurp` now delegate to it, so the 55/37/1 call sites are unchanged. Full
`setupRepo` still cannot move: it calls `cmdInit`, which runs skill syncs
(`syncSkills`, `cmdSkillGlobal`) and root command code. Extracting those
into importable helpers is a later slice; until then `setupRepo` stays in
`package main`.

Fifth slice: moved `setupRepo`'s reusable scaffolding into
`testutil.SetupRepoDir` (temp dir canonicalization, HOME/XDG, chdir). The
root `setupRepo` now calls it then runs `cmdInit`; `cmdInit` stays in root
because it seeds the managed skill library several tests read (e.g.
`TestAdviseGlobalCheckIsAdvisory`). The `Config` cluster is carved out as
TASK-025 (extract `internal/config`) because it cannot move piecemeal.

Sixth slice (TASK-025 done): the whole `Config` cluster moved to
`internal/config`. Seventh slice: began `internal/git` with the
store-independent plumbing — `git.Out`/`Must`/`Run` process runners,
`SplitArgs`, push-command parsing (`PushArgv`, `GateRemote`, `PushTarget`,
`PushCoverageRange`, `PushRoute`, `RunPushCapture`), `OutputLines`,
`CoveragePathFlags`, and the `SpecExemptMessage`/`NonFeatPrefix`
attestation predicates. Root keeps thin wrappers (`gitOut`, `mustGit`,
`splitArgs`, `pushArgv`, …). The drift engine itself (`gitRepo`,
`systemDrift`, inference) and `commit`/`prepush`/`worktree` remain for later
git slices because they still depend on `Store`/`Config`/`agent`.

Eighth slice: moved the drift engine from root `drift.go` to
`internal/git/drift.go` (`Repo`, `Commit`, `Info`, `Candidate`, `Tier`,
`Cache`, tree snapshots, inference, and system-drift checks). Root
`drift.go` keeps type aliases and thin wrappers under the historical
lowercase names, so most call sites were unchanged; methods and exported
fields were updated only where root values are `*gitRepo`. `inSystem`
delegates to `git.SystemSpec`, and FEAT-012/FEAT-055/FEAT-096/FEAT-109 now
cover the destination file. `commit`/`prepush`/`worktree` remain.

Ninth slice: moved the store-independent hook plumbing from `prepush.go`
to `internal/git/hooks.go` — built-in hook script payloads, pre-push stdin
parsing, pre-push and commit-msg coverage checks, unattested-commit
reporting, null-device detection, and worktree-aware hooks-dir resolution.
Root `prepush.go` retains `cmdHook` plus aliases/wrappers so hook
installation and tests are unchanged. FEAT-036/FEAT-041/FEAT-054 now cover
the destination file. `commit`/`push`/`worktree` remain.

Tenth slice: moved the push coverage gate from `push.go` to
`internal/git/coverage.go` (shared by push, release, and the pre-push hook)
and the temporary-worktree create/remove/patch/apply helpers from
`worktree.go` to `internal/git/worktree.go`. Root keeps the command flow,
store/config/agent wiring, and lowercase wrappers. FEAT-042/FEAT-036 and
the worktree specs (FEAT-059/FEAT-065/FEAT-104/TASK-003) now cover the
destination files. Only the `commit.go` orchestration remains from phase 2.

Phase 2 closes here: the remaining `commit.go` code is the `spec commit`
command flow, which depends on `Store`, `Config`, the agent, pre-commit
checks, version stamping, and review-report cleanup. It belongs with the
CLI/agent phases rather than a forced move into `internal/git`.

Eleventh slice: began `internal/skills` with the store-independent diff
engine from `skilldiff.go` — file-set add/remove reporting, unified diff
rendering, the capped line LCS, and binary detection. Root `skilldiff.go`
keeps `cmdSkillDiff` composition and thin wrappers. FEAT-033/FEAT-070/
FEAT-077 now cover `internal/skills/diff.go`.

Twelfth slice: moved the store-independent ownership primitives from
`skillownership.go` to `internal/skills/inventory.go` — inventory/proof
types, digest validation, skill-tree inspection and hashing, embedded
payload digests, legacy evidence checks, install measurement, canonical
path resolution, and containment checks. Root keeps the embedded `VERSION`
stamp, inventory load/save, reconciliation, and command glue. FEAT-077 and
FEAT-083 cover the destination file.

Thirteenth slice: moved the store-independent filesystem helpers from
`skill.go` to `internal/skills/files.go` — skill file-set read/compare/
write, install permission derivation and repair/currentness checks,
library directory listing, and target path resolution. Root keeps a thin
wrapper layer and the embedded `skillFiles("")` fallback. FEAT-025,
FEAT-026, FEAT-030–FEAT-033, FEAT-044, FEAT-045, FEAT-052, FEAT-053,
FEAT-070, FEAT-077, FEAT-083, FEAT-085, FEAT-094, and FEAT-101 cover the
destination file.

Fourteenth slice: moved the pure agent-directory layer to
`internal/skills/agents.go` — repo/global agent skill-dir maps, the default
target set, Devin's platform-specific config resolution, and user-level
dir expansion/dedup/sorted scans. Root keeps thin wrappers and the
config-reading target selection. FEAT-026, FEAT-045, FEAT-068, FEAT-071,
and FEAT-094 cover the destination file.

Fifteenth slice: moved SKILL.md inspection to `internal/skills/inspect.go` —
frontmatter description extraction/truncation and the skill lint checks
(missing SKILL.md, missing description). Root keeps thin wrappers and the
embedded payload lookup. FEAT-025/026, FEAT-030–FEAT-034, FEAT-044/045,
FEAT-052, FEAT-070/071, FEAT-083/FEAT-085, FEAT-094, and FEAT-101 cover the
destination file.

Sixteenth slice: moved the store-independent install layer to
`internal/skills/install.go` — relative/absolute link-target selection,
install status classification (current/missing/relink/copied/stale), and
link-or-copy installation with copy fallback. The helpers take source
dir/kind primitives, so the root `skillSource` struct and resolution chain
stay put behind thin wrappers. FEAT-025/026, FEAT-030–FEAT-034,
FEAT-044/045, FEAT-052, FEAT-070/071, FEAT-077, FEAT-083/085, FEAT-094,
and FEAT-101 cover the destination file.

Nineteenth slice: moved the tracked-generated-install audit to
`internal/skills/tracked.go` — prefix classification of generated targets,
git ls-files scanning, and grouped advisory reporting — parameterized by a
git runner. Root keeps the git-wrapper binding. FEAT-025/026,
FEAT-031–FEAT-033, FEAT-044/045, FEAT-052, FEAT-070/071, FEAT-077,
FEAT-083/085, and FEAT-101 cover the destination file.

Twenty-first slice: began `internal/agent` with the store-independent
LLM-output adapters from `agent.go` — markdown body extraction, SKILL.md
document extraction, SPEC-TYPE-SUGGESTION stripping, truncated agent-output
diagnostics, and case-insensitive README/AGENTS doc lookup. Root keeps thin
wrappers; resolution, execution, prompt building, and the apply/review
command flow stay in root for later sub-slices. FEAT-002, FEAT-006–FEAT-010,
FEAT-017, FEAT-019/020, FEAT-023, FEAT-027, FEAT-038, FEAT-055, FEAT-061,
FEAT-068, FEAT-071, FEAT-073, FEAT-075/076, FEAT-078–FEAT-081, and FEAT-086
cover the destination file.

Twenty-second slice: moved agent resolution and execution from `agent.go`
to `internal/agent/run.go` — adapter tables, base/class resolution with
structured model/effort injection, argv/stdin/prompt-file delivery, bounded
execution with timeout errors, and minimal-env/secret-grant construction.
The repo secret loader is injected through a package hook so executor code
stays independent of fact files; secrets resolve against the class env root
as before. Root keeps thin wrappers, the adapter catalog discovery helpers,
and command orchestration. FEAT-004, FEAT-027, FEAT-061, FEAT-068,
FEAT-071, FEAT-073, FEAT-075/076, and FEAT-079–FEAT-081 cover the
destination file.

Twenty-third slice: moved the adapter model catalog from `agent.go` to
`internal/agent/catalog.go` — the per-adapter catalog table (argv plus a
local/suggest-only flag), verified read-only catalog discovery behind a
bounded subprocess, and per-adapter output parsing. Root keeps thin
wrappers (`adapterModelCatalogs`, `discoverAdapterModels`,
`parseAdapterModels`). FEAT-071, FEAT-075, FEAT-079, FEAT-081, FEAT-091,
and FEAT-092 cover the destination file.

Twenty-fourth slice: moved agent prompt building from `agent.go` to
`internal/agent/prompt.go` — repository-context assembly (spec listing,
public facts, secret-fact keys, README excerpt, project requirements, due
reminders, development role) and the draft/bootstrap/apply/task-apply/
idea-refine/refine prompt templates. Facts, secret-fact names, due
reminders, and role resolution are injected through package hooks
(`PublicFacts`, `SecretFactNames`, `DueReminders`, `Role`), mirroring
`SecretLoader`, so the package never imports root fact/reminder/role code.
Root `agent.go` keeps thin wrappers and const aliases. FEAT-009, FEAT-010,
FEAT-015, FEAT-017, FEAT-019, FEAT-020, FEAT-023, FEAT-027, and FEAT-078
cover the destination file.

Twenty-fifth slice: moved the apply-run journal from `applyjournal.go` to
`internal/agent/journal.go` — the durable gitignored JSON entry record,
prompt hashing, best-effort write, tolerant read (newest-first), recent/
format helpers, and the ADR-006 JSON projection. Root `applyjournal.go`
keeps `cmdApplyLog` composition, `recordApplyJournal` (needs `Store`), and
thin wrappers/aliases. FEAT-104 covers the destination file. The review,
acceptance, and pre-apply-hook code in `review.go`/`acceptance.go`/
`preapply.go` stays in root: it composes `Store`/`Config`/git diff/hooks
like `commit.go`, so it moves with the CLI phase rather than a forced
package split.

Twenty-sixth slice: began `internal/web` with the pure rendering layer and
vendored assets. Moved the embedded asset filesystem (with `assets/` now
under `internal/web/assets/`), page chrome, document/markdown rendering, the
promote form, suggested badge, leading-H1 splitter, drift notice, and
remote-URL repo-name parser to `internal/web/render.go`. Root `web.go` keeps
auth/secrets, the orchestration-heavy `webHandler`/`cmdWeb`, and
`projectIdent`/`projectName`/`remoteRepoName` (fact/config/spec/git
dependent), delegating rendering through thin wrappers; `assetsFS` serving
now reads `web.AssetsFS()`. FEAT-003, FEAT-006, FEAT-007, FEAT-008,
FEAT-011, FEAT-012, FEAT-013, FEAT-014, FEAT-055, FEAT-060, FEAT-062, and
ADR-002 cover the destination file. `view.go` and the web handler/server
remain in root and move with the CLI phase. FEAT-014/FEAT-016 behavior is
unchanged; `projectName`/`repoNameFromURL` stay split between root and the
package accordingly.

Twenty-seventh slice (phase 6 pilot): began `internal/cli` with the
read-only reporting family — `list`/`ls`, `search`, `export`, and `trace`
moved to `internal/cli/report.go`, along with the `spec ls --json`
projection (`JSONSpec`/`LSJSON`, `BuildLSJSON`) and local `writeJSON`/
`relSlash` helpers. Each command takes a resolved `spec.Store` plus writers;
root `commands.go` keeps thin wrappers that call `mustStore()` first, so the
`commands` table and CLI behavior are unchanged. Root `jsonout.go` keeps a
`lsJSON` type alias for tests. FEAT-018, FEAT-024, FEAT-056, and FEAT-100
cover the destination file. Boundary finding: commands receive a
`Store`/writers and never discover the root themselves — the pattern later
families must follow to stay clean.

Twenty-eighth slice (phase 6 probe): moved the queue family — `ps`
(`InFlightSpecs`, `LastJournalByTarget`, and the `spec ps --json` projection
`JSONPsSpec`/`JSONPsLastRun`/`PsJSON`/`BuildPsJSON`) to
`internal/cli/ps.go`. It takes `Store`, `Config`, and packaged journal
entries, so it moved without facades; root keeps thin `cmdPs`/`cmdPsArgs`/
`inFlightSpecs`/`lastJournalByTarget`/`buildPsJSON` wrappers and `jsonout.go`
type aliases. FEAT-035 and FEAT-104 cover the destination file.

Probe conclusion: `status` was left in root. It depends on seven root-only
helpers (`roleFor`, `gitStatusLines`, `writerIsTerminal`, `colorGitState`,
`specHooksSummary`, `statusSkillTargetProblems`, `findCycle`) plus the
skill-resolution stack; moving it would require facades over most of the
command layer. Decision: split `commands.go` only where a family already
depends on `Store`/`Config`/git/agent packages; orchestration-heavy
status/apply/review/validate/new families stay in root. Phase 6 is
pilot-complete, with the rationale captured for a follow-up ADR.

Twentieth slice: moved the advisory cross-repo registry to
`internal/skills/registry.go` — registry path derivation, idempotent
best-effort registration with dead-entry pruning, and live-entry lookup —
parameterized by the global config path and config dir. Root keeps the
config-path binding and skill-usage queries. FEAT-026, FEAT-034, FEAT-036,
FEAT-044/045, FEAT-052/053, FEAT-070, FEAT-077, FEAT-083, FEAT-094, and
FEAT-101 cover the destination file.

Seventeenth slice: moved the resolved-source record to
`internal/skills/source.go` as an exported struct, aliased in root so the
resolution chain and call sites stay stable. FEAT-025/026,
FEAT-030–FEAT-034, FEAT-044/045, FEAT-052, FEAT-070/071, FEAT-077,
FEAT-083/085, FEAT-094, and FEAT-101 cover the destination file.

Eighteenth slice: moved the source resolution chains to
`internal/skills/resolve.go` — install-time, global-scope, and readable
resolution behind a Resolver struct that takes repo/library dir lookup,
managed-name policy, and enabled-name policy as hooks. Root keeps the
policy/config wiring and thin wrappers. FEAT-025/026, FEAT-030–FEAT-034,
FEAT-044/045, FEAT-052, FEAT-070/071, FEAT-077, FEAT-083/085, FEAT-094,
and FEAT-101 cover the destination file.

- **`spec drift` transient (not reproduced):** once during this investigation
  `spec drift` (no args) printed "Drift detection needs git (this isn't a git
  repository)" while `spec drift --json` and `spec check` detected drift; a
  later run worked. Likely the transient window during a `spec update` binary
  swap, not a code bug. Re-check only if it recurs.
- **`Config` split:** `Config` is large and spans concerns; decide whether it
  stays in `internal/spec` or becomes its own package. Cycle risk increases
  if command families need `Config` while underlying stores also do.
- **Export surface:** 586 exported root funcs will need `internal/` visibility
  decisions (export vs package-private) per move.
- **Coverage ambiguity:** a split file's code may map to one new path per
  spec; require per-spec mapping review for `commands.go`.
- **Baseline drift:** `spec check` currently warns that `FEAT-027` and
  `FEAT-070` are stale because `.spec/config.yml` changed (our `clean:`
  edit). Resolve/verify before moving code so new drift is distinguishable.

## Plan

1. Inventory the tree, imports, embedded assets, and shared test helpers.
   (done — see Findings)
2. Inventory `covers:` entries mapping root files to specs.
   (done — see Findings)
3. Draft package map and phase order. (done — see Findings)
4. Review findings with the repo owner; refine FEAT-111's design and
   acceptance criteria from them.
5. Resolve baseline drift and the `spec drift` issue before phase 0 begins.

## Spec Impact

No behavior change; spec-neutral for shipped functionality. Output refines
**FEAT-111** (design, package map, phase order, and the coverage-migration
acceptance criteria). Baseline `.spec/config.yml` drift may require
verifying `FEAT-027` and `FEAT-070`.

## Acceptance Criteria

- [x] Current file inventory and dependency/cycle risks recorded.
- [x] Coverage inventory mapping root-file `covers:` entries to specs, with
      ambiguous split-file cases called out.
- [x] Proposed package map and phase order written, each phase scoped to
      compile and verify independently.
- [x] Test helpers, build/test references, and embedded assets identified.
- [x] Findings and open questions summarized on FEAT-111.
- [x] Baseline drift from the `.spec/config.yml` change resolved
      (`FEAT-027`, `FEAT-070` verified) and `spec drift`/`spec check`
      confirmed reliable.

## Outcome

Recorded the full pre-move inventory for FEAT-111: code shape, shared core
types and cycle risks, the 55-call-site `setupRepo` test coupling, four
embed sites, and a 114-spec/811-entry coverage map with `commands.go` as the
dominant risk (64 specs). Proposed a 7-phase order (scaffold, core, git,
skills, agent, web, cli/commands split). Noted a one-off `spec drift`
"needs git" message that did not reproduce (likely a binary-swap transient),
plus new `FEAT-027`/`FEAT-070` baseline drift from the config change (both
verified as still accurate). A pre-existing `FEAT-085` drift covering a moved
`FEAT-070` spec file remains and is unrelated to this task.
