---
covers: [specdiff.go, specdiff_test.go, review.go, drift.go, main.go, help.go, completion.go, README.md, skills/spec/SKILL.md, spec_test.go]
created: 2026-12-10
id: FEAT-096
status: draft
title: spec-aware diff readiness report
type: feature
---

# spec-aware diff readiness report

## Summary

`spec diff` is a read-only, offline inspection command that interprets a
selected git diff through the repository's spec coverage. Instead of only
showing patch text, it reports which changed behavior files are covered by
living project/feature specs, which are uncovered, which spec files changed,
and whether the diff appears to carry the governing spec update required
before `spec commit`. Optional patch and JSON output make the same inspection
useful to humans and harnesses.

## Motivation

The spec workflow already tells agents to check, before `spec commit`, that
a behavior-changing diff includes the governing `specs/` update. Raw `git
diff` cannot answer that question: it shows text changes but not which specs
cover the changed files, which files are ungrounded, or whether the spec
update present is a living PROJ/FEAT specification rather than only task
execution history. `spec review` answers deeper correctness questions but
requires an agent and is deliberately advisory, while `spec commit` discovers
missing attestation only at the commit boundary. A fast deterministic
inspection command closes that gap without replacing either raw git or
agent-driven review.

## Requirements

Addresses: REQ-014

- Add `spec diff [--staged|--base <ref>] [--patch] [--json]`.
- The default diff is the working tree relative to `HEAD`, including staged,
  unstaged, and untracked changes — the same pre-commit surface `spec
  commit` will stage. `--staged` inspects only the index. `--base <ref>`
  inspects the committed range `<ref>...HEAD` for post-commit/pre-push
  orientation and excludes untracked files. `--staged` and `--base` are
  mutually exclusive.
- An empty selected diff is a valid clean state: print that there are no
  changes and exit successfully. Operational failures (not a spec repo, not
  a git worktree, invalid arguments, or git failures) exit nonzero with a
  clear diagnostic.
- The command is deterministic, read-only, offline, and does not invoke an
  agent. Coverage or readiness findings never mutate files and never block
  the caller; uncovered files or missing governing spec updates are
  advisory output, not failure exit statuses.
- Classify `specs/` files as spec updates and `.spec/` files as spec
  workflow state. They are shown separately and are never reported as
  uncovered behavior merely because no `covers:` entry names them.
- Classify files outside `specs/` and `.spec/` as behavior-surface files for
  the advisory readiness summary, matching the existing commit-gate
  boundary. Match those files against `covers:` entries using the same path
  matching semantics as drift/review coverage.
- Governing coverage comes from active, non-archived, non-deprecated,
  non-rejected project and feature specs of any status. Implemented specs
  count because they describe current behavior; draft/accepted specs count
  because they may govern work in progress. A file covered by several specs
  displays all covering ids in deterministic order.
- Task `covers:` entries are execution history rather than living behavior
  documentation. When a behavior file is covered only by task specs, show
  that association separately as execution coverage; it does not count as
  governing project/feature coverage in the readiness summary.
- Behavior-surface files with no governing project/feature coverage are
  listed as uncovered. This includes files with no coverage at all and
  files covered only by task execution history, with the distinction visible
  where applicable.
- The readiness summary mirrors the spec workflow contract without trying
  to infer intent: if no behavior-surface files changed, report a
  process/spec-only diff; if behavior-surface files changed, report whether
  a project or feature spec file also changed. When no project/feature spec
  changed, explain that `spec commit` will need either the governing spec
  update or an appropriate spec-neutral attestation/exemption. `spec
  commit` remains the enforcement point.
- Default human output is compact and deterministic: diff source, file
  count and summary stats when available, covered behavior files annotated
  with spec ids, execution-only coverage, uncovered behavior files, spec
  updates, spec workflow files, and the advisory readiness line. It does
  not print patch text unless `--patch` is given.
- `--patch` appends unified patch output for the selected diff. Default
  working-tree mode renders untracked text files as new-file diffs; binary
  files are named without embedding binary content. Patch output is
  explicitly requested, so it is not truncated for prompt economy the way
  agent-review input is.
- `--json` emits stable machine-readable output containing the selected
  source, file classifications, covering spec ids, uncovered files, spec
  updates, summary counts, and readiness booleans/reason strings. With
  `--json --patch`, the patch is included as a JSON string field rather
  than mixed with human output.
- Document the command in `spec help diff`, top-level help, shell
  completion, README, and the bundled spec skill. The skill should position
  `spec diff` as the normal pre-commit orientation command while keeping
  read-only `git diff` legitimate for detailed patch inspection.

## Design

### Diff selection

Reuse or extract the diff-source logic already used by `spec review` so the
two commands agree about the meaning of working-tree, `--staged`, and
`--base` selection. Unlike review input, `spec diff --patch` should not use
the agent-prompt per-file truncation budget. If shared helpers currently
couple collection with truncation, split collection from prompt budgeting
rather than duplicating conflicting git logic.

### Classification and coverage

Build one deterministic file inventory for the selected diff, then classify
each path in this precedence order:

1. `specs/` — a spec update. Resolve the path to a loaded spec when possible
   so output can show id, type, and status. Unresolvable or malformed spec
   files still appear as spec-update paths without making the command fail.
2. `.spec/` — spec workflow state.
3. everything else — behavior surface for the advisory commit-readiness
   summary.

For behavior-surface paths, use `coveredBy` semantics to collect covering
project/feature specs and, separately, task specs. Archived, deprecated,
and rejected specs do not contribute. Sort paths and ids deterministically.
A file may legitimately have several governing specs; display all of them
rather than choosing one arbitrarily.

### Human output

The exact layout may evolve, but the information order should be stable.
Example:

```text
Diff: working tree vs HEAD — 5 file(s) (+120 -18)

Covered behavior:
  commit.go — FEAT-037
  review.go — FEAT-037, FEAT-086

Execution coverage only:
  commit_test.go — TASK-020

Uncovered behavior:
  tools/new_tool.py

Spec updates:
  specs/features/FEAT-096-spec-aware-diff-readiness-report.md — FEAT-096 (feature, draft)

Spec workflow:
  .spec/config.yml

Readiness: behavior files changed; project/feature spec update present (advisory)
```

Sections with no entries may be omitted except for the diff header and
readiness line. When no behavior-surface files changed, the readiness line
says the diff is spec/process-only. When behavior changed without a
project/feature spec update, the line names the missing governing update
and the need for either that update or a spec-neutral attestation.

### JSON output

Use one JSON object with stable snake_case fields. The initial shape should
include at least:

- `source` and `base`/`staged` selection information;
- `files`, each with `path`, `classification`, and `covering_specs` or
  `execution_specs` arrays as applicable;
- `spec_updates` with paths plus resolved `id`, `type`, and `status` when
  available;
- `uncovered_behavior` as a path list;
- `summary` counts for total, behavior, covered, uncovered, spec-update,
  and spec-workflow files;
- `readiness` with booleans for behavior changes and governing spec update
  presence plus a human-readable `reason`;
- optional `patch` when requested.

The schema is additive: later fields may be added, but existing field names
and meanings must remain stable once the feature ships.

### Non-goals

- Not a replacement for `git diff` as a general patch tool.
- Not an agent review and not a correctness judgment; `spec review` remains
  the adversarial review command.
- Not a new enforcement gate in this feature. A future `--check` mode or
  hook integration can be considered separately after the advisory output
  proves useful.
- Not stronger coverage inference. This command uses explicit `covers:`
  metadata; confidence-ranked inference remains the separate concern in
  IDEA-011.

## Acceptance Criteria

- [ ] `spec diff` reports a clean empty diff successfully and rejects
      mutually exclusive or invalid diff-source arguments.
- [ ] Default working-tree output includes staged, unstaged, and untracked
      paths; `--staged` excludes unstaged/untracked paths; `--base <ref>`
      inspects the committed range and excludes untracked paths.
- [ ] Behavior files are annotated with all covering active project/feature
      specs in deterministic order, including implemented specs and work in
      progress specs.
- [ ] Task-only coverage is visibly distinguished from governing
      project/feature coverage and does not satisfy the governing-coverage
      readiness signal.
- [ ] `specs/` and `.spec/` paths are classified separately and never
      reported as uncovered behavior.
- [ ] Behavior files with no governing project/feature coverage are listed
      as uncovered without causing a failure exit status.
- [ ] Readiness output distinguishes spec/process-only diffs, behavior
      diffs with a project/feature update, and behavior diffs missing one,
      while identifying `spec commit` as the enforcement point.
- [ ] `--patch` includes unified patch output only when requested, renders
      untracked text files in default mode, and does not embed binary file
      content.
- [ ] `--json` emits the documented stable metadata shape, and `--json
      --patch` carries patch text in a JSON field.
- [ ] The command performs no mutation, network access, or agent invocation.
- [ ] Help, completion, README, and the bundled spec skill document the
      pre-commit orientation workflow and the continued legitimacy of
      read-only `git diff`.
- [ ] Regression tests cover classification precedence, multiple covering
      specs, task-only coverage, empty diffs, patch/json modes, base/staged
      selection, readiness wording, and operational failure paths.
