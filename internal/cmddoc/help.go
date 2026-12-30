package cmddoc

import (
	"strings"

	"github.com/blindly/spec/internal/repo"
)

// HelpMarkdown is rendered on the web UI's /help page via mdBlock.
const HelpMarkdown = `# Help

A spec is a markdown file under ` + "`specs/`" + ` with YAML frontmatter:

` + "```" + `
---
id: FEAT-001
type: feature          # project | feature | task | adr | imported | idea
status: proposed       # valid values come from .spec/config.yml (statuses:)
depends_on: [FEAT-000] # optional; spec graph shows these, cycles fail validate
---
` + "```" + `

Each type has required sections (enforced by ` + "`spec validate`" + ` and the
editor's save):

- **project**: Overview, Requirements — owns the ` + "`REQ-xxx`" + ` ids
- **feature**: Summary, Design, Acceptance Criteria — must list
  ` + "`Addresses: REQ-xxx`" + ` for existing REQ ids
- **adr**: Context, Decision, Consequences
- **idea**: none — just a title and notes

## The inbox

**Not sure what type something is yet? Capture it as an idea.** Ideas live
in the inbox (the web UI's front page, ` + "`specs/inbox/`" + `, ids ` + "`IDEA-xxx`" + `)
with their own lifecycle: **new** → **refined**, or **discarded**. When you
know what it is, promote it:

` + "```" + `
spec idea "better search"          # capture
spec inbox                         # list ideas (--all: discarded+archived too; --paths: paths only)
spec inbox cleanup                 # remove promotion debris (hand-set promoted_to:/bad status)
spec inbox refine                  # batch-refine raw ideas with the design agent
spec refine IDEA-003               # agent fleshes out the notes and suggests a type → refined
spec promote IDEA-003 feature      # becomes FEAT-xxx; the idea's notes go into its first section
spec discard IDEA-004              # decided against (kept, hidden in the inbox)
` + "```" + `

Refining an idea records the agent's ` + "`suggested_type`" + ` (shown as a badge in
the inbox and preselected for promote). ` + "`spec inbox refine`" + ` runs the same
first pass over every raw active idea, serially in ID order; it requires a
configured design agent, skips already-refined ideas, and excludes discarded,
archived, and deferred ideas. It continues after individual failures and exits
nonzero if any refinement fails. Run the separate promotion command when the idea is ready.
Without an agent, refine only guesses the type from keywords, labelled
"heuristic". ` + "`spec promote`" + ` with no type uses the suggestion.

Promoting deletes the idea file — the new spec records ` + "`promoted_from`" + `,
and git keeps the history. ` + "`spec demote`" + ` reverses it: a
draft/proposed/accepted spec goes back to the inbox as a refined idea
(implemented and deprecated/rejected objects are ineligible). Ideas are never applied. Refined ideas also show
on the board, in a first **ready** column with a promote button: they're
the candidates for what to work on next. New and discarded ideas stay in the
inbox, which is the one place to add ideas (the new spec form is for
project, feature, task, and adr objects).

## Web authentication

` + "`spec web`" + ` requires HTTP Basic Auth on every route, including static
assets. Startup prints an ephemeral password for username ` + "`spec`" + `;
it changes on every restart and is never written to config or spec files.
The independent form token still protects writes against CSRF. Basic Auth is
not encryption over plain HTTP — use SSH tunneling or a TLS proxy on
untrusted networks.

## Inbox, board, system

The web UI has three views, one per stage:

| View | Shows | Answers |
|---|---|---|
| [inbox](/) | ideas | What might we do? |
| [board](/board) | refined ideas (ready), then work in progress: draft/proposed/accepted features, draft/proposed ADRs | What's next, and what are we working on? |
| [system](/system) | implemented features and projects, accepted ADRs, imported docs | What does the system do today? |

**Implemented project and feature specs describe the system.** An implemented behavior spec
describes how the system works today, so it stays in the system view for as
long as it's true. When later work changes behavior a spec describes, that
spec is updated in the same change (` + "`spec apply`" + ` tells agents to do this).
Specs that are no longer valid (` + "`done_statuses`" + `, default deprecated/rejected)
are hidden behind the board's "show" toggle.

## Drift

A spec in the system view **may be stale** when code it covers changed
after the spec was last updated. Each spec lists the files it covers in
` + "`covers:`" + ` frontmatter (exact paths, ` + "`dir/`" + `, or globs). ` + "`spec apply`" + ` records
the files the agent changed; ` + "`spec covers --infer`" + ` fills it in from git
history for older specs, ranked by evidence: a file that repeatedly travels
with the spec (strong), one that landed in its newest commit (moderate), or
an older single co-change (weak). The bare sweep only auto-writes strong
evidence and suggests the rest; naming ids writes their full inference. Drift
output marks each changed file ` + "`(explicit)`" + ` and surfaces strong
inferred-but-uncovered changes as ` + "`(inferred)`" + ` advice, even when the
spec's explicit files are in sync.

` + "```" + `
spec drift                 # list possibly-stale specs, with the commits involved
spec drift --review        # the agent checks each one: accurate → verified, stale → proposed update
                           # (y applies; --yes or drift_review: auto applies without asking)
spec verified FEAT-004     # checked, still accurate — clears the flag until the code changes again
` + "```" + `

Flagged specs get a "may be stale" badge on the [system](/system) view, a
warning in ` + "`spec check`" + `, and a mention in the next ` + "`spec apply`" + ` prompt.
Changing a spec in the same commit as its code keeps it in sync.
Drift detection needs git.

## Archive

When a spec stops describing the system, mark it **deprecated** (or update
it). Deprecated and rejected specs, and discarded ideas, can then be archived:

` + "```" + `
spec archive FEAT-002 FEAT-004     # → specs/archive/features/, stamped archived: <date>
spec unarchive FEAT-002            # moves it back
` + "```" + `

Implemented project and feature specs require ` + "`--force`" + ` by default. Implemented tasks can be archived directly.
Archived specs keep their ids, stay searchable (` + "`spec search`" + ` marks them),
still count as REQ coverage in ` + "`spec trace`" + `, and are listed on the
[archive](/archive) page — but they're off the board, the inbox, ` + "`status`" + `
counts, ` + "`roadmap`" + `, and ` + "`apply`" + `.

## Choosing a type

Pick by the question the document answers:

| Type | Answers | Use when |
|---|---|---|
| **project** | What is this system, and what must it do? | Describing the whole system and its ` + "`REQ-xxx`" + ` requirements — usually one per repo |
| **feature** | What should we build? | Adding or changing behavior; ` + "`spec apply`" + ` implements it |
| **task** | What work needs doing? | Planning fixes, investigations, refactors, migrations, and chores with explicit spec impact |
| **adr** | Why X instead of Y? | Recording a decision and the alternatives rejected; nothing to implement |
| **imported** | — | Bringing in existing docs as reference (` + "`spec import`" + `) |
| **idea** | Not sure yet | Capturing a thought before you know which of the above it is |

Quick tests:

- **Not sure yet?** → idea (promote it later)
- **Are you defining new system behavior?** → feature
- **Did you reject an alternative someone might later ask about?** → adr
- **Is the decision hard to reverse or costly to get wrong?** → adr

Features and ADRs often come in pairs: the feature is the work, the ADR
records why it was done that way. Don't write an ADR for every choice —
only ones a future reader would question.

Use a task to track a fix that restores documented behavior. If a task changes
behavior, update or create the appropriate PROJ/FEAT spec in the same change.
Completed tasks are execution history.

- code violates a spec → fix the code
- spec is wrong or ambiguous → edit the spec (or write an adr if it's a real decision)
- bug reveals a missing requirement → add the REQ to the project spec, then a feature

A spec's type is fixed once created. It sets the id prefix (PROJ/FEAT/TASK/ADR/DOC/IDEA),
the directory, the required sections, and whether ` + "`spec apply`" + ` picks it up —
changing it later means a new spec, not an edit. ` + "`spec refine`" + ` warns
when a spec's content looks like a different type, but never changes it.
Accepted ADRs keep their original text, so the record of what was decided
stays intact:

- **A detail is out of date** (a name, a page, where something lives) but
  the decision stands → add a dated entry under a ` + "`## Corrections`" + `
  section at the end. Don't edit the original sections.
- **The decision itself changes** → write a new ADR that supersedes the old
  one, and mark the old one deprecated.

## Facts

` + "`.spec/facts.yml`" + ` holds definite project values (domain, phone,
company name, …) as flat ` + "`key: value`" + ` pairs. Reference them in spec
bodies as ` + "`{fact:key}`" + ` instead of inventing values — they are
substituted at spec creation and injected into agent prompts.
` + "`spec check`" + ` checks both placeholder types and warns about possible credential leaks.

Store credentials in the gitignored ` + "`.spec/secrets.yml`" + ` with
` + "`spec fact set --secret <key> <value>`" + `. Use ` + "`{secret:key}`" + ` in specs.
The placeholder stays literal and agents see the key in their project context.
` + "`spec fact list`" + ` masks secret values. Retrieve a value when needed with
` + "`spec fact get <key>`" + `.

A nonempty ` + "`agent_env:`" + ` list limits agents launched by spec to the listed
variables plus essentials. Use ` + "`NAME`" + ` to pass a variable through or
` + "`NAME=key`" + ` to inject a secret fact. An empty or absent list inherits the
whole environment.

Create or rotate a shared credential with ` + "`spec fact set --secret --global <key> <value>`" + `.
Run ` + "`spec fact link <key>`" + ` in each repository that needs it and
` + "`spec fact unlink <key>`" + ` to remove repository access.
Use ` + "`spec fact list --global`" + ` to see masked entries in the user store.

` + "`spec fact discover`" + ` seeds missing placeholders and proposes repository values
for confirmation; ` + "`--yes`" + ` accepts all proposals. Token-shaped values are proposed as secrets.
Existing keys are preserved.

The project name in the web UI's badge comes from the public ` + "`project_name`" + ` fact
if set (` + "`spec fact set project_name \"My Project\"`" + `), else the project spec's
title, else the git remote's repo name, else the folder name.

## Roles and personas

The **role** tells the configured agent who it is and how it develops in
this repo — a persona and conventions injected into every agent prompt
(` + "`apply`" + `, ` + "`draft`" + `, ` + "`refine`" + `, ` + "`bootstrap`" + `, ` + "`fact discover`" + `, drift review).

The effective role resolves in order:

1. ` + "`.spec/role.md`" + ` — the project role, always wins when present
2. ` + "`persona: <name>`" + ` in ` + "`.spec/config.yml`" + ` — a shared persona from
   ` + "`~/.config/spec/personas/<name>.md`" + ` (a live reference: edit it once,
   every repo using it sees the change)
3. nothing — no role, prompts are unchanged

` + "```" + `
spec role                    # show the effective role (and its source)
spec role edit               # write the project role by hand
spec role refine             # agent drafts/improves it (forks a persona into the repo)
spec role adopt              # copy the active persona into .spec/role.md verbatim

spec persona                 # list the shared library (* = active)
spec persona view [name]     # cat a persona to stdout (default: the active one)
spec persona new|edit <name> # manage personas in $EDITOR
spec persona refine <name>   # agent improves it — repo-blind, stays generic
spec persona use <name>      # set persona: in .spec/config.yml (use none to clear)
` + "```" + `

Refined roles and personas are markdown documents that open with a
` + "`#`" + ` heading and a one-sentence "You are a …" persona statement; agent
narration around the document is stripped before it's saved.

Setting a role also appends a ` + "`<!-- spec:role -->`" + ` block to AGENTS.md
pointing agents at the role sources — so agent CLIs run directly in the
repo (outside ` + "`spec apply`" + `) adopt the same persona.

A configured persona is validated. If ` + "`persona:`" + ` names a file that
does not exist, ` + "`spec check`" + ` fails (a missing persona silently disabled the
role), and ` + "`spec status`" + ` shows it as MISSING. A persona may declare which
stacks it is for, and a mismatch warns rather than fails:

` + "```markdown" + `
---
applies_to: [go]
---

# Go Developer
` + "```" + `

` + "`spec check`" + ` warns when the repo's detected stack matches none of the
listed tags — a coarse "is this the right role?" guard. It stays advisory:
judging whether a persona fits a particular task is not part of the
deterministic check.

## CLI

` + "```" + `
spec status     # inbox + spec counts, REQ coverage
spec probe      # stream configured status commands, without audit verdicts
spec tui        # launch the configured interactive terminal dashboard
spec advise     # read-only next-action advice (--no-agent deterministic, --json machine-readable)
spec ls         # list specs: id, type, status, title, path (--all: archived too; --paths: paths only)
spec role       # show the effective development role (edit|refine|adopt to change it)
spec persona    # shared persona library (~/.config/spec/personas/): new|edit|refine <name>, use <name|none>, view [name]
spec idea <title>                 # capture an idea (type decided later)
spec promote <IDEA-id> [type]     # idea → project|feature|task|adr (default: suggested type)
spec demote <SPEC-id>...          # not-yet-real spec → back to the inbox as an idea
spec discard <IDEA-id>
spec archive <id>...              # deprecated/rejected specs, discarded ideas → specs/archive/
spec unarchive <id>...
spec new feature <title>
spec new task [--kind bug|refactor|migration|investigation|chore] <title>
spec done [--verify] [--result <text>] <id>...  # mark tasks or features implemented
spec search <query>
spec validate   # frontmatter, sections, type/id/dir match, REQ refs, cycles
spec check      # audit {fact:key} refs, skills, hooks, drift (--repo|--global)
spec drift [--review]             # specs whose covered code changed since they were updated
spec diff [--staged|--base <ref>] [--short | [--patch] [--json]]   # offline pre-commit orientation; read-only git diff is still valid
spec review [--staged|--base <ref>] [id...]   # advisory review grounded in specs + patterns; report → .spec/tmp/
spec covers [--infer]             # files each spec covers (infer from git history)
spec verified <id>                # mark a spec checked and accurate
spec skill      # enabled skills (source + status + description) then the
                # library's not-enabled entries — 'spec skill use <name>' enables
spec skill which <name>           # show a skill's resolved source (repo/library/built-in dir)
spec skill diff <name>            # diff installed copies vs source (--library: repo vs library)
spec skill use|unuse <name>       # enable/disable a library skill here (--global: global baseline)
spec skill adopt|push <name>      # managed → repo-owned fork · repo skill → library
spec skill rm <name>              # delete a repo skill + its installs (--library: library entry)
spec skill new|edit|view|refine <name>   # manage skills (--library: library file, --local: repo copy,
                                # new --no-edit: scaffold without opening $EDITOR)
spec skill import [<name|path|url> [<name>]]  # pull a skill into .spec/skills/ (bare: all
                                # local dirs; repo root or git URL picks a .spec/skills
                                # entry; --library: into the library; in-repo sources are moved)
spec skill check|sync [--force]   # verify / regenerate installs — links to the source (--global: user dirs)
spec sync [--force] [--no-hooks]  # canonical repo integration sync: skills, pointers/ignores,
                                # and resolved hooks (.spec/hooks additions/overrides; --global: user
                                # skills; --no-hooks: skills/pointers only)
spec flow <id>  # refine if needed, accept, apply, and review one spec
                # --to accept stops before implementation · --print previews
spec apply <id> # run the configured agent to implement a spec
spec apply      # all accepted specs, after confirmation (--yes to skip)
                # succeeds only if status reaches implemented and verify: passes
                # --print outputs prompts · --worktree isolates one target
                # --no-verify skips verify
spec verify [<id> | --changed]  # full suite by default; optional targeted feedback
spec build      # run build: commands (plain argv, no shell)
spec clean      # explicitly run configured clean: commands (no prompt)
spec deploy     # run deploy: pipeline — stops on first failure
spec migrate [name] [--dry-run] [--no-verify]
                # named convention migrations (pnpm, yarn-berry);
                # bare audits all, named applies fixes
spec describe   # detected stack: manifests, package manager, frameworks, tools
spec graph      # dependency graph (--mermaid)
spec trace      # REQ → feature coverage
spec <cmd> --help / spec help <cmd>   # one command's usage block
spec completion <bash|zsh|fish> [--install]  # print a completion script (or install it to your shell dir)
` + "```" + `
`

// commandDoc pairs a command name with its usage block, shared by full
// help and per-command help.
type commandDoc struct {
	Name  string
	Block string
}

var CommandDocs = []commandDoc{
	{"init", `  spec init                          Initialize repository
  spec init --preset                   List available presets
  spec init --preset <name> [--include-risky] [--force]
                                       Initialize, apply a built-in preset's config,
                                       and scaffold its files (e.g. scripts/deploy.sh);
                                       existing files are kept unless --force`},
	{"idea", `  spec idea <title>                  Capture an untyped idea in the inbox (not sure of the type yet)`},
	{"promote", `  spec promote <id> [type] [--force] Turn an idea into a project|feature|task|adr spec (deletes the idea)`},
	{"demote", `  spec demote <id>...                 Return a draft/proposed/accepted spec to the inbox as an
                                       idea (implemented and done-status objects are ineligible)`},
	{"discard", `  spec discard <id>...               Mark ideas as discarded`},
	{"defer", `  spec defer <id> [reason...]        Park a spec or idea without changing status`},
	{"undefer", `  spec undefer <id>                  Remove the deferral marker and reason`},
	{"archive", `  spec archive <id>... [--force]     Move deprecated/rejected specs, implemented tasks, and discarded ideas to specs/archive/`},
	{"unarchive", `  spec unarchive <id>...             Move archived specs back`},
	{"new", `  spec new <project|feature|task|adr|idea> [--kind <kind>] <title>

  Search first with spec search <topic>. Update an existing project or
  feature spec when it already describes the behavior you are changing.

    spec new project "Pipeline Orchestrator"             System requirements
    spec new feature "Retry failed jobs"                 New behavior
    spec new task --kind bug "Fix retry counter"         Bug fix
    spec new task --kind chore "Update test fixtures"    Maintenance
    spec new adr "Choose a durable job store"            Design decision
    spec idea "Explore priority queues"                  Unformed idea

  Tasks default to chore and also support refactor, migration, and
  investigation. Record Spec Impact before working. If a task changes
  behavior, include a project or feature spec update in the same change.
  Feature specs cite project requirement IDs on their Addresses: line.
  With the spec-ready gate enabled, add covers: with repository-relative
  paths for the expected implementation surface before apply. Run spec refine
  <id> to have the design agent propose paths, or add them yourself.

  Writing craft (the part structure can't check):
    - Problem first. Say what is broken or missing and why it matters before
      describing the change; Motivation is not a restatement of Summary.
    - Requirements vs design vs acceptance. Requirements are what must hold;
      design is how you chose to do it; acceptance criteria are observable
      checks. Keep "how" out of requirements and "why" out of criteria.
    - Make criteria specific and verifiable. Bad: "works correctly". Good:
      "retrying a failed job preserves its attempt count and succeeds within
      one interval". Each criterion should be checkable by a person or test.
    - Scope one capability. Split features when each ships distinct behavior;
      use a task with Spec Impact for fixes/refactors and update the living
      spec it touches in the same change.
    - Frontmatter is not coverage. Addresses: links a feature to project
      REQ-xxx ids (traceability); covers: lists implementation files (drift).
      They answer different questions — keep both meaningful.

  Run the creation command directly. It generates the ID, path, and YAML
  frontmatter and uses the built-in template by default. An existing
  .spec/templates/<type>.md overrides the body for project, feature, task, or adr.
  Create an override only to customize that type for the repo. Use {{.Title}}
  to insert the title. Ideas always use the built-in template.

  Fill in the spec and run spec validate. Use spec done <id> when finishing a
  task or feature outside spec apply. See spec help writing for examples and
  the full lifecycle from draft to acceptance.`},
	{"done", `  spec done [--verify] [--result <text>] <id>...
  Mark tasks or features implemented for work completed outside spec apply.
  Records completed/commit metadata; --result writes result and ## Outcome.
  --verify runs all configured checks before marking any specs done.
  Unchecked feature acceptance criteria warn without blocking.`},
	{"bootstrap", `  spec bootstrap                     Bootstrap specs from existing project`},
	{"import", `  spec import [--snapshot] <file>    Import existing documentation, recording a
                                     source hash; --snapshot marks it a frozen snapshot`},
	{"imported", `  spec imported check [--json] [id…] Report source freshness (fresh/stale/missing/frozen)
  spec imported freeze <id>…         Treat the import as an intentional snapshot (no warnings)
  spec imported unfreeze <id>…       Resume freshness warnings for an import
  spec imported refresh [--force] <id>…
                                     Re-read the source, preserving id/metadata; refuses
                                     local edits unless --force, errors if source is gone`},
	{"analyze", `  spec analyze                       Analyze repository`},
	{"ls", `  spec ls [--all] [--paths] [--json] List specs (id, type, status, title, path) — alias: list`},
	{"inbox", `  spec inbox [--all] [--paths] [--json] List inbox ideas (id, status, suggested type, title, path)
  spec inbox cleanup                 Remove promotion debris (hand-set promoted_to:/bad status)
  spec inbox refine                  Refine every raw active inbox idea serially with the configured
                                       design agent; skips already-refined ideas, excludes
                                       discarded, archived, and deferred ideas; continues after
                                       individual failures and exits nonzero if any fail
  spec inbox triage [--json] [--yes] [id…]
                                     Review active, non-deferred ideas in ID order with advisory
                                       similarity hints; promote, discard, mark duplicate, skip,
                                       or quit. Pass IDs to select ideas explicitly.
                                       --json is a deterministic read-only report;
                                       --yes skips per-action confirmation`},
	{"search", `  spec search <query>                Search specifications`},
	{"validate", `  spec validate                      Validate specifications`},
	{"export", `  spec export [file.json]            Export metadata as JSON`},
	{"roadmap", `  spec roadmap [--inventory] [--json] [file.md] Show ready and blocked work, refined ideas ready to promote, and deferred entries.
                                     Cross-repo depends_on (alias:SPEC-ID) appears as external blockers`},
	{"graph", `  spec graph [--format text|mermaid|dot|json] [--edges KIND]... [--impact FILE|ID]
                                     Spec relationship graph: depends_on (default), covers,
                                     requirements, and facts, derived from specs.
                                     Cross-repo depends_on (alias:SPEC-ID) shows as external.
                                     --impact reports the specs a file or id affects.`},
	{"trace", `  spec trace                         Requirements traceability`},
	{"draft", `  spec draft feature <title>         Generate feature draft (LLM agent if configured)`},
	{"view", `  spec view [--cmd CMD] <id>...       Print specs (or use an external viewer)`},
	{"edit", `  spec edit <id>                     Open a spec in your editor`},
	{"refine", `  spec refine <id> [--force]         LLM agent improves an existing spec; for ideas, also
                                       suggests a type (--force: discarded ideas)

  For a feature before implementation, refine can add the expected
  implementation paths to covers: without removing existing entries. It warns
  if coverage is still missing for the spec-ready gate. Refining an
  implemented feature does not change its coverage.`},
	{"accept", `  spec accept <id>...              Mark specs accepted — the approval that lets
                                       bare 'spec apply' (no ids) run them; pre_accept_skills
                                       hooks run before validation; refuses unresolved placeholders

  After spec sync --global, set pre_accept_skills: [red-team] in repo or global
  config to review feature and ADR designs with the review agent (base fallback).
  Other types, implemented specs, and archives are not reviewed. Findings cite
  spec sections; critical blocks, high/medium/low warn, and setup errors fail.
  Use pre_accept_skills: [spec-ready, red-team] for both structural readiness
  and adversarial design review. Remove red-team from the list to disable it;
  set pre_accept_skills: [] to override an inherited list entirely.
  spec check and spec sync warn when an installed gate is in neither
  pre_apply_skills: nor pre_accept_skills:.`},
	{"flow", `  spec flow <id> [flags]              Run the remaining stages for one spec

  Stages: refine (if needed), accept, apply, review. Accepted specs start at
  apply; implemented specs start at review. The review uses the working-tree
  diff and skips an empty diff. Findings leave a report and fail by default.

  --from <stage>      Start at a named stage (earlier gates are not rerun)
  --to <stage>        Stop after this stage; e.g. --to accept or --to apply
  --yes, -y           Approve the plan without prompting (required non-interactively)
  --print             Preview the plan and prompts from the current tree; run nothing
  --no-refine         Never refine (overrides --force-refine)
  --force-refine      Refine a pre-acceptance spec even if ready
  --force             Allow a deferred spec; does not bypass any stage gates
  --review-findings=stop|severity
                      stop (default) fails on any findings; severity warns
                      and continues only on unambiguously low-only findings;
                      review errors always fail

  Plan approval includes accepting the spec and any configured post-apply
  reviews and drift rewrites. If a stage fails, fix it and rerun; flow never
  commits. Promote ideas before using flow; archived and done specs are refused.`},
	{"apply", `  spec apply [flags] [id...]         Run agent on accepted/proposed projects, features, or tasks
                                       (no ids: accepted work, after confirmation)
                                       pre_apply_skills hooks run first · --print outputs prompts
                                       without running hooks · --yes skips confirmation, approves
                                       ask-policy acceptance review, and applies stale-verdict rewrites
                                       --no-verify skips verify · --no-review skips post-apply acceptance
                                       and drift reviews · --worktree runs one
                                       explicit target in a temporary clean git worktree and imports
	                                       only a successful diff · --force overrides eligibility and placeholder refusal
  spec apply log [--json] [--limit N] [target]
                                       Show the apply-run journal: recent runs with agent, model,
                                       timing, changed files, and outcome (read-only; never resumes)`},
	{"role", `  spec role [edit|refine|adopt]      Show/edit/refine the effective role (.spec/role.md or persona);
                                       adopt copies the active persona into .spec/role.md`},
	{"persona", `  spec persona [new|edit|refine <name>|use <name|none>|view [name]]   Manage the shared
                                       persona library (~/.config/spec/personas/); use selects
                                       one for this repo; view cats one (default: active) to stdout`},
	{"status", `  spec status [--json]               Summarize repository spec state`},
	{"sync", `  spec sync [--global|--all-repos] [--force] [--quiet] [--no-hooks]
                                       Regenerate spec-managed integration state:
                                       repo skills, generated pointers/ignores, and resolved
                                       git hooks (.spec/hooks additions/overrides plus
                                       built-in defaults). --no-hooks skips git-hook writes —
                                       skills and pointers still sync. --all-repos syncs registered
                                       local repositories. --global syncs desired and recorded
                                       user-level skill paths; unrelated local skills are not audited.
                                       --force does not bypass global ownership checks.
                                       Warns if an installed gate is not in pre_apply_skills:
                                       or pre_accept_skills: for the scope being synced.
                                       spec skill sync remains supported`},
	{"ps", `  spec ps [--json]                   List the in-flight queue, excluding deferred entries;
                                       marks each with its last apply-journal run when recorded`},
	{"advise", `  spec advise [--agent|--no-agent] [--all] [--json]
                                       Read-only next-action advice from deterministic repository signals.
                                       A configured agent interprets the bounded snapshot by default;
                                       --no-agent is deterministic, --json prints machine-readable state,
                                       --all shows implementation/maintenance/triage lane candidates`},
	{"commit", `  spec commit [-m msg] [--exempt R] [--agent|--no-agent] [--no-check] [--verify]
                                       Stage all and commit, conventional-commit
                                       style; an uncovered commit needs a non-feat: subject or a
                                       Spec-Exempt trailer (--exempt) or the push will fail;
                                       a configured agent writes the message by default
                                       (--agent = explicit form; --no-agent or
                                       commit_agent: false uses the offline summary).
                                       Runs pre_commit: checks first (--no-check skips;
                                       --verify also runs the verify: list). Refreshes
                                       VERSION when the repo has one
                                       (version_stamp: false opts out). A successful
                                       commit removes transient .spec/tmp/REVIEW_*.md
                                       reports; push_on_commit: true pushes after
                                       committing (via spec push)`},
	{"push", `  spec push [--force]                Push the current branch to origin — runs the
                                       spec-coverage gate in-process first (same rule
                                       as the pre-push hook; the managed hook duplicate
                                       is skipped; SPEC_SKIP=1 bypasses; --force forces
                                       and bypasses once; push_command: redirects; output and
                                       source -> target (remote) are shown)`},
	{"release", `  spec release [--major N]           Coverage-gate the pending branch, stamp VERSION,
                                       commit it alone, push, and tag v<stamp> without
                                       depending on hook trampolines — requires
                                       release: true in repo config`},
	{"fact", "  " + strings.TrimPrefix(repo.FactUsage, "usage: ") + "     Manage public and secret facts"},
	{"remind", `  spec remind [list|add <title> --every <7d|30d|weekly|monthly|quarterly|yearly> [--spec <id>]|done <id>|remove <id>]
                                       Manage recurring task reminders (.spec/reminders.yml)`},
	{"check", `  spec check [--repo|--global]       Audit facts, secrets, hooks, drift, template placeholders, and skill installs;
                                       Semantic lint flags empty required sections, unchecked criteria on
                                       implemented specs, and unsatisfied dependencies as warnings (suppress
                                       with lint_ignore:). Model warnings use only local catalogs.
                                       --repo limits to repository state; --global audits desired
                                       and recorded user-level skills and ownership metadata
                                       without writing files. It ignores unrelated local skills`},
	{"drift", `  spec drift [--review [--yes|--no-auto-apply]] [--json] [id...]
                                       Specs whose covered code changed since they were last updated;
                                       --review asks the agent if each is stale and proposes an update.
                                       Stale updates apply on confirmation, with --yes, or when
                                       drift_review: auto; --no-auto-apply forces confirmation.
                                       drift_review: ask is the default; none skips only automatic
                                       post-apply review, not explicit --review or drift detection.
                                       --json emits machine-readable drift (ADR-006); incompatible
                                       with --review`},
	{"diff", `  spec diff [--staged|--base <ref>] [--short | [--patch] [--json]]
                                       Read-only, offline pre-commit orientation. Reports explicit
                                       governing and task coverage, which covering specs changed
                                       for each covered file, spec/workflow updates, and advisory
                                       readiness/correlation counts; spec commit enforces the
                                       workflow. An unrelated spec update does not satisfy
                                       per-file correlation. Human output compacts long shared
                                       coverage lists; JSON retains complete ID arrays.
                                       Default: net working tree vs HEAD, including untracked files
                                       except ignored paths. --staged: index vs HEAD.
                                       --base <ref>: committed changes in <ref>...HEAD only.
                                       Uses the empty tree before the first commit.
                                       --short lists one quoted path per line with a single Git
                                       status and spec annotation, then advisory ready/blocked.
                                       A added, M modified, D deleted, R renamed, C copied,
                                       T type-changed, U unmerged, ? untracked or unknown.
                                       These are not git status --short's two index/worktree columns.
                                       Readiness checks only for the presence of a project/feature
                                       update when behavior changed; blocked still exits successfully.
                                       --short cannot be combined with --patch or --json.
                                       --patch includes the full patch; --json emits one object.
                                       Read-only git diff remains useful for detailed inspection.`},
	{"review", `  spec review [--staged|--base <ref>] [id...]   Advisory agent review of working-tree changes,
                                       grounded in the acceptance criteria of the specs those
                                       changes implement or affect plus .spec/patterns/ conventions.
                                       With no id, relevant specs are inferred from covers: overlap
                                       (a hint, not a promise — uncovered changes are reported).
                                       --staged reviews the index; --base <ref> reviews <ref>...HEAD.
                                       Writes the full report as .spec/tmp/REVIEW_<scope>.md;
                                       stdout is the scope, report path, and verdict.
                                       Reports are transient handoff artifacts; a successful
                                       spec commit removes pending REVIEW_*.md files.
                                       Exit codes: 0 clean, 1 findings, 2 operational failure.
                                       Uses the review agent class (review_agent/review_agent_cmd,
                                       agents.review.*), falling back to the base agent`},
	{"acceptance", `  spec acceptance [--base <ref>] [--json] <id>...
                                     Independently review implemented specs' acceptance criteria
                                       against the diff (working tree, or commits since --base)
                                       and record a satisfied|unsatisfiable|failed verdict with
                                       evidence. Advisory: never rewrites code or unsets status.
                                       Exit codes: 0 all satisfied, 1 a non-satisfied verdict,
                                       2 operational failure. Uses the review agent class.
                                       After apply, acceptance_review: ask|auto|off controls an
                                       automatic pass (ask prompts unless --yes; off skips)`},
	{"covers", `  spec covers [--infer] [id...]      Show (or infer from git history) the files each spec covers.
                                       --infer ranks candidates by co-change evidence. Bare --infer
                                       writes strong evidence for empty covers and suggests moderate
                                       and weak ones; naming ids writes their full inference`},
	{"verified", `  spec verified <id>...              Mark specs as checked and accurate (clears drift until code changes)`},
	{"skill", `  spec skill                           List enabled skills (source + status + description)
                                       and local dirs spec doesn't manage
  spec skill library                    The vault: every library entry with its
                                       enablement (enabled repo|global / not enabled)
  spec skill which <name>               Show a skill's resolved source (repo/library/managed-global dir)
  spec skill diff <name>                Diff installed copies vs source (--library: repo vs library)
  spec skill use|unuse <name>           Enable/disable a library skill here (--global: global baseline)
  spec skill adopt|push <name>          managed → repo-owned fork · repo skill → library
  spec skill rm <name>                  Delete a repo skill + its installs (--library: library entry)
  spec skill new|edit|view|refine <name>   Manage skills (--library: library file, --local: repo copy,
                                       new --no-edit: scaffold without opening $EDITOR)
  spec skill import [<name|path|url> [<name>]]   Pull a skill into .spec/skills/ (bare: all local
                                       dirs; repo root or git URL picks a .spec/skills entry;
                                       --library: into the library; in-repo sources are moved)
  spec skill check|sync [--force]       Verify / regenerate installs — links to the source
                                       --global checks desired and recorded paths, not unrelated
                                       local skills; --quiet shows problems only
                                       Sources in .spec/skills/ are tracked; generated skill
                                       targets are install output and should stay untracked`},
	{"verify", `  spec verify                        Run all configured verify checks, in order.
  spec verify <id>                   Select checks using the named spec's covers: list.
  spec verify --changed              Select using staged, unstaged, and untracked non-ignored
                                     paths, including deletions and both names of renames.

  In .spec/config.yml (overrides global verify:), mix plain commands with path mappings:
    verify:
      - spec validate
      - command: go test ./internal/parser/...
        paths: ["internal/parser/**"]

  Commands use plain argv (quotes group arguments; no implicit shell). Plain commands
  always run. Paths are repository-relative globs: * and ? stay within a component;
  a whole ** component matches zero or more components. A spec's coverage selects
  overlapping checks or checks whose overlap cannot be ruled out.

  Missing coverage, no changed paths, or no mapped match warns and runs the full suite.
  Targeted verification is interim feedback, not the full gate. Use bare spec verify
  for the full suite. Apply and commit --verify still run all checks; precheck is unchanged.`},
	{"build", `  spec build                         Run configured build: commands (plain argv,
                                       no shell — the canonical "build this repo")`},
	{"clean", `  spec clean                         Run configured clean: commands from the repo root.
                                       Runs all commands even after a failure, with agent_timeout
                                       per command. Exits non-zero on failure; no commands is a no-op.
                                       Explicit only: no prompt, no inferred deletion targets.
                                       Plain argv, no implicit shell (use sh -c if needed).`},
	{"deploy", `  spec deploy                        Run the deploy: pipeline — steps are dependent,
                                       stops on the first failure`},
	{"audit", `  spec audit                         Run configured audit: health checks — PASS /
                                       WARN (a finding: command ran, exit non-zero) /
                                       FAIL (could not run). All commands run; exits
                                       non-zero on findings. Non-gating: no spec gate
                                       ever invokes it`},
	{"probe", `  spec probe                         Stream configured status commands on demand.

  Set probes: [bun run scripts/status.ts, pm2 list] in .spec/config.yml or the
  global config. The repo list replaces the global list; [] disables it.
  Commands run in order from the repo root with the inherited environment and
  agent_timeout per command (seconds). Quotes group arguments; no implicit shell.
  Unlike spec audit, probe streams output without verdicts. Nonzero child exits
  and timeouts are reported but do not fail spec probe. Start errors fail the
  invocation after the remaining probes run. Invalid config, setup or output
  errors, and interruption also cause a nonzero exit.`},
	{"tui", `  spec tui                           Launch the configured terminal dashboard.

  Set tui: make dashboard in .spec/config.yml or the global spec config.
  The repo value replaces the global value. Use one command string, not a list.
  The command runs interactively from the repo root with the same terminal
  and no timeout. Quotes group arguments; there is no implicit shell.
  Ctrl-C reaches the dashboard directly, and spec returns the dashboard's exit
  status. No arguments are accepted. Without a command, spec tui fails with
  configuration guidance; it does not fall back to spec web.`},
	{"describe", `  spec describe                      Detected stack — manifests (go/js/python/…,
                                       incl. one level deep as Subprojects),
                                       package manager + health, frameworks (svelte/
                                       astro/next/…), tooling files`},
	{"migrate", `  spec migrate [name] [--dry-run]    Convention migrations — bare audits each known
                                       migration against this repo; named applies it
                                       (--dry-run previews, --no-verify skips the
                                       post-migration build)`},
	{"precheck", `  spec precheck                      Run configured pre_commit checks (what the
                                       pre-commit hook and spec commit run)`},
	{"config", `  spec config                        Show effective configuration
  spec config init [global|repo] [--force]   Write config template (--force regenerates)
  spec config edit [global|repo]     Open config file in $EDITOR (or editor: key)
  spec config set <path> <value> [global|repo]
                                       Write agents.GROUP.model/effort in the
                                       structured agents block (repo default)
  spec config keys                   List all supported config keys (scope + description)
  spec config preset list            List reusable config presets (built-in, repo
                                       .spec/presets/, global ~/.config/spec/presets/)
  spec config preset show <name>     Print a preset's keys, risk classes, and source
  spec config preset apply <name>    Merge a preset into .spec/config.yml (--global for
                                       the global file); clean/deploy/release/agent need
                                       --include-risky; --force replaces existing keys;
                                       never runs the commands it writes
  spec config preset save <name>     Save this repo's build/verify/... settings as a
                                       preset (--keys a,b; --global; --force)
  (spec init --preset <name> applies a preset and writes its scaffold files)
  spec config suggest [--apply [--include-risky]]      Propose config entries — a configured agent
                                       inspects the repo; otherwise detection (CI,
                                       manifests, Makefile); --apply appends
                                       missing checks/local-write keys to .spec/config.yml;
                                       --include-risky also allows clean/deploy/release/agent;
                                       risk labels are advisory, not safety guarantees;
                                       model guidance is advisory;
                                       model/effort are never auto-applied

  Cleanup suggestions are detected without an agent: a string scripts.clean
  in root package.json (package-manager run clean), or a literal clean target
  in the root Makefile (make clean). These entrypoints may delete files.
  Review them before applying or running them. Applying configuration does
  not run cleanup; invoke spec clean separately.`},
	{"web", `  spec web [--port N] [--host ADDR]   Web interface — prints ephemeral Basic Auth credentials
                                       (defaults: web_port/web_host from config)`},
	{"update", `  spec update [tag] [--verbose]      Self-update to a release (default: latest);
                                       post-update sync reports problems only (--verbose shows
                                       managed installs); unrelated user-local skills are ignored`},
	{"version", `  spec version                       Print version`},
	{"help", `  spec help [command|topic]           Full help, one command's block, or a topic guide (hooks, skills)`},
	{"completion", `  spec completion <bash|zsh|fish> [--install]   Print a completion script (or install it to your shell dir)`},
}

// commandHelpDetails is printed only when help is requested for a command.
var commandHelpDetails = map[string]string{
	"check": `  Installed skill gates (pre-invoke.py) warn if not in pre_apply_skills:
  or pre_accept_skills: for the scope being checked. To suppress the advisory,
  set lint_ignore: [dormant-skill-gate].

  Model warnings use the local Freehand catalog. There is no Devin catalog
  lookup or Claude model validation.`,
	"config": `  Model suggestions use the local Freehand catalog or the Devin account
  catalog. Claude does not have a catalog lookup.

  Claude and Freehand support structured model and effort. Codex and Devin
  support model only; for Devin select the desired UID (e.g. swe-2-1-high).

  Agent settings are reported under dotted paths, e.g. agents.base.harness.
  Write nested YAML rather than a literal dotted key:
    agents:
      base:
        harness: freehand
  The legacy flat key agent: freehand is also accepted. The report's source
  annotation shows which input was used. See spec config keys for mappings.`,
}

var CommandDocByName = func() map[string]string {
	m := map[string]string{}
	for _, d := range CommandDocs {
		m[d.Name] = d.Block
		if details := commandHelpDetails[d.Name]; details != "" {
			m[d.Name] += "\n\n" + details
		}
	}
	m["list"] = m["ls"]
	return m
}()

var Usage = func() string {
	var b strings.Builder
	b.WriteString("spec — offline specification management\n\nUsage:\n")
	for _, d := range CommandDocs {
		b.WriteString(d.Block)
		b.WriteString("\n")
	}
	b.WriteString(`
Configuration: spec help config explains configuration commands;
spec config keys lists settings and where to set them.

Guides: spec help writing · spec help hooks · spec help skills — how-tos
beyond command syntax (spec help writing covers spec-writing craft).
`)
	return b.String()
}()
