# spec

Offline-first specification management CLI written in Go (stdlib only, no
dependencies). Manages project specs, feature specs, executable tasks, and ADRs as Markdown
files with frontmatter under `specs/`.

## Install

```bash
go build -o spec .
```

## Tasks and feature specs

Run `spec help new` for a quick guide to creating project specs, features,
bug and chore tasks, ADRs, and ideas. `spec help writing` teaches the craft
that structure can't check — separating problem/requirements/design/acceptance,
writing verifiable criteria, choosing scope, and keeping `Addresses:` (REQ
traceability) distinct from `covers:` (drift coverage).

Use `spec new task --kind bug "Fix validate panic"` for a bug fix,
investigation, refactor, migration, or chore (the default kind is `chore`).
Tasks live in `specs/tasks/` as `TASK-xxx` records with Problem, Plan, Spec
Impact, Acceptance Criteria, and Outcome sections. Refine and accept a task
before adding it to the approved execution queue, or apply a proposed task
explicitly with `spec apply TASK-xxx`. For work completed outside `spec apply`,
use `spec done` with task or feature IDs, for example
`spec done --result "fixed malformed input" TASK-xxx` or `spec done FEAT-xxx`.
It marks them implemented and records completion metadata. Unchecked feature
acceptance criteria produce a warning without blocking completion.

Use project and feature specs to describe durable behavior. For spec-neutral
work, say so in the task's Spec Impact. If a task changes behavior, create
or update the relevant PROJ/FEAT spec in the same change. Implemented tasks
remain searchable execution history and can be archived without force.

If `spec-ready` is enabled, a feature needs nonempty `covers:` frontmatter
before apply (or before accept when enabled as a pre-accept hook). List the repository-relative paths you expect to change,
including direct tests and relevant docs or templates. `spec refine <id>` can
add those paths before implementation; you can also edit `covers:` yourself.
The estimate can include files that don't exist yet. Apply can add changed
implementation files later, and routine refinement leaves implemented
coverage alone.

## Run one spec through its lifecycle

`spec flow FEAT-123` prints the plan and asks once before running the
remaining stages: refine if needed, accept, apply, and review. Use
`--to accept` to stop before implementation, `--to apply` to skip the final
working-tree review, or `--from <stage>` to choose where to start. Use
`--print` to preview prompts from the current tree without running agents
or hooks, and `--yes` to approve in scripts. Plan approval also covers
configured post-apply acceptance review and drift rewrites.

Flow stops at the first failed stage. Fix the problem and rerun: failed
verification leaves the spec eligible for apply, and an implemented spec
resumes at review. Review findings fail the command by default and print
the report path; a clean tree skips review. With `--review-findings=severity`,
unambiguously low-only findings print a warning, the findings verdict, and
the report path but do not fail flow. Use `--force` only to include a deferred
spec. Flow never commits; run `spec commit` separately when ready.

## Before committing

Run `spec diff` to check whether your changes include a governing project or
feature spec update. The report shows explicit `covers:` matches; a task
match is execution coverage, not governing coverage. For covered files, it
also shows which covering specs changed in the same diff and aggregates how
many covered files have such an update. An unrelated spec update can satisfy
the broad presence signal without correlating to a particular file. Both
signals are only mechanical aids: check that the update actually describes
the changed behavior. `spec commit` enforces the workflow; findings from
`spec diff` are advisory. Use `git status --short` for raw Git status,
`spec diff --short` for a compact spec-aware view, or `spec diff --json`
for automation. The short view's `ready`/`blocked` footer is advisory;
`spec status --json` reports repository and spec health instead. Use
`spec diff --patch` or read-only `git diff` for detailed patch inspection,
and `spec review` for agent review.

## Targeted verification

Use `spec verify` as the final gate. For faster feedback during a change,
opt in to targeting by mixing plain commands with `command`/`paths` entries
in `.spec/config.yml`:

```yaml
verify:
  - spec validate
  - command: go test ./internal/parser/...
    paths: ["internal/parser/**"]
  - command: go test ./internal/web/...
    paths: ["internal/web/**", "web/**"]
```

- `spec verify <id>` uses the spec’s `covers:` paths and patterns. Checks
  with overlapping patterns run; checks also run when overlap can’t be ruled out.
- `spec verify --changed` matches staged, unstaged, and untracked non-ignored
  paths, including deleted paths and both sides of renames. It needs a Git
  working tree. Use either an ID or `--changed`, not both.
- Use repository-relative, slash-separated patterns in a nonempty `paths:`
  list. `*` matches within a component, `?` matches one non-separator
  character, and a whole `**` component matches zero or more components.
  Absolute paths and `.` or `..` components are rejected.
- Plain commands always run, including in targeted mode. No input paths
  or no mapped match triggers a warning and a full run. Checks run in
  configured order, and commands still use argv with no implicit shell.
- A repo `verify:` replaces the global list. No config migration is required.
  `spec apply` (unless `--no-verify`), `spec commit --verify`, and
  `spec done --verify` still run the full list. `pre_commit:` and
  `spec precheck` are unchanged.

## Commands

| Command | Description |
| --- | --- |
| `spec init [--preset <name> [--include-risky] [--force]]` | Initialize spec management in a repository (seeds `AGENTS.md`, `CLAUDE.md`, installs repo-scope skills into the repo's agent skill dirs, seeds the managed global `spec`, `spec-ready`, `patterns`, and `red-team` skills at user level, and installs spec hooks: `pre-commit` runs the repo's `pre_commit:` checks; `pre-push` requires a `specs/` change in any push that touches other files — attested per commit by a non-`feat:` conventional-commit subject or a `Spec-Exempt: <reason>` trailer; `SPEC_SKIP=1 git push` is the bypass). With `--preset`, also applies a built-in preset and scaffolds its files — `orbit`/`orbit-vite` write `scripts/deploy.sh` and add `orbit_dest`/`orbit_sources`/`orbit_stamp` fact hints; existing files are kept unless `--force`) |
| `spec idea <title>` | Capture an untyped idea in the inbox (`specs/inbox/`) — decide the type later |
| `spec inbox [--all] [--paths] [--json]` | List inbox ideas (id, status, suggested type, title, path); `--all` includes discarded and archived. `--json` emits the ADR-006 machine-readable form |
| `spec inbox refine` | Batch-refine raw active inbox ideas serially with the configured design agent; skips already-refined ideas, excludes discarded, archived, and deferred ideas, continues after individual failures, and exits nonzero if any refinement fails |
| `spec inbox triage [--json] [--yes] [IDEA-id…]` | Walk active, non-deferred ideas in ID order with context and advisory similarity hints, choosing promote, discard, mark-duplicate, skip, or quit. Mutations confirm unless `--yes`; `--json` emits a deterministic read-only report with similar IDs and groups |
| `spec promote <IDEA-id> [project\|feature\|task\|adr] [--force]` | Turn an idea into a spec (defaults to its suggested type); the idea's notes go into the first section, `depends_on` references are updated, and the idea file is deleted |
| `spec demote <SPEC-id>...` | Return a draft/proposed/accepted spec to the inbox as a refined idea (`demoted_from:` stamped, dependents' `depends_on` rewritten; a promoted spec's original IDEA id is restored if free). Implemented and deprecated/rejected specs refuse |
| `spec discard <IDEA-id>…` | Mark ideas discarded (kept, hidden in the inbox) |
| `spec defer <id> [reason...]` | Park a spec or inbox idea without changing its status |
| `spec undefer <id>` | Remove the deferral marker and reason |
| `spec archive <id>… [--force]` | Move specs that are no longer valid (`done_statuses`: deprecated, rejected) plus discarded ideas and implemented tasks to `specs/archive/<type dir>/`, stamped `archived:`. Implemented project and feature specs need `--force` by default. Archived specs keep their ids and stay searchable and traceable, but leave the board, inbox, `status` counts, `roadmap`, and `apply` |
| `spec unarchive <id>…` | Move archived specs back |
| `spec new project\|feature\|task\|adr\|idea [--kind <kind>] <title>` | Create a specification, task, or idea; task kinds are `bug`, `refactor`, `migration`, `investigation`, `chore` |
| `spec done [--verify] [--result <text>] <id>…` | Mark completed tasks or features implemented, recording `completed:`, `commit:`, and optional `result:` and Outcome |
| `spec bootstrap` | Generate a project spec from an existing repo |
| `spec import [--snapshot] <file>` | Import existing documentation, recording a source path plus SHA-256 of the source and body. `--snapshot` marks it a frozen snapshot. |
| `spec imported check [--json] [id…]` | Report imported-document freshness: `fresh`, `stale`, `missing`, `frozen`, or untracked; exits nonzero on stale/missing |
| `spec imported freeze\|unfreeze <id>…` | Treat an import as an intentional snapshot (no freshness warnings) or resume tracking |
| `spec imported refresh [--force] <id>…` | Re-read the recorded source into the spec, preserving id/metadata; refuses detected local edits unless `--force` and errors if the source is gone |
| `spec analyze` | Analyze the repository |
| `spec view [--cmd CMD] <id>…` | Print specs; optionally use an external viewer |
| `spec search <query>` | Search specifications |
| `spec validate` | Validate specs (sections, ids, links, requirements) |
| `spec export [file.json]` | Export metadata as JSON |
| `spec roadmap [--inventory] [--json] [file.md]` | Show active work as ready to advance or blocked by unsatisfied direct dependencies; refined ideas appear as ready to promote, and parked entries appear under Deferred. `--inventory` writes the legacy status-grouped inventory. `--json` emits the ADR-006 machine-readable form (stdout only) |
| `spec advise [--agent\|--no-agent] [--all] [--json]` | Read-only orientation: builds a cheap deterministic snapshot, recommends one next action with evidence and an exact command, shows implementation/maintenance/triage lanes with `--all`, and optionally asks the configured agent to interpret the bounded snapshot. Never runs hooks, `verify:`, tests, or the recommended command |
| `spec graph [--format text\|mermaid\|dot\|json] [--edges KIND]... [--impact FILE\|ID]` | Spec relationship graph. `--edges` selects derived edges: `deps` (default, `depends_on`), `covers`, `reqs` (feature → project by REQ), `facts` (`{fact:key}` uses), or `all`. `--impact` reports specs a file or id affects, following dependents transitively. Nothing is stored; the graph is rebuilt from existing frontmatter and prose |
| `spec trace` | Requirements traceability matrix (REQ → features) |
| `spec draft feature <title>` | Generate a feature draft (LLM agent if configured, else heuristic) |
| `spec refine <id> [--force]` | LLM agent rewrites an existing spec's body in place. Before feature implementation, it can add expected paths to `covers:`. For ideas: fleshes out the notes, records a `suggested_type` (new → refined), and prints the separate promotion command; without an agent, records a keyword-heuristic suggestion only. `--force` refines discarded ideas |
| `spec accept <id>…` | Mark specs `accepted` — the human approval that lets bare `spec apply` (no ids) run them. Configured `pre_accept_skills:` hooks run once for transition candidates before validation; accept refuses specs with unresolved template placeholders after hook edits |
| `spec flow <id> [flags]` | Plan and run the remaining lifecycle stages for one spec. `--from` and `--to` bound the stages; `--print` previews prompts, and `--yes` approves without prompting. Stops on failure; never commits |
| `spec apply [--print\|--yes\|--no-verify\|--no-review\|--worktree\|--force] [id…]` | Run the configured agent to implement specs. Configured `pre_apply_skills:` hooks run once before execution prompts are built; `--print` outputs prompts without running hooks. Named project, feature, and task ids may be accepted or proposed; targets with unresolved template placeholders are refused unless `--force`, and the implicit sweep skips them with a warning. With no ids, run all accepted projects, features, and tasks after a confirmation (`--yes` skips it and applies stale-verdict spec rewrites). Success means the spec reached `implemented` and `verify:` passed (`--no-verify` skips it). Afterwards, specs covering changed files but not updated get a drift review (`--no-review` skips). `--worktree` runs one explicit target in a temporary clean git worktree and imports only a successful diff |
| `spec apply log [--json] [--limit N] [target]` | Show the apply-run journal: recent runs with target, agent, model, timing, changed files, and outcome, newest first (`--limit` caps rows; a bare `target` filters to one spec). Read-only debug history; it does not resume work. `--json` follows ADR-006 |
| `spec role [edit\|refine]` | Print, edit, or improve the repo-local `.spec/role.md` development persona (refine requires an agent) |
| `spec status [--json]` | Summarize repo spec state (counts, coverage, agent, spec-hook state); `spec ps [--json]` prints just the `In flight:` queue of specs not yet done, marking each with its last apply-journal run. `--json` emits the ADR-006 machine-readable form. A configured persona that cannot be found is shown as MISSING |
| `spec sync [--force] [--quiet] [--global\|--all-repos]` | Regenerate spec-managed integration state — repo-scope skill installs, generated `.gitignore`/agent-pointer files, and resolved git hooks (built-in defaults plus `.spec/hooks/` additions/overrides); `--global` refreshes user-level skill installs. `spec skill sync` remains the compatibility spelling |
| `spec diff [--staged\|--base <ref>] [--short \| [--patch] [--json]]` | Read-only pre-commit orientation: reports explicit governing and task coverage (compacting long shared-coverage lists in human output), which covering specs changed for each covered file, uncovered behavior, spec updates, workflow changes, and advisory readiness/correlation counts. Defaults to net working-tree changes including non-ignored untracked files; `--staged` inspects the index and `--base <ref>` inspects committed `<ref>...HEAD`. Use `--short` for one line per path and an advisory footer, `--patch` for the complete patch, or `--json` for automation |
| `spec commit [-m msg] [--exempt R] [--agent\|--no-agent] [--no-check] [--verify]` | Stage all and commit, conventional-commit style; an uncovered commit needs attestation — a non-`feat:` subject or a `Spec-Exempt:` trailer (`--exempt` adds it) — or the commit is rejected; `--agent` asks the configured agent to write the message and pick the attestation from the staged diff (a configured agent is the default; `commit_agent: false` or `--no-agent` overrides); runs the repo's `pre_commit:` checks first (`--no-check` skips; `--verify` also runs the `verify:` list); refreshes `VERSION` when the repo has one (`version_stamp: false` opts out); a successful commit removes transient `.spec/tmp/REVIEW_*.md` review reports |
| `spec push` | Push the current branch to `origin` after running the spec-coverage gate in-process — same rule as the `pre-push` hook, but native (no hook or bash needed); the spec-managed hook duplicate is skipped in the child push so a stale trampoline cannot block it; `SPEC_SKIP=1` bypasses; `--force` both force-pushes and bypasses the gate once; `push_command:` in config redirects the push (`{ref}`/`{branch}` placeholders) — also used by `spec release`; child push output streams through and the confirmation names source, target, and remote when parseable |
| `spec release [--major N]` | Coverage-gate the pending branch, stamp `VERSION`, commit it alone as `chore: bump <stamp>`, push without depending on spec hook trampolines, and tag `v<stamp>` — requires `release: true` in repo config; the tag triggers the release workflow |
| `spec fact [list\|get\|set\|unset\|link\|unlink\|discover [--yes]]` | Manage public and secret project facts (`set --secret <key> <value>`) |
| `spec remind [list\|add <title> --every <period> [--spec <id>]\|done <id>\|remove <id>]` | Track recurring obligations in `.spec/reminders.yml` (`--every`: `7d`, `30d`, … or `weekly`/`monthly`/`quarterly`/`yearly`); `spec status`/`spec check` and agent prompts surface due items |
| `spec check [--repo\|--global]` | Audit fact and secret references, enforce the secrets file ignore rule, fail on stale/missing skill installs, and warn about possible leaks, drift, unresolved template placeholders, semantic lint findings (empty required sections, unchecked criteria on implemented specs, unsatisfied dependencies) in non-draft specs, and changed or missing sources of tracked, unfrozen imports; `lint_ignore:` suppresses lint rules; scope to repository state or user-level skills when needed |
| `spec drift [--review [--yes\|--no-auto-apply]] [--json] [id…]` | List system specs whose explicitly covered code (`covers:` frontmatter) changed since they were last updated or verified; each file is labeled `explicit`, and strong inferred-but-uncovered changes are shown as `inferred` advice without changing staleness — including as `coverage_gaps` when the spec's explicit files are in sync. `--review` asks the agent whether each is really stale: accurate → `verified:` stamp, stale → proposed update applied on confirmation, with `--yes`, or when `drift_review: auto` (`--no-auto-apply` forces confirmation). `--json` emits the ADR-006 machine-readable form with `files` (explicit) plus `explicit_files` and `inferred_files`, and can't be combined with `--review`. Needs git |
| `spec review [--staged\|--base <ref>] [id…]` | Advisory agent code review of working-tree changes (`--staged`: the index; `--base <ref>`: `<ref>...HEAD`), grounded in the acceptance criteria of the specs those changes implement or affect plus `.spec/patterns/` conventions. With no ids, relevant specs are inferred from `covers:` overlap — a hint, not a promise; uncovered changes are reported. Findings cite severity, file:line, and the grounded reference. The full report is written under `.spec/tmp/` as a scope-named `REVIEW_<ids>.md` file; stdout names that file and the verdict rather than echoing the findings. Reports are transient handoff artifacts; a successful `spec commit` removes pending `REVIEW_*.md` files. Exit codes: 0 clean, 1 findings, 2 operational failure. Uses the `review` agent class, falling back to the base agent; never runs in commit, push, or verify flows automatically |
| `spec acceptance [--base <ref>] [--json] <id>…` | Independently review implemented specs' acceptance criteria against the working-tree diff (or `<ref>...HEAD` with `--base`) using the `review` agent class, recording `acceptance`/`acceptance_at`/`acceptance_agent` plus a `.spec/tmp/acceptance/<id>.md` evidence file. Advisory: never rewrites code or unsets `implemented`; exits 0 when all satisfied, 1 on a non-satisfied verdict. `acceptance_review: ask\|auto\|off` (default `ask`) controls the post-apply pass. `--json` follows ADR-006 |
| `spec covers [--infer] [id…]` | Show the files each spec covers; `--infer` fills empty `covers:` from the commits that touched each spec, ranked by evidence: strong (≥2 co-changes), moderate (single newest-commit co-change), weak (older single co-change). Bare `--infer` auto-writes strong only and suggests moderate/weak; naming ids writes their full inference. `spec apply` records covers automatically |
| `spec skill` | List enabled skills with source, install status, and description (repo-owned `.spec/skills/<name>/`, managed library skills (`skills:` in config → `~/.config/spec/skills/<name>/`), the managed global `spec`, `spec-ready`, `patterns`, and `red-team` skills), plus `local` dirs spec didn't install |
| `spec skill library` | The vault — every library entry with its enablement (`enabled (repo|global)` / `not enabled`); nothing there is harness-visible until `use` installs it |
| `spec skill which <name>` | Show the resolved source kind and directory (`library (not enabled)` for library entries not in `skills:`), plus `enabled in:` — this repo, `global skills:`, and registered repos enabling it |
| `spec skill diff <name>` | Unified diff of each installed copy vs its resolved source (`--library`: repo skill vs library entry) |
| `spec skill use\|unuse <name>` | Enable/disable a library skill in this repo (writes `skills:` and installs/removes generated links) |
| `spec skill adopt\|push <name>` | `adopt` forks a managed skill into `.spec/skills/`; `push` publishes a repo skill to the library (`--force` overwrites a differing shared copy) |
| `spec skill new\|edit\|view\|refine <name>` | Manage skills — `--library` targets the library file, `--local` forks to `.spec/skills/` first (refine is repo-blind for shared skills, repo-aware for repo skills); `new --no-edit` scaffolds without opening `$EDITOR` (also skipped when stdin isn't a terminal) |
| `spec skill import <name\|path\|url> [name] [--library]` | Copy a skill dir from the usual agent skill dirs, an explicit path, a spec repo root (`.spec/skills/`), or a git URL into `.spec/skills/` (or the library) |
| `spec skill check\|sync [--force] [--global]` | Check exits non-zero on missing/stale installs; `sync` materializes them — symlinks to the resolved source (targets: `agent:` dir + `skill_agents:` dirs + `skill_targets:`; the embedded bootstrap and link-failure fallback stay file copies) — and prunes obsolete installs only when ownership can be verified. Global sync checks a versioned inventory and keeps verified fallback copies as copies. `--force` does not bypass global ownership or version checks. Dirs spec didn't install are `local` skills: listed, never removed. Repo syncs also ensure `.gitignore` entries, `AGENTS.md`/`CLAUDE.md` pointers, and the resolved spec hooks (the built-in `pre-commit` check runner, `pre-push` enforcement, and `commit-msg` enforcement, plus `.spec/hooks/` additions/overrides) exist. `--global` covers the user-level dirs (`~/.agents/skills` etc. — global skills — including the managed `spec`, `spec-ready`, `patterns`, and `red-team` skills — are NOT also installed into every repo; harnesses merge both scopes) |
| `SPEC_TRACE=1 spec …` | Print every git command spec runs, with its duration, to stderr — for diagnosing slow drift checks or `/system` loads on a given machine |
| `spec verified <id>…` | Stamp `verified: <HEAD>` — the spec was checked and is accurate; clears drift until covered code changes again |
| `spec verify [<id> \| --changed]` | Run the full `verify:` list by default, or get targeted feedback for a spec’s coverage or working-tree changes |
| `spec precheck` | Run configured `pre_commit: [...]` checks standalone — what `spec commit` and the `pre-commit` hook run; keep them cheap (lint, format, typecheck) |
| `spec build` | Run configured `build: [...]` commands — the canonical "build this repo" entrypoint |
| `spec clean` | Run configured `clean: [...]` commands to remove generated local state — explicit only, no prompt |
| `spec deploy` | Run the `deploy: [...]` pipeline — steps are dependent, stops on the first failure |
| `spec audit` | Run configured `audit: [...]` health checks — `PASS`/`WARN` (a finding: the command ran and exited non-zero, e.g. `govulncheck`, `spec drift`)/`FAIL` (could not run). Non-gating: reports findings, never invoked by a spec gate |
| `spec probe` | Stream configured `probes: [...]` status commands on demand, without audit verdicts. See [Status probes](#status-probes) |
| `spec tui` | Launch the configured interactive [terminal dashboard](#terminal-dashboard) |
| `spec migrate [name] [--dry-run]` | Named convention migrations (`pnpm`, `yarn-berry`) — bare audits each against this repo, named applies fixes |
| `spec describe` | Detected stack — manifests (go/js/python/…, incl. subdirs as Subprojects), package manager + health, frameworks, content files (.html/.orbit/.ipynb), tooling; surfaces `→ spec migrate` hints |
| `spec config` | Show effective configuration and resolved agent |
| `spec config suggest [--apply [--include-risky]]` | Propose `build`/`verify`/`pre_commit`/`deploy`/`clean`/`agent`/`release` entries with evidence. Cleanup is always detected without an agent; for other keys a configured agent inspects the codebase first; without one, deterministic detection (CI workflows, manifests, Makefile, hosting configs, agent CLIs). Advisory model guidance uses Freehand’s local catalog, Devin’s account catalog, or a Claude note (no catalog); model/effort choices are never auto-applied. `--apply` appends missing checks/local-write keys to `.spec/config.yml`; higher-risk keys require `--include-risky` |
| `spec config init [global\|repo] [--force]` | Write config template with all options; `--force` regenerates |
| `spec config preset list\|show\|apply\|save` | Reusable config presets. `list` shows built-in, repo (`.spec/presets/`), and global (`~/.config/spec/presets/`) presets with the winning scope; `show` prints keys, risk classes, and source; `apply` merges a preset into `.spec/config.yml` (`--global` for the global file), gating `clean`/`deploy`/`release`/`agent` behind `--include-risky`, merging `skills` as a union, and leaving existing keys untouched unless `--force`; `save` captures this repo's `build`/`verify`/… settings as a preset (`--keys`, `--global`, `--force`). Built-ins include `orbit`, `orbit-vite`, `astro`, `go`, and `python` (uv). Applying never runs the commands it writes |
| `spec config set <agents.GROUP.model|agents.GROUP.effort> <value> [global\|repo]` | Narrow structured writer for agent model/effort leaves; preserves unrelated lines/comments. `spec check` warns when a configured Freehand model is absent from the local catalog |
| `spec web [--port N]` | Local web UI with three views: **inbox** (front page) to capture/promote/discard ideas, **board** of refined ideas ("ready") and work in progress by status, and **system** — implemented specs and accepted ADRs, the living documentation. Plus an archive list, create, edit body/status, README/agent docs (default :8080). Prints ephemeral Basic Auth credentials; all routes require them |
| `spec <command> --help` / `spec help <command>` | Print one command's usage block (same text as the main help) |
| `spec completion <bash\|zsh\|fish>` | Print a shell completion script — commands, subcommands, flags, and dynamic args (spec ids, skill/persona names, fact keys). Install: `source <(spec completion bash)`, `spec completion zsh > ~/.zfunc/_spec`, `spec completion fish > ~/.config/fish/completions/spec.fish` |

`depends_on` means a prerequisite: the depending spec is blocked until the dependency reaches its type-specific settled state. It is not a loose “related to” reference. The operational `spec roadmap` report uses direct dependencies only: project and feature dependencies are satisfied when implemented and unarchived, completed task dependencies remain satisfied when archived, ADR dependencies when accepted and unarchived, and imported documents while active and unarchived. A deferred spec never satisfies a prerequisite, locally or across repositories.

`depends_on` may also name work in another **local** spec-managed repo as `alias:SPEC-ID` (for example `ts-engine:FEAT-020`). The alias resolves offline: an explicit `repo_aliases: [alias=/path/to/repo]` entry wins, otherwise a bare alias matches a repo in the local registry by directory basename. `spec roadmap` shows these as `external` blockers with the upstream status, `spec graph` draws them as `external` nodes, and `spec check` warns when an alias, path, or spec cannot be resolved — never failing, since a sibling checkout may simply be absent. Cross-repo edges are read-only and one-way; this repo never writes to the referenced repo, and `spec validate` accepts `alias:SPEC-ID` without an upstream checkout.

All operations are filesystem-only; no network access is required. LLM
agent commands only run when an agent is configured; offline commands and
deterministic fallbacks remain available where documented.

## Suggestion risk classes

`spec config suggest` labels expected effects by key, alongside source evidence:
`checks` (`verify`, `pre_commit`), `local-write` (`build`), `destructive`
(`clean`), `external` (`deploy`, `release`), and `automation` (`agent`). Unknown
keys are treated conservatively. These are not safety guarantees: wrappers
and misleading commands can have effects beyond their class. Review every
command; applying config does not execute suggested commands.

Bare `--apply` skips higher-risk entries and names them. To explicitly include
those entries, use `spec config suggest --apply --include-risky`. The flag
requires `--apply`; it does not run commands or overwrite configured keys.
There are no interactive prompts, so the same gate applies in scripts.
Skipped candidates remain cached for a subsequent opted-in apply; cleanup
candidates are still revalidated against current evidence.

## Local cleanup

Set `clean:` in `.spec/config.yml` or the global spec config, for example:

```yaml
clean: [make clean, sh -c 'find ./build -name "*.pyc" -delete']
```

The repo list replaces the global list; use `clean: []` to disable a global
list for one repo. `spec clean` runs the commands from the repo root in
order, with `agent_timeout` per command. It reports each failure, continues
with the remaining commands, and exits non-zero if any failed. An empty or
missing list is a no-op. Arguments support quoting, but shell features like
globs and redirects need an explicit shell such as `sh -c`.

Invoking `spec clean` is confirmation: review the configured commands first.
Spec never guesses what to delete or invokes cleanup automatically from
other workflows.

`spec config suggest` can discover an existing cleanup entrypoint in a root
`package.json` with a string-valued `scripts.clean` (e.g. `npm run clean`) or a
literal `clean` target in the root `Makefile` (`make clean`). It cites each
entrypoint and lists the package script first if both exist. It does not use
agent suggestions for `clean` or infer paths to delete. These entrypoints
may delete files: review what they do before applying or running them.
`spec config suggest --apply --include-risky` only appends an unset `clean` key and
rechecks any cached cleanup suggestions against current evidence. Applying
configuration does not run cleanup; invoke `spec clean` separately.

## Status probes

Set `probes:` in `.spec/config.yml` or the global spec config:

```yaml
probes: [bun run scripts/status.ts, pm2 list]
```

The repo list replaces the global list; `probes: []` disables inheritance.
Run `spec probe` to execute the list in order from the repository root with
the inherited environment. Quotes group arguments as in `audit:`; use an
explicit shell such as `sh -c` for pipes, globs, or redirects. Spec validates
all commands before starting any of them. It prints a heading for each and
streams stdout and stderr separately.

Unlike `spec audit`, probes give no health verdicts. Nonzero child exits
and timeouts (`agent_timeout` per command, in seconds) are reported without
failing the invocation. A command that cannot start is reported and causes
`spec probe` to exit nonzero after the remaining probes run. Configuration,
setup, or output errors also cause a nonzero exit. Interruption stops the
list, and an empty or missing list prints setup guidance and exits zero.
`spec verify` and `spec check` do not run probes.

## Terminal dashboard

Set `tui:` in `.spec/config.yml` or the global `~/.config/spec/config.yml`:

```yaml
tui: make dashboard
```

`tui:` takes one non-empty command string, not a list. The repo value replaces
the global value, and `spec config` shows the effective command. Empty values
and lists are configuration errors.

Run `spec tui` without arguments. The dashboard starts from the repository
root and shares your terminal and foreground process group. Quotes group
arguments; there is no implicit shell. There is no timeout, and Ctrl-C reaches
the dashboard directly. `spec tui` waits for it and returns its exit status
(e.g. 130 if killed by SIGINT). If `tui:` is unset, `spec tui` fails with
configuration guidance instead of falling back to `spec web`.

## Advisory orientation

`spec advise` answers "what should I look at next?" without pretending that
spec metadata encodes business priority. It is read-only and cheap: it never
edits files, invokes hooks, runs `verify:` or tests, or executes the command
it recommends. The deterministic baseline uses fixed precedence:

1. `spec validate` failures
2. `spec check --repo` failures
3. dirty worktree (including untracked files) → `git status --short`
4. drift → `spec drift <id>`
5. accepted dependency-ready, apply-eligible work → `spec apply <id>`
6. due reminders → `spec remind list`
7. template placeholders → `spec edit <id>`
8. refined ideas → `spec promote <id> <type>`

Global user-environment failures are shown separately as environment
advisories, never as the primary repository recommendation. `spec advise
--all` also shows the top implementation, maintenance, and triage lane
candidates. `--json` emits the deterministic snapshot and baseline without
invoking an agent.

When an agent is configured, default mode sends only the bounded structured
snapshot — not spec bodies — for interpretation and falls back to
deterministic output with a warning if the agent fails. `--agent` makes agent
use mandatory, while `--no-agent` forces deterministic output.

## Web authentication

`spec web` prints an ephemeral HTTP Basic Auth password at startup; the
username is `spec`. Every route, including static assets, requires those
credentials. The password changes on each restart and is never written to
config or spec files. The separate form token still protects write operations
against CSRF.

HTTP Basic Auth is not encryption: over plain HTTP, credentials can be
observed by someone who can sniff the network. On untrusted networks, use an
SSH tunnel or a TLS-terminating reverse proxy.

## Repository templates

Commit a Markdown template in `.spec/templates/` named `project.md`,
`feature.md`, `task.md`, or `adr.md` to customize that spec type. Each missing template
uses its built-in default. Use `{{.Title}}` to insert the spec title, for
example `# {{.Title}}`. Spec generates the YAML frontmatter.

CLI and web creation, feature drafting, and idea promotion use these
templates. Promotion inserts idea notes at the start of the first
level-two section, or appends them when the template has no such section.

Keep the sections required by `spec validate` in your template:

| Type | Required sections |
|---|---|
| Project | Overview, Requirements |
| Feature | Summary, Design, Acceptance Criteria |
| Task | Problem, Plan, Spec Impact, Acceptance Criteria, Outcome |
| ADR | Context, Decision, Consequences |

Feature specs also need an `Addresses:` line that references defined requirement IDs.

## Configuration lists

List keys in `.spec/config.yml` and `~/.config/spec/config.yml` accept
flow form (`audit: [spec drift, spec check]`) or block form:

```yaml
audit:
  - spec drift
  - spec check  # command runs only on explicit spec audit
agents:
  design:
    env:
      - LANG
      - API_TOKEN=design_token
```

Indent items beneath their key with spaces and align sibling dashes. Use
single or double quotes around a whole item to keep literal `: ` or ` #`
text. As in flow lists, double quotes preserve backslashes for the command
parser. Blank lines, comment-only lines, and trailing comments are allowed.
Only `verify:` accepts structured items (`command:` with `paths:`, which
also accepts a block list). Other lists accept strings, not nested collections
or multiline strings. Use `[]` for an explicit empty list; a bare key or
`null` retains that key's existing behavior. `spec config` shows the effective
values and reports invalid list syntax with the file, line, and key.

## Agent configuration

Config is layered: `~/.config/spec/config.yml` (global, per-user) is read
first, then `.spec/config.yml` in the repo overrides it key-by-key. Set
your agent once globally and only override per repo when needed.

`.spec/config.yml` (repo) / `~/.config/spec/config.yml` (global):

```yaml
agent: claude          # none | claude | devin | gemini | codex | aider | opencode | amp | cline | vibe | freehand
agent_cmd: "mycli --flag {prompt}"   # custom command; {prompt} = prompt arg,
                                     # omitted = prompt on stdin
agent_env: []          # e.g. [LANG, API_TOKEN=deploy_token]
agent_timeout: 3600     # seconds
drift_review: ask    # ask (default) | auto (apply rewrites) | none (skip post-apply review)
acceptance_review: ask  # ask (default) | auto (post-apply acceptance review) | off (skip it)
web_host: 127.0.0.1    # bind address for `spec web`; 0.0.0.0 exposes it (--host overrides); all routes use ephemeral Basic Auth
web_port: 8080         # default port for `spec web` (--port overrides)
statuses: [draft, proposed, accepted, implemented, deprecated, rejected]
done_statuses: [deprecated, rejected]   # no longer valid: hidden on the web board (?all=1 shows them); implemented specs stay visible
idea_statuses: [new, refined, discarded]   # lifecycle for inbox ideas (separate from statuses)
lint_ignore: []        # semantic lint rules to suppress in `spec check`
                       # ({empty-section|unchecked-criteria|unsatisfied-dependency|all}); union of global+repo
repo_aliases: []       # cross-repo depends_on aliases: [ts-engine=/path/to/ts-engine]; union of global+repo
verify: [go test ./..., spec validate, spec check]   # run by `spec verify`, after `spec apply`, `spec commit --verify`
pre_commit: [ruff check, biome check]   # fast checks run by `spec commit` and the pre-commit hook
pre_apply_skills: [sdd-blueprint-development]   # optional skill hooks run before `spec apply` execution
pre_accept_skills: [sdd-blueprint-development]  # optional skill hooks run before `spec accept` validation
push_command: git push gitea {ref}   # optional — redirect `spec push`/`spec release` pushes ({ref}/{branch} expand)
push_on_commit: true                 # optional — `spec commit` pushes (via `spec push`) after each commit
editor: vim            # falls back to $EDITOR, then vi
viewer: "glow --style dark {file}" # optional; default is built-in plain output
```

`drift_review` controls agent review of possibly-stale living specs:

- `ask` (default): review and confirm proposed rewrites.
- `auto`: review and apply proposed rewrites without prompting.
- `none`: skip automatic post-apply review. Explicit `spec drift --review`
  still runs and asks before rewriting; drift detection and warnings stay on.

For a direct review, `--yes` approves rewrites and `--no-auto-apply` restores
confirmation; those flags are mutually exclusive. `spec apply --no-review`
always skips post-apply review. `spec apply --yes` approves rewrites only
when review runs; it does not override `none`. No mode bypasses bare apply's
separate scope confirmation.

The intermediate `drift_review_auto_apply` boolean is no longer supported:
replace `true` with `drift_review: auto`, or `false` with `drift_review: ask`.

`spec config init [global|repo]` writes the annotated template listing
every supported key; add `--force` to regenerate an existing file.

Agent features are opt-in: the default is `agent: none` and no subprocess
is ever spawned unless you configure one. `agent_cmd` overrides `agent` —
useful for custom wrappers. `agent_cmd` and `verify:` commands are split
into arguments with shell-style quoting (`'a b'`, `"a b"`, `a\ b`) but never
run through a shell. `statuses` controls the valid status list used
by `spec validate`, the web editor dropdown, and `spec roadmap` ordering.

Use `spec defer <id> [reason...]` to set `deferred: true` and `spec undefer
<id>` to remove it. Deferral is separate from `status:` and does not make an
entry done or eligible for archive. Parked entries appear in the Deferred
section of the roadmap and on the web board, but not in the `spec ps` queue
or `spec advise` readiness candidates. Parked ideas remain in the inbox and
can still be promoted explicitly; default inbox triage and batch refinement
skip them.

The `freehand` adapter runs `freehand -p -`, with the prompt on stdin.
When configured, repo skill sync uses `.agents/skills` and global skill sync
uses `~/.freehand/skills`. Freehand is unsandboxed: commands run with the
user's permissions; use it only in trusted repositories or isolated
environments. Freehand also gates automatic repo instructions and project
skills behind its own per-repository trust setting; headless runs in a
repository not yet trusted in Freehand do not automatically load `AGENTS.md`
or `.agents/skills`. Spec never edits that trust database — start Freehand
interactively once and trust the repository when that automatic context is
wanted.

Structured agent settings can be grouped in either config file without
migrating existing flat keys:

```yaml
agent: freehand

agents:
  design:
    model: gpt-6.1-terra
    effort: medium
  implementation:
    model: gpt-6.2-sol
    effort: high
```

Groups are `base`, `design`, `implementation`, and `review`; fields are `harness`,
`cmd`, `env`, `timeout`, `model`, and `effort`. `harness`, `cmd`, `env`,
and `timeout` follow the same precedence and null-reset rules as their flat
equivalents. `model` and `effort` fall back from an operation group to
`base`; `null` resets an inherited value. Structured options require a
named harness. Claude and Freehand support `model` and `effort`; Codex and
Devin support `model` only. Spec passes Claude aliases and full model names
through unchanged. For Devin, choose the model UID directly (e.g.
`model: swe-2-1-high`), not a separate `effort` setting. Custom commands
must carry their own flags; effective structured options reaching one
are configuration errors.

`spec config suggest` lists models from `freehand models` locally or, for
Devin, queries the account catalog with `devin models` in-process. A
failed catalog lookup warns without blocking ordinary suggestions. For
Claude, suggest notes that there is no local catalog; Claude resolves
model names at launch. `spec check` warns about unknown Freehand models
using the local catalog, but does not query Devin or validate Devin or
Claude model names.

`spec config` uses canonical dotted labels for all six settings in each
class, regardless of the input spelling. The source annotation shows the
winning input key and, for nested fields, its line number when known:

```text
agents.implementation.harness: freehand (/repo/.spec/config.yml (agent))
agents.implementation.model: gpt-6.2-sol (/repo/.spec/config.yml:8 (agents.implementation.model))
```

Dotted labels are report paths, not literal YAML keys. Use nested `agents:`
fields as above, or keep using legacy flat keys such as `agent` and
`implementation_agent_cmd`. `spec config keys` documents the nested input
paths and accepted flat equivalents.

An unset or empty `agent_env:` list lets agents inherit the whole environment.
A nonempty list grants the essentials (`PATH`, `HOME`, `TMPDIR`, and platform
equivalents), plus any variable named in the list. An entry like
`API_TOKEN=deploy_token` injects the secret fact `deploy_token`; a missing
secret prevents the agent from starting.

## Pre-operation skill hooks

Repos can opt into skill-provided preparation before `spec apply` runs an
agent:

```yaml
pre_apply_skills: [sdd-blueprint-development]
```

For each listed skill, spec resolves `.spec/skills/<name>/`, a managed or
enabled library skill, or an installed skill in a known repo agent skill dir,
then runs its `pre-invoke.py` with `python` or `python3`. The process working
directory is the skill directory. Hooks receive `SPEC_REPO_ROOT`,
`SPEC_APPLY_TARGETS` (comma-separated), and `SPEC_SKILL_DIR`; output streams
through apply, and any failure stops the run before the agent starts. Hooks
run once per apply invocation, before execution prompts are constructed, so
spec edits they make are reflected in the prompt. `spec apply --print` does
not run hooks. Worktree apply runs them in the temporary worktree context.
The hook owns all workflow-specific logic and must be idempotent.

The same hook mechanism can prepare specs before approval:

```yaml
pre_accept_skills: [sdd-blueprint-development]
```

Pre-accept hooks use the same resolution, `pre-invoke.py`, Python, timeout,
and streaming contract. They receive `SPEC_REPO_ROOT`, `SPEC_ACCEPT_TARGETS`
(comma-separated), and `SPEC_SKILL_DIR`. Acceptance first filters out ids
that cannot transition to `accepted` (missing, archived, ideas, finished, or
already accepted specs), then runs the configured hooks once with the
remaining candidates. spec reloads those candidates before placeholder
validation and status writes, so hook edits are what approval validates. A
hook failure stops the invocation before spec writes any status. Hooks do
not run when nothing can transition.

spec ships `spec-ready` as a managed global skill. After `spec sync --global`,
a repo can opt into its deterministic readiness gate with
`pre_apply_skills: [spec-ready]`, `pre_accept_skills: [spec-ready]`, or both
without copying the skill or adding it to `skills:`. The gate rejects missing,
template-like, or invalid targets before implementation or approval.

`red-team` is an independent, opt-in design review gate at `spec accept`.
After `spec sync --global`, configure `pre_accept_skills: [red-team]` in
repo or global config. It uses the configured `review` agent (falling back
to the base agent) to review feature and ADR designs before any status write.
Other types, including tasks, are out of scope; implemented and archived
specs are not reviewed. Findings cite the challenged spec section: critical
findings block approval; high, medium, and low are warnings. A clean or
skipped review passes. Setup or reviewer execution errors block; malformed
review output warns without establishing a critical finding. The hook only
reports findings; it does not edit specs. As with other agent commands, use
a reviewer you trust to follow the read-only instructions.

Use `pre_accept_skills: [spec-ready, red-team]` to check both structural
readiness and design failure modes. Disable design review by removing
`red-team` from the effective list; `pre_accept_skills: []` in repo config
turns off an inherited list entirely.

`spec check` and `spec sync` warn when a skill installed from its resolved
source ships `pre-invoke.py` but appears in neither `pre_apply_skills:` nor
`pre_accept_skills:`. Repo commands use effective repo config, including
inherited global installs; `--global` uses global config and installs only.
The warning does not run hooks, enable anything, or change the exit status.
For an intentionally dormant gate, set `lint_ignore: [dormant-skill-gate]`.

spec also ships `patterns` as a managed global skill. It teaches agents to
consult and maintain reusable implementation patterns under `.spec/patterns/`.
The skill description is intentionally stable; each repository's
`.spec/patterns/README.md` is the dynamic index of pattern topics, and adding
a pattern never edits the managed skill payload.

## Managed skills and mixed versions

`spec sync --global` records the sources and user-level installs it manages
Repo-owned skill sources live in `.spec/skills/<name>/` (tracked, committed);
generated skill targets such as `.agents/skills/` are install output and
should stay untracked. Older repos may still track copied installs because a
`.gitignore` rule does not remove files from Git's index. `spec check` and
`spec sync` warn about tracked files under a generated target and print the
fix (`spec skill diff <name>`, then `git rm -r --cached <paths>`); they never
edit the index. A tracked copy is a valid fallback, so the condition is a
warning, not a failure.

`spec sync --global` records the sources and user-level installs it manages
in `~/.config/spec/skill-ownership.json` (or under `$XDG_CONFIG_HOME/spec`).
Devin's user-level skill target follows Devin's own config home:
`$XDG_CONFIG_HOME/devin/skills` (or `~/.config/devin/skills` when XDG is
unset) on Linux/macOS and `%APPDATA%\devin\skills` on Windows.
Global sync, including after `spec update`, and `spec check --global` inspect
only desired paths in configured global targets and paths recorded in the
inventory, including former targets. They leave unrelated harness-local skills
alone without warning, even if they match a library skill that isn't enabled.
A local install at a desired path blocks installation if ownership cannot be
verified. Global sync keeps verified links and copies, repairs missing installs,
and removes verified obsolete ones.

An unsupported inventory, a newer managed source, or an install that no
longer matches its record is not safe to overwrite, even with `--force`.
Run `spec check --global` for a read-only diagnosis. Upgrade the binary
for a newer format or payload; use compatible global sync for a missing
install. For a conflict or malformed inventory, inspect and back up the
named paths before moving anything aside. Do not delete the inventory as
an automatic repair. Use `.spec/skills/<name>` for repository overrides.

A compatible sync adds implicit operational skills other than the
already-known `spec` (`spec-ready`, `patterns`, and `red-team`) to **global**
`skills:` once their installs are verified. This is a compatibility entry, not repo enablement.
The pre-FEAT-070 pruning logic from commit `40a954b` is tested against both a
link and a fallback copy made by the new binary: it skips enabled names in
current targets. Without the entry it prunes both. This does **not** constrain
older binaries' refresh logic: they may relink a copy, overwrite the `spec`
payload or other state they believe is theirs, or prune a former target or
an install outside their current target set. It does not cover binaries
with different pruning rules. Keep the compatibility entry and target set
if you must run that older sync; for full protection, upgrade every binary
used for global sync (check `PATH` and explicitly invoked binaries). If an
older sync relinked a recorded copy, inspect the reported path before moving
it aside and letting compatible sync recreate it. Avoid running global sync
concurrently with another sync or manual edits.

## Facts

`.spec/facts.yml` holds definite project facts as flat `key: value` pairs
(domain, phone, company name, …). Specs and templates can reference them
as `{fact:key}` — substituted at spec creation. Facts are also injected
into LLM agent prompts so drafts use real values instead of inventing
them. `spec check` reports references to undefined facts and defined
facts that nothing references.

Store credentials with `spec fact set --secret <key> <value>`. This writes
`.spec/secrets.yml` with mode `0600`. `spec init` adds the file to
`.gitignore`, and `spec check` rejects a tracked or unignored secrets file
and warns about possible leaks. Use `{secret:key}` to document a credential
in a spec. This placeholder stays literal and agent context shows secret
keys with a retrieval hint. `spec fact list` masks secret values. Use
`spec fact get <key>` to retrieve a credential at the point of use.

Create or rotate a shared credential with
`spec fact set --secret --global <key> <value>`. The secret is stored beside
the user config file. In each repository that needs it, run
`spec fact link <key>`. Repositories record only key names in
`.spec/secret-links.yml` and use the current global value for lookups and
`agent_env` mappings. Use `spec fact unlink <key>` to remove a link and
`spec fact list --global` to see masked entries in the user store.
Repository listings label masked secrets by source.

`spec fact discover` seeds missing placeholder keys with empty values and
proposes values from structured repository files, or from the configured
agent. Token-shaped candidates are proposed as secrets. Proposals require
confirmation (`--yes` accepts all), and existing keys are preserved.

The web UI's project badge uses the public `project_name` fact if set
(`spec fact set project_name "My Project"`), else the project spec's title,
else the git remote's repo name, else the folder name.

## Managed agent instructions

`spec sync` adds or refreshes the spec creation guide in `AGENTS.md`.
Keep repository-specific instructions outside the
`spec:creation-guide` markers. To refresh every registered local repo,
run `spec sync --all-repos` from any directory. Repos register when they
run `spec init` or repo sync. Each changed `AGENTS.md` is reported for
review.

## Hooks

Spec installs three built-in git hooks: `pre-commit` runs `pre_commit:`
checks, `commit-msg` rejects unattested commits without a spec update, and `pre-push`
enforces spec coverage. Repo-owned hook sources live in `.spec/hooks/` and
are committed like other repo files. A same-named file such as
`.spec/hooks/pre-push` replaces the built-in hook wholesale — invoke
`spec hook pre-push` in that replacement if coverage should remain, or
`spec precheck` in a custom `pre-commit`. Replacement inherits none of the
built-in behavior, including `SPEC_SKIP` handling. The coverage checks honor `SPEC_SKIP=1`. Any other valid git hook
name adds a repo hook (`post-checkout`, `prepare-commit-msg`, …).

`spec sync` copies the resolved source into git's hooks directory as an
executable snapshot. It deliberately does not symlink or execute
`.spec/hooks/` live, so checking out a branch cannot silently change hook
behavior; after pulling hook changes, run `spec sync` to activate them.
Pointing `core.hooksPath` directly at `.spec/hooks` is unsupported: spec
will not use the source directory as its own generated install target.
A null-device hooks path (`/dev/null`, or Windows `NUL` forms) means hooks
are disabled: spec installs nothing, while status/check report that hook
enforcement is inactive. If an older version created accidental generated
output under `<repo>/dev/null`, spec warns but leaves deletion to the user.
Foreign pre-existing hooks are never overwritten. `spec status` and
`spec check` report missing, outdated, unmanaged, ignored, or unknown hook
entries.

## Testing

```bash
go test ./...
```

`spec view` accepts active, archived, and inbox ids. `--cmd` overrides
`viewer:`; commands use quote-aware arguments without a shell. `{file}`
is replaced with the path, or the path is appended when absent. Each spec
runs its own viewer. The default prints a header and body and ignores `$PAGER`.
