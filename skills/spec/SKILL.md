---
name: spec
description: Spec-driven development with the `spec` CLI — how to work in repos that have a .spec/ directory (project/feature specs, executable tasks, ADRs, REQ traceability, verify)
allowed-tools:
  - read
  - exec
  - grep
  - glob
  - edit
---

This repository is spec-managed (has a `.spec/` dir). Specs are markdown files
with YAML frontmatter (id, type, status, depends_on) under `specs/`.

## Layout

- `specs/project/` — project spec(s); own the `REQ-xxx` requirement ids
- `specs/features/` — feature specs; reference REQs they implement
- `specs/tasks/` — transient executable work items (`TASK-xxx`)
- `specs/adr/` — architecture decision records
- `specs/imported/` — imported docs
- `specs/inbox/` — untyped ideas (`IDEA-xxx`, statuses new/refined/discarded);
  not specs yet — never applied; refined ones show on the board as "ready"
- `specs/archive/` — archived specs (same layout; `spec archive`/`unarchive`):
  deprecated/rejected specs and discarded ideas. History — read them for
  context, but they may be outdated; never implement them, and trust
  live specs and the code where they differ
- `.spec/config.yml` — agent, statuses, `verify:` commands
- `.spec/facts.yml` — public project facts, referenced in specs as `{fact:key}`
- `.spec/secrets.yml` — gitignored credential values, referenced as `{secret:key}`
- `.spec/reminders.yml` — recurring obligations (cadence + `last_done`),
  managed by `spec remind`; due items show in `spec status`, `spec check`,
  and your prompt context

## Workflow

1. **Orient first**: run `spec advise` for a read-only next-action
   recommendation when you need orientation. Use `git status --short` for
   raw worktree and index status, `spec diff --short` for a quick spec-aware
   diff for people or `spec diff --json` for automation, and
   `spec status --json` for repository and spec health (spec counts,
   REQ→feature coverage, due reminders, configured agent). Read the project
   spec's Requirements section. Treat advice as a mechanical starting
   point, not business priority.
2. **Track behavior changes in a spec before implementation.** Run
   `spec search <topic>`. Update the governing PROJ/FEAT spec, or create a
   feature spec if the behavior is new and has no spec. Record the behavior
   and how to verify it. A TASK records the work and names the affected
   spec in its Spec Impact section.
3. **New behavior** → `spec new feature <title>` (or `spec draft feature
   <title>` for an LLM/heuristic draft) — specs are mandatory: no behavior
   change ships without a spec describing it. Set status
   `proposed`/`accepted` per repo convention. For writing craft (separating
   problem/requirements/design/acceptance, verifiable criteria, scope), see
   `spec help writing`; keep `Addresses:` (REQ traceability) distinct from
   `covers:` (drift coverage). Use `spec new task [--kind
   bug|refactor|migration|investigation|chore] <title>` for fixes,
   investigations, refactors, migrations, or chores. Record the problem,
   plan, spec impact, acceptance criteria, and outcome. If the task changes
   behavior, create or update a PROJ/FEAT spec in the same change. Use
   `spec done [--result <text>] TASK-xxx` for work completed outside
   `spec apply`; completed tasks are execution history.
   - code violates spec → use a spec-neutral task if you want a reviewed work item
   - spec is wrong/ambiguous → edit the spec, or `spec new adr` if it's a real
     decision
   - bug exposed a missing requirement → add the REQ, write a feature spec
   - not sure what it is yet → `spec idea <title>`; `spec refine <IDEA-id>`
     suggests a type (`spec inbox refine` batch-refines raw ideas). Clear a
     large inbox with `spec inbox triage`: it walks active ideas in ID order
     with context and advisory similarity hints, offering promote, discard,
     mark-duplicate, skip, or quit; mutations confirm unless `--yes`,
     and `spec inbox triage --json` gives a deterministic read-only report.
     Then `spec promote <IDEA-id> [project|feature|task|adr]`
     (defaults to the suggestion; deletes the idea; the new spec gets
     `promoted_from`). Promotion is ALWAYS `spec promote` — never hand-set
     `status:`/`promoted_to:` on the idea file; `spec validate` rejects
     statuses outside `idea_statuses:`
4. **Feature specs** must reference existing `REQ-xxx` ids on the
   "Addresses:" line — features citing undefined REQs fail `spec validate`.
   Multi-phase work: status is lifecycle truth, not percent complete. Split
   work into separate feature specs when each phase ships distinct behavior;
   name specs by capability rather than "phase N" and order them with
   `depends_on`. Keep one feature spec when phases are only internal
   implementation order, using implementation notes, acceptance checklists,
   or task objects for execution; the feature becomes `implemented` only when
   the behavior it describes exists. A custom status such as `in_progress`
   may show active execution, but must never mean partially implemented.
5. **After implementing**: set frontmatter `status: implemented`, then run
   `spec validate`, `spec check`, and `spec verify`.
6. **Keep specs current.** Implemented project and feature specs describe the
   current system. If your change alters behavior another
   spec describes, update that spec's text in the same change (don't change
   its status). If a spec no longer describes the system at all, mark it
   `deprecated` — don't leave it silently stale. Accepted ADRs are the
   exception: don't edit their original sections — add a dated entry under
   `## Corrections` at the end (or, if the decision itself changed, write a
   new ADR that supersedes it).
7. **Check for drift.** `spec drift` lists specs whose `covers:` files
   changed since they were last updated. Each changed file is labeled
   `explicit` (in `covers:`) or, when evidence is strong, `inferred` — an
   uncovered file that repeatedly travels with the spec. Inferred entries are
   advice, not staleness, so they never hide explicit drift. Before finishing,
   fix any your work made stale; if a flagged spec is still accurate,
   `spec verified <id>`. Commit spec updates together with the code they
   describe.
   **Never shrink `covers:` to silence a flag** — coverage lists what the
   spec *describes*, not what changed lately; an accurate spec gets
   `verified`, not decoupled.
   `spec covers --infer` ranks candidates by co-change evidence: strong
   (≥2), moderate (the newest spec-touching commit), weak (an older single
   co-change). Bare `--infer` writes only strong evidence into empty coverage
   and suggests moderate/weak ones; `spec covers --infer <id>` writes that
   spec's full inference. Inferred coverage is a starting point you confirm,
   never a replacement for explicit `covers:`. A spec whose explicit files are
   in sync but which has strong inferred gaps is reported as a `coverage_gap`
   (advice, not drift) in `spec drift` and its JSON, never auto-adopted.
8. **Commits and pushes enforce it.** A spec-managed `pre-push` hook rejects pushes that
   change files outside `specs/` without a spec update; a `commit-msg`
   hook rejects uncovered, unattested commits once the message is available;
   a `pre-commit` hook runs the repo's `pre_commit:` checks (lint,
   format — `spec precheck` runs them standalone; `SPEC_SKIP=1` bypasses).
   `spec push` pushes the branch after running the same coverage gate
   in-process — no hook or bash needed. Repo config `push_on_commit: true`
   makes `spec commit` run that push automatically after each commit;
   `push_command:` redirects the target (`{ref}`/`{branch}` placeholders).
   Push output streams through, and successful confirmations name the
   source, target, and remote when the command is parseable.
   Before `spec commit`, run `spec diff` for read-only, offline orientation.
   It reports governing `covers:` matches, task-only and uncovered paths,
   whether a project or feature spec changed, and which covering specs
   changed for each covered file. An unrelated spec update can satisfy the
   broad presence signal without satisfying per-file correlation. Check
   that the update actually governs the changed behavior; the report is
   advisory and `spec commit` enforces the workflow. Use `--staged` for the
   index, `--base <ref>` for committed changes in `<ref>...HEAD`, `--json`
   for automation, and `--patch` or read-only `git diff` for detailed
   inspection. Detailed human output compacts long shared-coverage lists;
   use `--json` when automation needs every covering or execution ID.
   `--short` shows one status letter and quoted path per line, with coverage
   and updated covering IDs. Its `ready`/`blocked` footer is advisory, not
   a prediction of commit success; `blocked` still exits successfully.
   Use `--short` instead of, not with, `--json` or `--patch`. Use an
   exemption or spec-neutral subject only for spec-neutral work.
   Independently confirming that an implemented spec's acceptance criteria
   are actually met is `spec acceptance <id>` (or the post-apply pass
   controlled by `acceptance_review: ask|auto|off`). It runs on the review
   agent class and records an advisory `satisfied|unsatisfiable|failed`
   verdict; it never rewrites code or unsets `implemented`, and exits
   nonzero on a non-satisfied verdict so CI can gate on it.
   In a spec-managed repo, never mutate repository state with raw git
   commands: do not run `git add`, `git commit`, or `git push`.
   `spec commit` and `spec push` are the supported mutation interfaces because
   they carry the version stamping, checks, coverage attestation, and hook
   contract with them. Read-only inspection such as `git status`,
   `git diff`, and `git log` remains legitimate when you need orientation;
   the prohibition is on mutation. Use conventional-commit subjects
   (`feat:`, `fix:`, `docs:`, `chore:`, …). The hook accepts a
   non-`feat:` prefix or a
   `Spec-Exempt: <reason>` trailer as attestation for spec-neutral work
   (`--exempt` adds one). A configured agent writes the message by
   default — `--agent` is the explicit form, `commit_agent: false` or
   `--no-agent` falls back to the offline summary. `feat:` — and
   anything unlabeled — requires a `specs/` change in the same commit
   when it changes files outside `specs/` and `.spec/`, unless exempt.
   `SPEC_SKIP=1 git push` is a raw-git escape hatch, and
   `spec push --force` is the one-shot `spec push` bypass — use neither
   unless the user explicitly directs a bypass.
9. **Hooks are generated, repo-overridable integration.** Spec manages
   three built-in git hooks: `pre-commit` runs the repo's cheap
   `pre_commit:` checks through `spec precheck`; `commit-msg` blocks
   uncovered, unattested commits; and `pre-push`
   enforces the spec-coverage gate. Repo-owned hook sources live in
   `.spec/hooks/<git-hook-name>` and are committed. A same-named file
   replaces the corresponding built-in hook wholesale — it inherits none
   of the built-in behavior, not even `SPEC_SKIP`, so a replacement
   `pre-push` must invoke `spec hook pre-push` itself if coverage should
   remain, a replacement `commit-msg` must pass its message-file argument
   to `spec hook commit-msg "$1"`, and a replacement `pre-commit` must
   invoke `spec precheck`. Other valid
   hook names add repo hooks (for example `post-checkout` or
   `prepare-commit-msg`). Installed hooks are copied snapshots in git's
   hooks dir, not live links into `.spec/hooks/`; after editing or pulling
   hook sources, run `spec sync` to activate them. A null-device
   `core.hooksPath` (`/dev/null` or Windows `NUL` forms) means hooks are
   disabled: sync installs nothing and status/check report enforcement as
   inactive.
10. **Releases are stamped, not numbered.** A `VERSION` file at the repo
   root opts the repo in: `spec commit` refreshes the
   `<major>.<yy>.<mm>-build-<ddhhmm>` stamp on every commit, and
   `spec release` (clean tree) stamps a VERSION-only `chore: bump`
   commit, pushes, and tags `v<stamp>` — the tag drives the release
   workflow. Bump the major by editing VERSION (`--major N` forces it);
   `version_stamp: false` manages VERSION by hand, and `release: true`
   in repo config is the second opt-in — without it `spec release`
   refuses, so stamping never implies releasing.

## Rules

- **Specs are mandatory.** Every change that adds or alters behavior must
  be described by a spec in the same change — a new feature spec, or an
  update to the existing spec that covers it. The only exception is a fix
  that restores behavior a spec already documents.
- Statuses come from `.spec/config.yml` (`statuses:`); default lifecycle is
  draft → proposed → accepted → implemented (plus deprecated/rejected).
  `spec defer <id> [reason...]` parks a spec or inbox idea with a separate
  `deferred: true` marker; `spec undefer <id>` removes it without changing
  status. Deferred entries stay visible on the roadmap and web board but
  are excluded from readiness, the in-flight queue, and default inbox
  triage and batch refinement. Deferred ideas can still be promoted
  explicitly. Deferral does not make an entry done or archivable.
- Declare prerequisites with `depends_on:` frontmatter (not loose
  related-to references). `spec roadmap` uses direct dependencies to show
  ready versus blocked work, `spec graph` shows the raw graph, and
  `spec validate` fails on unknown ids and cycles. Satisfaction is
  type-aware: implemented unarchived projects/features, implemented tasks
  (even when archived as execution history), accepted unarchived ADRs, and
  active unarchived imported documents. Deferred specs never satisfy dependencies.
- **Imported documents can track their source.** `spec import` records a
  SHA-256 of the source and body; `spec check` warns (advisory, never fails)
  when a tracked, unfrozen import's source changed or vanished. Use
  `spec import --snapshot` or `spec imported freeze <id>` for intentional
  snapshots, `spec imported unfreeze <id>` to resume tracking, and
  `spec imported refresh [--force] <id>` to re-read the source while keeping
  the spec id (it refuses detected local edits without `--force`).
  `spec imported check [--json] [id…]` reports state and exits nonzero on
  stale or missing sources. Untracked imports are never flagged.
- **Cross-repo prerequisites** use `depends_on: ["alias:SPEC-ID"]` to name
  work in another local spec-managed repo (e.g. `ts-engine:FEAT-020`). The
  alias resolves offline from `repo_aliases: [alias=/path]` or the local
  repo registry (by directory basename). `spec roadmap` shows these as
  `external` blockers, `spec graph` as `external` nodes, and `spec check`
  warns when unresolved — never fails, and `spec validate` accepts them
  without an upstream checkout. Edges are read-only and one-way.
- **Prefer `--json` when you are the consumer.** When the output is for your
  own reasoning rather than to show the user, pass `--json` to `spec status`,
  `spec ls`, `spec inbox`, `spec drift`, and `spec roadmap` and parse the
  object instead of scraping aligned tables; `spec advise --json` and
  `spec diff --json` already work this way. All follow one contract (ADR-006):
  one object per success, snake_case keys, deterministic order,
  repo-relative slash paths, arrays (never `null`) for lists, a self-describing
  echo of the selection, and diagnostics on stderr with a nonzero exit (no
  partial success object). `spec graph --format json` is the same shape
  (`--format`, not `--json`). Prefer the human form only when the user is
  reading the output directly or it is going into a committed doc; never parse
  the tables. `spec drift --json` keeps `files` as the explicit changed
  files that define staleness and adds `explicit_files` and `inferred_files`
  for provenance, plus a separate `coverage_gaps` array for inferred-only gaps.
  Provenance is scoped: only spec-touching commits are expanded for inference,
  and "changed since checkpoint" is a single cached range diff, so drift cost
  tracks spec activity, not whole-repo history.
- **Treat `spec check` lint warnings as signals, not failures.** Semantic
  lint (advisory, never failing) flags empty required sections, unchecked
  acceptance criteria on `implemented` specs, and `implemented` specs whose
  `depends_on` is unsatisfied. Fix the underlying spec; if a finding is
  intentional, suppress that rule with `lint_ignore:` in config or the
  spec's frontmatter (rule names or `all`) rather than disabling the check.
- Never invent definite values (domain, phone, company name) — use
  `{fact:key}`; add missing facts with `spec fact set key value`.
- Repo-owned skill sources live in `.spec/skills/` (tracked). Generated
  skill targets such as `.agents/skills/`, `.claude/skills/`, and
  `skill_targets:` are install output and should stay untracked. `spec check`
  and `spec sync` warn if installs are tracked; fix with
  `spec skill diff <name>` then `git rm -r --cached <paths>`, keeping
  `.spec/skills/` tracked. The warning never edits the index.
- `spec trace` shows REQ→feature coverage.
- Recurring obligations live in `.spec/reminders.yml` — committed shared
  state, not spec statuses (a recurring task never finishes — it resets).
  Inspect them with `spec remind` or `spec remind list`; entries show DUE,
  cadence, last-done date, and any linked spec. New entries start due.
  When a spec mandates periodic work, register it with
  `spec remind add <title> --every <7d|30d|weekly|monthly|quarterly|yearly>
  [--spec <id>]`, linking the mandating spec when applicable. Day forms
  such as `7d`/`30d` are elapsed-day cadences; `weekly`, `monthly`,
  `quarterly`, and `yearly` are calendar periods. After doing the work,
  mark it `spec remind done <id>`; remove obsolete entries with
  `spec remind remove <id>`. Reminder mutations are repo changes to include
  in the normal `spec commit`. `spec status`, `spec check`, `spec advise`,
  and agent context surface due reminders. Due reminders are real repo
  obligations — do the task or flag it to the user, never ignore it.
- `spec flow <id>` is the single-command path through refine (when needed),
  accept, apply, and working-tree review. Preview with `--print`; approve
  the whole plan with one confirmation or `--yes` (required in scripts).
  Use `--to accept` to stop before implementation, `--to apply` to omit the
  final diff review, and `--from <stage>` for an explicit restart. Fix the
  first failed stage and rerun; review findings include a report path.
  Flow does not commit, and `--force` only allows a deferred target.
  `--review-findings=severity` lets flow continue when the review report
  holds only well-formed low findings — medium/high, malformed, or
  contradictory reports (a clean verdict over finding headings) still fail
  closed; the default `stop` policy is unchanged.
- `spec apply <id>` runs the configured agent on an accepted/proposed project,
  feature, or task. With no ids it targets accepted projects, features, and
  tasks and asks first (`--yes` to skip, required when non-interactive).
  `pre_apply_skills: [name]` runs each skill's `pre-invoke.py` once before
  execution prompts are built (`spec-ready` is globally distributed and needs
  no `skills:` entry); hooks get `SPEC_REPO_ROOT`,
  `SPEC_APPLY_TARGETS`, and `SPEC_SKILL_DIR`, and hook failure stops apply.
  `spec apply --print` outputs the prompts without running hooks;
  `spec apply --worktree <id>` runs one target in a temporary clean git
  worktree and imports only a successful diff.
- Every `spec apply` run records a gitignored journal entry under
  `.spec/apply-journal/` (agent, model, prompt hash, timing, changed files,
  outcome). Use `spec apply log [--json] [target]` to see history and
  `spec ps` to spot a spec whose last apply failed. The journal is debug
  history — it does not resume work — and never stores prompts.
- `spec advise` is read-only orientation: it inspects validation/check
  state, git dirtiness, drift, dependency-ready accepted work, due
  reminders, placeholders, and refined ideas, then prints one deterministic
  baseline recommendation with evidence and the exact command. It never
  edits files, runs hooks or `verify:`, or executes the recommendation.
  `--all` shows implementation/maintenance/triage lanes; `--json` emits the
  deterministic snapshot; `--agent` requires agent interpretation;
  `--no-agent` forces deterministic output. Global integration failures are
  environment advisories, not primary repository work.
- `spec check` audits repository and user-level integrations; use
  `--repo` or `--global` only when isolating which side is stale.
- `spec audit` runs the configured `audit:` list as health checks and
  reports PASS/WARN/FAIL per command; `spec probe` runs the `probes:` list
  as plain status commands — it streams each command's output in order and
  reports exits and timeouts without judging them. Both run commands from
  the repo root with the `agent_timeout` bound, and a timeout or interrupt
  kills the command's whole process group — backgrounded helpers do not
  leak past the deadline.
- `spec review [--staged|--base <ref>] [id...]` is an advisory agent code
  review of working-tree changes, grounded in the acceptance criteria of
  the specs those changes implement or affect plus `.spec/patterns/`
  conventions. With no ids it infers relevant specs from `covers:` overlap —
  inference is a hint, and uncovered changes are reported as weaker ground.
  A completed review writes the full report under `.spec/tmp/` as a
  scope-named `REVIEW_<ids>.md` file; stdout stays concise with the scope,
  report path, and verdict. Pass that report file to a follow-up harness
  instead of copying the review through the conversation. The report is
  transient handoff state: do not delete it before the follow-up harness has
  consumed it. If applying findings changes code, rerun `spec review` before
  declaring the review cycle complete. A successful `spec commit`
  automatically removes pending `REVIEW_*.md` reports because it commits the
  whole reviewed working tree, so finish the harness handoff before
  committing. Manual removal is only for review work abandoned without a
  commit. `.spec/tmp/` is ignored, so reports are never commit content.
  Exit codes: 0 clean, 1 findings, 2 operational failure. It
  uses the `review` agent class (`review_agent`/`agents.review.*`, base
  fallback) and never runs automatically in commit, push, or verify flows —
  invoke it before committing nontrivial work.
- `spec accept <id>…` marks specs accepted — the human approval bare
  `spec apply` (no ids) consumes. Refine first, read the result, then
  accept; acceptance isn't something the agent does to its own output.
  `pre_accept_skills: [name]` runs each skill's `pre-invoke.py` once for
  transition candidates before validation; hooks get `SPEC_REPO_ROOT`,
  `SPEC_ACCEPT_TARGETS`, and `SPEC_SKILL_DIR`, and hook failure stops all
  status writes for that accept invocation. Accept and apply refuse specs
  that still carry template placeholder lines (bare TODO markers, TODO hint
  lines, checkbox stubs) after any hook edits — fill in every section before
  approval; drafts are exempt working space, and `spec check` warns about
  placeholders in later statuses.
- `spec apply` succeeds only if the spec's status reaches `implemented` and
  `verify:` passes — so when applying a spec, set its status to
  `implemented` only once the work is really done.
- A spec's type is fixed at creation (it sets id prefix and directory);
  `spec validate` fails on mismatches. To change type, create a new spec.

## Managed creation guide

Run `spec sync` to refresh the creation guide in `AGENTS.md`. Keep
repo-specific instructions outside the `spec:creation-guide` markers.
Use `spec sync --all-repos` to sync registered local repositories in one run.

## Repository spec templates

- Run `spec new <type> <title>` directly to create a spec. The CLI uses the
  built-in template when the repo has no override. Create an override only
  when asked to customize the repo's spec format.
- An existing `.spec/templates/project.md`, `feature.md`, `task.md`, or
  `adr.md` overrides its type for CLI and web creation, feature drafting,
  and idea promotion.
- Write the Markdown body without YAML frontmatter. Use `# {{.Title}}`
  for the title and retain the sections required by `spec validate`.
- Promotion inserts idea notes at the start of the first level-two section in an override, or appends
  them if there is no such section.

## Facts and credentials

Use `spec fact set --secret <key> <value>` to store credentials in
`.spec/secrets.yml`. Use `spec fact set --secret --global <key> <value>`
to create or rotate a user-level credential in `~/.config/spec/secrets.yml`,
and `spec fact link <key>` in each repository that needs access;
`spec fact unlink <key>` removes the link and `spec fact list --global`
shows the global keys with masked values. A repository cannot `set` or
`unset` a linked key — rotate it with `set --secret --global` instead —
and a repo-local secret shadows a linked global key of the same name.
There is no `unset --global`; remove the line from
`~/.config/spec/secrets.yml` directly. Keep credential values in these
secret stores. In a spec, `{secret:key}` stays literal. Agent context
lists secret key names, and `spec fact list` masks secret values,
labeling each secret as repository-local or linked global. Retrieve the
credential where it is needed using `spec fact get <key>` or an
environment variable granted to the agent. `spec check` audits both
types of reference and warns about possible credential leaks. Secrets
are protected by file permissions only: anything that can run
`spec fact get` can read them, so grant agents credentials via
`agent_env:` rather than letting them fetch freely.

`spec fact discover [--yes]` scans the repository for project values —
through the configured agent when available, heuristics otherwise —
seeds `{fact:key}` references found in specs, and proposes candidates,
routing credential-looking values to the secret tier. Review the
proposals before accepting; `--yes` writes them without prompting.

A nonempty `agent_env:` list grants variables to agents launched by spec
alongside essentials such as `PATH`. List `NAME` to pass through an exported
variable or `NAME=key` to inject a secret fact. An unset or empty list allows
full inheritance. Skills installed into other tools receive those tools'
environments.

## Gotchas

- `spec tui`, `spec web`, and `spec edit` are interactive: they attach the
  terminal (configured dashboard, browser server, `$EDITOR`) or wait on a
  person. Agents should not run them; read `tui:`/`web_*` config or the
  spec files instead.
- `spec verify` runs `verify:` commands as plain argv — no shell, so no
  pipes/redirects/globs; wrap those in a script. Quotes group arguments
  (`sh -c 'a b'`).
- Every config list key accepts `[a, b]` flow form or an indented
  `- item` block list (global and repo files, `agents.*` blocks too);
  malformed lists are `file:line` errors, never silently ignored. Only
  `verify:` also accepts structured `command:`/`paths:` entries.
- All commands must run inside a spec-managed tree (`.spec/` is found by
  walking up from cwd — `spec init` creates it).
- `spec sync` regenerates repo integration state: skill installs,
  generated pointers/ignores, and resolved git hooks. Hooks layer embedded
  defaults with repo-owned sources in `.spec/hooks/` (see workflow item 9):
  a same-named file replaces a default wholesale, and other valid hook
  names add repo hooks. Installed hooks are copied snapshots, never live
  links into the working tree. Use `spec sync --global` for user-level
  skill installs. `spec skill sync` remains the compatibility spelling.
- `spec sync` installs skills as symlinks to their source — repo
  skills link to `.spec/skills/`, library skills to
  `~/.config/spec/skills/` — so harnesses always see current content.
  The managed operational `spec`, `spec-ready`, `patterns`, and `red-team`
  skills have physical sources at `~/.config/spec/skills/<name>` and install only into
  user-level agent skill dirs, not every repo. A compatible binary refreshes
  verified managed state; use a repo fork instead of editing these copies.
  `spec-ready` supplies an optional readiness gate; enable it per repo with
  `pre_apply_skills: [spec-ready]`, `pre_accept_skills: [spec-ready]`, or both.
  `red-team` is an opt-in design gate for feature and ADR candidates, not
  tasks, other types, or implemented/archived specs. It uses the review agent
  (base fallback), reports findings against spec sections, and does not edit
  specs. Critical findings and setup failures block; high/medium/low findings
  warn. Enable both checks with `pre_accept_skills: [spec-ready, red-team]`:
  structural readiness and adversarial design review are complementary.
  Remove `red-team` from the effective list to disable it; `pre_accept_skills: []`
  overrides an inherited list entirely. `spec check` and `spec sync` warn
  when an installed skill ships `pre-invoke.py` but is in neither
  `pre_apply_skills:` nor `pre_accept_skills:`. `--global` uses global
  installs and config only. This is advisory; use
  `lint_ignore: [dormant-skill-gate]` if the gate is intentionally dormant.
  `patterns` maintains the repo-local `.spec/patterns/` workflow; pattern
  topics belong in `.spec/patterns/README.md`, not the managed skill payload.
- Global sync (including after `spec update`) and `spec check --global` audit
  desired skill paths in configured global targets and installs recorded in
  `skill-ownership.json`, even in former targets. They ignore unrelated
  harness-local skills. If a local install blocks a desired path or a
  recorded install changed, inspect the reported path; `--force` won't
  override ownership checks.
- `spec skill` lists enabled skills (with descriptions) plus `local`
  dirs spec didn't install; `spec skill library` is the vault listing —
  entries only become harness-visible via `spec skill use` (repo) or
  `use --global` (baseline). `spec skill which <name>` shows the resolved
  source and `spec skill diff <name>` diffs installed copies against it.
- `.spec/config.yml` documents every key; regenerate it with
  `spec config init repo --force`.
