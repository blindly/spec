# Agent instructions

This repository uses spec for spec-driven development.

<!-- spec:creation-guide -->
- Start with spec search <topic> to find related specs or tasks. To create
  an entry, run the matching command directly, then fill in the generated file:
  - New behavior: spec new feature "<title>"
  - Bug fix: spec new task --kind bug "<title>"
  - Chore: spec new task --kind chore "<title>"
  - Design decision: spec new adr "<title>"
  - Unformed idea: spec idea "<title>"
  Leave .spec/templates/ alone unless asked to customize the repo's format.
  Run spec help new for more examples and spec validate after editing.
<!-- /spec:creation-guide -->

- Specs live in specs/ (project/, features/, tasks/, adr/, imported/); untyped
  ideas live in specs/inbox/ until promoted (spec promote).
- Each spec is markdown with YAML frontmatter (type, status, depends_on).
- Valid statuses are configured in .spec/config.yml (statuses:).
- .spec/facts.yml holds definite project facts, referenced as {fact:key}.
- Run spec check to validate specs and spec verify to run configured checks.
  After rebuilding the spec binary in this repo, run verification as
  `PATH="$PWD:$PATH" ./spec verify` when the change affects embedded skills
  or spec behavior; otherwise nested `spec validate`/`spec check` commands
  execute the older installed spec found on PATH.
- When implementing a spec, update its frontmatter status to implemented.
- Use tasks (TASK-xxx) for fixes, investigations, refactors, migrations, and
  chores; classify them with kind: bug|refactor|migration|investigation|chore.
  Record the intended Spec Impact before execution. Behavior-changing tasks
  require a PROJ/FEAT update in the same change. Use `spec done` for work
  completed outside `spec apply`; completed tasks are execution history.
  Keep living specs accurate as behavior changes.
- Run spec drift to find specs whose covered code changed since they were
  last updated; fix them, or spec verified <id> if still accurate. Never
  remove covers: entries to silence a drift flag — covers list what the
  spec describes; an accurate spec gets verified, not decoupled.
- A spec-managed pre-push hook blocks pushes that change files outside
  specs/ without a spec update; the commit-msg hook checks spec coverage at
  commit time, and a pre-commit hook runs the repo's configured
  pre_commit checks (spec precheck tests them). spec push runs the
  same gate in-process before pushing. Commit through `spec commit` with conventional-commit
  subjects: a non-feat: prefix (fix:, docs:, chore:, ...) or a
  `Spec-Exempt: <reason>` trailer (--exempt) attests spec-neutral work;
  --agent asks the configured agent to write the message and pick the
  attestation (a configured agent is the default;
  commit_agent: false or --no-agent overrides); `SPEC_SKIP=1 git push` bypasses
  the hook, and `spec push --force` is the one-shot spec push bypass.
- Repo-owned git hooks live in `.spec/hooks/<name>`: a same-named file
  replaces spec's default hook wholesale (invoke `spec hook pre-push` or
  `spec precheck` in the replacement if that behavior should stay), and other
  valid hook names add repo hooks. `spec sync` copies them into git's hooks
  dir as snapshots; it does not execute them live from the working tree.
- Run spec sync to regenerate spec-managed skill installs and git hooks
  when status/check report them stale or missing (spec skill sync remains
  the compatibility spelling).
- A VERSION file opts the repo into release versioning: `spec commit`
  refreshes the stamp, and `spec release` stamps a VERSION-only commit,
  pushes, and tags `v<stamp>` — only where repo config sets
  `release: true`.

<!-- spec:role -->
## Development role

This repo defines a development persona for agents: `.spec/role.md`, or a
shared persona selected by `persona:` in `.spec/config.yml` (library:
`~/.config/spec/personas/`). When one is set, adopt that persona and its
conventions for all work here.
<!-- /spec:role -->
