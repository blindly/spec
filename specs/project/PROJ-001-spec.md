---
created: 2026-11-01
id: PROJ-001
status: implemented
title: spec
type: project
---

# spec

## Overview

`spec` is an offline-first specification management CLI written in Go
(stdlib only). It manages project specs, feature specs, executable tasks, and ADRs as markdown
files with YAML frontmatter under `specs/`, validates them, traces
requirements to features, and can drive an LLM agent CLI to draft, refine,
and implement specs. A local web UI provides browsing and editing.

## Goals

- Specs live in the repo as plain markdown, reviewable like code.
- Every core operation works offline with no network access.
- Agent integration is opt-in and works with many agent CLIs.
- Spec invariants (ids, types, sections, requirement references) are
  enforced by tooling rather than convention.

## Non-Goals

- Hosting specs anywhere other than the local filesystem.
- A multi-user collaboration server.
- Drag-and-drop or rich project-management features in the web UI.

## Requirements

- REQ-001: Specs are markdown files with frontmatter under `specs/`, typed
  `project`, `feature`, `task`, `adr`, `imported`, or `idea`. The type determines the
  id prefix (PROJ/FEAT/TASK/ADR/DOC/IDEA), the directory, and the required
  sections, and these must stay consistent.
- REQ-002: `spec validate` enforces required sections, configured statuses,
  feature references to defined `REQ-xxx` ids, and the absence of dependency cycles.
- REQ-003: All operations other than agent commands work offline. Agents
  run only when configured. Outside harness invocations, the networked
  exception is `spec skill import <git-url>`, which clones only when the user passes
  a remote URL. `spec config suggest` may also ask a harness for its
  account model catalog (FEAT-079); ordinary suggestions remain available
  offline, and `spec check` only queries local catalogs.
- REQ-004: Agent commands (`draft`, `refine`, `apply`, `fact discover`, `role refine`) run the configured
  agent CLI with a timeout and report the actual outcome to the user.
  Design and implementation can each select a separate non-interactive agent
  launch, environment, and timeout in repository or global configuration
  (FEAT-068). Other agent invocations use the base configuration.
  An optional structured `agents:` overlay can group base/design/implementation
  harness, command, environment, timeout, model, and effort settings while flat
  keys remain valid (FEAT-072).
  An optional nonempty base `agent_env:` list grants specific inherited
  variables or injects secret facts via `NAME=key`, alongside essential
  variables. An unset or empty list preserves full inheritance.
  A non-empty repo-local `.spec/role.md` supplies the development persona
  and conventions in every agent prompt; when it is absent, a repo may opt
  in to a shared persona via `persona:` naming a file in
  `~/.config/spec/personas/` (`spec persona` manages the library).
  `spec role` prints the effective role and its source, `spec role edit`
  opens it in the configured editor, `spec role refine` improves it or
  drafts it, and `spec role adopt` forks the active persona into the repo.
  `spec status` reports the role source when set.
- REQ-005: `spec apply` runs agents only on a scope the user has explicitly
  approved; it never starts unexpected or unreviewed agent runs.
- REQ-006: Rewriting an existing spec or project file never leaves it
  truncated or partially written.
- REQ-007: The web UI lets users browse, create, and edit specs without
  breaking spec invariants (REQ-001, REQ-002).
- REQ-008: The web UI does not allow unauthorized users to read or modify
  specs.
- REQ-009: Definite project values live in `.spec/facts.yml` and specs
  reference them with fact placeholders; `spec check` audits the references.
  `spec fact discover` seeds missing placeholders offline and proposes
  values from structured files or the configured agent for confirmation.
  Existing keys are preserved. `--yes` accepts all new candidates and
  stores token-shaped values in the secret tier.
  Credentials live in gitignored `.spec/secrets.yml` or in the user-level
  secret store with per-key repository opt-in. Specs reference credentials
  with literal secret placeholders. Agent context names secret keys and
  credentials are retrieved at the point of use.
- REQ-010: `spec trace` and `spec status` report REQ → feature coverage.
- REQ-011: Default views separate living documentation from work in progress.
  The system view shows current system specs. The board and queue show
  active tasks. Implemented tasks remain available through lookup and
  `spec ls` until archived. Untyped ideas appear in `spec inbox`.
- REQ-012: Specs that are no longer valid can be archived out of all active
  views while remaining in the repo, searchable, and referenceable. Completed
  tasks may also be archived. Living implemented project and feature specs
  require force by default.
- REQ-013: Users can capture an idea without choosing a spec type, and turn
  it into a typed spec or task later, with the tool suggesting the type.
- REQ-014: Living specs stay accurate. A behavior-changing task requires a
  PROJ/FEAT update in the same change. A change that alters behavior
  described by an existing spec updates that spec as part of the same
  change, so specs don't silently go stale after implementation.
- REQ-015: Recurring obligations described by specs are tracked in
  `.spec/reminders.yml` with a cadence and last-done date. `spec remind`
  manages entries; `spec status` and `spec check` surface due items, and
  agent prompts list them.
- REQ-016: The agent-facing operational skills `spec`, `spec-ready`,
  `patterns`, and `red-team` have physical managed source copies in the
  global skill library. They are
  implicitly enabled at user level and install only into user-level agent
  skill directories. `spec skill` reports whether those copies and their
  user-level installs match the versions embedded in the running binary,
  and global sync refreshes missing or verified older copies while preserving
  newer, unsupported, or ambiguous state (FEAT-077).
- REQ-017: Agent skills are managed from a shared library at
  `~/.config/spec/skills/<name>/` (a plain directory the user may version
  with git) plus repo-owned skills under `.spec/skills/`. A `skills:`
  config list opts a repo into library skills; installed copies are
  generated into the agent skill dirs implied by the configured agent
  (or an explicit `skill_targets:` override; `skill_global_targets:` does
  the same for user-level installs) and checked for staleness.
  `spec skill` manages all layers: it lists skills
  with source, status, and description, enables or detaches library
  skills, pushes repo skills to the library, imports external skill dirs
  (from agent dirs, explicit paths, spec repo roots, and git URLs),
  inspects resolution (`which`) and content drift (`diff`), lints
  library entries, warns about cross-repo effects via a registry of
  known repos, and refuses to clobber locally modified copies.
- REQ-018: Every command explains itself in-band: `spec <command> --help`
  (equivalently `spec help <command>`) prints that command's usage,
  subcommands, flags, and a short description — not a generic error.
  Topic guides extend this beyond command syntax: `spec help <topic>` prints a
  how-to guide for configurable subsystems (hooks, skills) whose usage cannot
  be discovered from command blocks alone.
- REQ-019: The CLI ships shell completion for bash, zsh, and fish:
  `spec completion <shell>` prints a script completing commands,
  subcommands, flags, and the dynamic arguments a command takes (spec
  ids, skill and persona names).
- REQ-020: The tool can inspect a repository — manifests, CI workflows,
  lockfiles, tooling configs — and suggest `.spec/config.yml` entries
  (build, verify, pre_commit, deploy, clean, agent), so a repo's spec config is
  bootstrapped from evidence on disk rather than written from memory.
- REQ-021: Git hooks have repo-owned sources under `.spec/hooks/`. Repo hook
  files can replace spec's built-in managed hooks or add additional git hooks;
  `spec sync` materializes the resolved hooks as generated output without
  clobbering foreign hooks, and status/check report stale or missing installs.
- REQ-022: Typed specs must not enter approval or agent implementation with
  unresolved template placeholder content. Drafts are exempt working space;
  detection must tolerate prose mentions and quoted template examples.
- REQ-023: Repositories can opt into skill-provided pre-apply hooks. Before
  `spec apply` constructs or runs agent prompts, the hooks for configured
  skills run with repository and target context; hook failures stop the
  apply, and prompt construction uses any spec edits the hooks made.
- REQ-024: Users can request read-only guidance on the next repository
  action. The guidance must use cheap deterministic repository state,
  explain its evidence and mode, preserve offline operation without an
  agent, and never execute the recommended action implicitly.
- REQ-025: Repositories can opt into skill-provided pre-accept hooks. Before
  `spec accept` validates placeholders or writes approval status, the hooks
  for configured skills run with repository and candidate target context;
  hook failures stop the acceptance, and validation uses any spec edits the
  hooks made.
- REQ-026: Global skill ownership auditing must distinguish actionable
  managed-state conflicts from independent user-local installs. Unrecorded
  installs that spec neither desires nor previously recorded must not produce
  repeated warnings merely because they exist in a known agent skill
  directory.
- REQ-027: Repositories can accumulate reusable implementation patterns in
  `.spec/patterns/` as plain markdown. Agents must be able to discover and
  maintain those patterns through a managed operational skill whose static
  description does not require edits when individual repo patterns are added.
- REQ-028: Users can request an agent-driven review of working-tree changes
  grounded in the acceptance criteria and requirements of the specs those
  changes implement or affect, with project pattern conventions informing
  the review. Review findings are advisory output and never block commit,
  push, or verification flows automatically.
- REQ-029: Local cleanup commands are configured by the user or repository
  (repo wins) and run only through an explicit `spec clean` invocation.
  The tool does not infer repository cleanup targets or invoke configured
  cleanup automatically from verification, commit, build, deployment, hook,
  or apply flows. This boundary governs user/repository cleanup
  configuration; documented lifecycle retirement of deterministic spec-owned
  transient files, such as review reports after a successful commit, may
  occur without `spec clean`.
- REQ-030: `spec check` runs conservative semantic lint over live typed
  specs — flagging empty required sections, unchecked acceptance criteria on
  implemented specs, and contradictory status/metadata — with actionable,
  per-spec warnings. Rules are individually suppressible through config so
  false positives can be managed; lint never fails a check by itself, leaving
  structural enforcement to `spec validate`.
- REQ-031: A spec can declare a prerequisite in another **local**
  spec-managed repo with a `alias:SPEC-ID` `depends_on` entry. Aliases
  resolve offline from explicit `repo_aliases:` config or the local repo
  registry; an unresolved alias, path, or spec is reported (roadmap, graph,
  `spec check`) but never fails `spec validate`, since a sibling checkout may
  be absent. Cross-repo edges are read-only and one-way, and upstream
  satisfaction follows the same type-aware rules as local dependencies.
- REQ-032: Each `spec apply` run records a durable, gitignored, structured
  journal entry under `.spec/apply-journal/` — target, agent, model, a
  prompt hash (never the prompt), start/finish times, worktree use, changed
  files, verification outcome, and disposition. The journal is debug
  history surfaced by `spec apply log` and per-spec last-run markers in
  `spec ps`; it is best-effort, never alters an apply outcome, and does not
  resume interrupted work.
- REQ-033: `spec help new` teaches spec-writing craft beyond command
  mechanics — problem vs requirements vs design vs acceptance, verifiable
  acceptance criteria, scope choice, and the distinction between `Addresses:`
  (REQ traceability) and `covers:` (drift coverage) — and points to a
  `spec help writing` topic guide for examples and the draft→accepted→
  implemented lifecycle.
- REQ-034: Imported documents can record a content hash of their source so
  freshness is deterministic and offline. `spec check` warns (never fails)
  when a tracked, unfrozen import's source changed or is missing; explicit
  snapshot imports are frozen and silent. `spec imported check/freeze/
  unfreeze/refresh` report and manage freshness, and refresh preserves the
  local spec ID while refusing to overwrite detected local edits unless
  forced. Imports without recorded source metadata are never flagged.
- REQ-035: An inbox can be triaged at scale through `spec inbox triage`: an
  interactive pass over active ideas in ID order with inline context and
  conservative, offline similarity hints, offering promote, discard,
  mark-duplicate, skip, or quit. The default pass excludes deferred ideas.
  Mutating choices are confirmed unless `--yes`, similarity is advisory and
  never auto-merges, and skipping leaves the idea unchanged. A deterministic
  `--json` report exposes the same review to harnesses without prompting.
- REQ-036: After a successful explicit apply, an independent acceptance
  reviewer can compare a target spec's acceptance criteria with the actual
  diff and verification outcome and record a structured verdict (`satisfied`,
  `unsatisfiable`, or `failed`) with evidence. Policy is configured
  (`acceptance_review: ask|auto|off`, default ask) and the reviewer uses the
  review agent class, not the implementer. Non-satisfied verdicts are
  advisory — they never unset `implemented`, rewrite code, or fail apply —
  but are recorded on the spec and surfaced by `spec acceptance <id>`, which
  can gate CI and emits ADR-006 JSON.
- REQ-037: Coverage inference ranks candidate files by commit evidence
  (strong ≥3 co-changes, moderate 2, weak 1) instead of flat history, and
  `spec drift` distinguishes explicit `covers:` associations from advisory
  inferred ones, surfacing strong inferred-but-uncovered changes without
  changing what determines staleness. Whole-repo `covers --infer` adopts only
  strong candidates; inference never replaces or silently shrinks explicit
  coverage, and low-confidence candidates stay visible as suggestions.
- REQ-038: Drift provenance must not scale with whole-repository history.
  Coverage inference reads only spec-touching commits (full-diff over
  `specs/`), "changed since checkpoint" is one cached range diff per
  checkpoint, and commits that touch neither a spec nor covered code are
  never selected. Output and staleness semantics are unchanged.
- REQ-039: `spec skill` surfaces the tracked-generated-install advisory that
  `spec check`, `spec sync`, and `spec update` already emit, so users learn
  from the skills view when generated install output under a skill target is
  committed. The advisory is reused, stays advisory (does not change `spec
  skill check`'s exit status), and appears only in a spec-managed repo.
- REQ-040: Repos can apply named config presets — reusable bundles of
  `build`/`verify`/`pre_commit`/`clean`/`deploy`/`skills` settings — instead of
  hand-writing the same lines in every repo. Presets resolve from built-in
  bundles, the repo's `.spec/presets/`, and the user's
  `~/.config/spec/presets/`; `spec config preset apply` merges only the keys a
  preset names, requires explicit opt-in for destructive/external keys
  (clean, deploy, release, agent), and never runs the commands it writes.
  `spec config preset save` captures current repo settings as a reusable
  preset.
- REQ-041: A configured persona is validated, not silently ignored. When
  `persona:` names a persona whose file is missing or unreadable, `spec check`
  fails with an actionable error (naming the persona and the expected
  `~/.config/spec/personas/<name>.md` path) rather than injecting no role. A
  persona may declare `applies_to:` stack tags; when the repo's detected stack
  matches none of them, `spec check` warns that the persona may be a poor fit.
  Applicability is advisory (presence is the only hard failure); semantic
  "does this role fit this work" judgment stays out of the deterministic gate.
- REQ-042: `spec init --preset <name>` bootstraps a repo in one step: it
  initializes as plain `spec init` does, applies a named preset's config keys
  (same merge, risk-gating, and package-manager rules as `spec config preset
  apply`), installs the preset's skills before repo skill sync, and writes any
  scaffold files the built-in preset declares only where missing (unless
  `--force`). `spec config preset apply` stays config-only and points at
  `spec init --preset` when a preset declares scaffolds.
- REQ-043: Repos can run non-gating health checks — an `audit:` list of
  commands executed by `spec audit` on demand. Every command runs; each is
  reported PASS (exit 0), WARN (non-zero exit — a finding, the `npm audit`
  convention), or FAIL (the command could not run or timed out). The
  command exits non-zero when anything reports a finding or fails, but no
  spec gate ever invokes it: `verify` stays the gate, `audit` only
  reports.
- REQ-044: Users can park a spec or inbox idea without changing its
  lifecycle status. A `deferred: true` frontmatter marker removes the spec
  from roadmap readiness, advice candidates, and untriaged-idea counts
  while preserving its status, so any status can compose with parked
  (accepted + deferred, refined + deferred) and removing the marker
  restores the exact prior state. Deferred entries stay visible — grouped
  separately on the roadmap and web board — `spec defer`/`spec undefer`
  toggle the marker, and a deferred spec never satisfies
  `depends_on`, so dependents remain blocked.
- REQ-045: Users can drive a spec through its full lifecycle with one
  command. `spec flow <id>` plans and runs the remaining stages — refine,
  accept, apply, review — from the spec's current state, resolving each
  stage's configured agent role and reusing the existing per-stage gates
  (pre-accept/pre-apply skills, placeholders, verify, acceptance and
  drift review). It stops at the first failed stage, prints a stage plan
  up front, confirms once before spending agent runs, and resumes
  naturally on re-run because stages are gated by current spec state.
  Flow advances to `implemented` only after verification. Review skips an
  empty diff and reports findings as a failure with a report path by
  default. An opt-in severity policy allows only unambiguously low-only
  findings to pass, with a warning and the findings verdict and report path
  still visible. Bounds (`--from`, `--to`) and a read-only plan and prompt
  preview (`--print`) are supported; commit stays a deliberate separate step.

## Architecture

Single Go binary. `store.go` loads and creates specs; frontmatter parsing
and writing lives in `internal/spec/frontmatter.go` (root `frontmatter.go`
re-exports it); `commands.go` implements CLI commands;
`agent.go` resolves and runs agent CLIs; `web.go` serves the web UI with
embedded assets; `facts.go` manages facts. Configuration merges
`~/.config/spec/config.yml` with the repo's `.spec/config.yml`.
