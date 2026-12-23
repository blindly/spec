---
covers: [internal/cmdreview/specdiff.go, internal/cmdreview/specdiff_test.go, specdiff_test.go, internal/cli/exitcode.go, internal/cmdreview/review.go, internal/git/drift.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, README.md, skills/spec/SKILL.md, skills/spec_test.go, internal/cmdreview/review_test.go, review_test.go, internal/cmdreview/diff.go, internal/cmddoc/help_topics.go, help_topics_test.go, completion_test.go, internal/repo/store.go, internal/spec/spec.go, internal/spec/store.go, internal/git/git.go]
created: 2026-12-10
id: FEAT-096
status: implemented
title: spec-aware diff readiness report
type: feature
verified: 9df76e69d8e61a012be35c836c0eb55ead2c5c4e
---

# spec-aware diff readiness report

## Summary

`spec diff` is a read-only, offline command that interprets a selected Git
diff through the repository's spec coverage. It reports changed behavior
files and their governing specs, uncovered files, changed spec and workflow
files, and whether the diff includes a project or feature spec update.
Optional short, patch, and JSON output support quick orientation, detailed
inspection, and automation, respectively.

The report is advisory. It does not decide whether a change is
spec-neutral, whether a changed spec governs the behavior, or whether
`spec commit` will accept the change.

## Motivation

Before `spec commit`, the spec workflow asks authors to ensure that a
behavior-changing diff includes a governing `specs/` update. Raw `git diff`
shows changes but does not identify explicit spec coverage or distinguish
living project and feature specs from task execution history.

`spec review` provides a deeper agent-driven review; `spec commit` remains
the enforcement point. A deterministic inspection command gives authors
a fast orientation before either step.

## Requirements

Addresses: REQ-014

### Invocation and diff selection

- Add `spec diff [--staged|--base <ref>] [--short | [--patch] [--json]]`.
- By default, inspect the net working-tree changes relative to `HEAD`,
  including staged and unstaged tracked changes and non-ignored untracked
  files. This is the pre-commit surface that `spec commit` will stage.
- `--staged` inspects only the index relative to `HEAD`. `--base <ref>`
  inspects the committed range `<ref>...HEAD` and excludes working-tree,
  index, and untracked changes. `--staged` and `--base` are mutually
  exclusive.
- In a repository without `HEAD`, compare the working tree or index with
  the empty tree, as appropriate. `--base` requires a commit and a valid
  ref.
- A selected diff with no changes is a successful clean state. Invalid
  arguments, a non-spec repository, a non-Git worktree, invalid refs, and
  Git or other operational failures produce a clear diagnostic and a
  nonzero exit status.

### Classification and coverage

- Classify every selected path, with this precedence:
  1. `specs/`: spec update.
  2. `.spec/`: spec workflow state.
  3. All other paths: behavior surface for the advisory summary, matching
     the existing commit-gate boundary.
- Spec and workflow paths are shown separately and are never uncovered
  behavior merely because no `covers:` entry names them.
- Match behavior paths against explicit `covers:` entries using the same
  path-matching semantics as drift and review coverage. Report all matching
  active project and feature spec IDs in deterministic order.
- Governing coverage includes non-archived, non-deprecated, non-rejected
  project and feature specs regardless of status, including implemented
  specs and work-in-progress specs.
- Report matching task specs separately as execution coverage. Task
  coverage never counts as governing coverage. A task-only path is also
  uncovered, with that distinction visible.
- Resolve changed `specs/` paths to spec ID, type, and status when possible.
  Unresolvable or malformed files remain visible as paths and do not by
  themselves cause failure.

### Readiness and output

- If no behavior-surface files changed, report a spec/process-only diff.
  Otherwise, report whether a project or feature spec file changed.
- When behavior changed without a project or feature spec update, explain
  that `spec commit` needs the governing update or an appropriate
  spec-neutral attestation or exemption. Identify `spec commit` as the
  enforcement point.
- Presence of a project or feature spec update is only a mechanical signal:
  it does not prove that the update governs the changed files or satisfies
  the commit gate. Conversely, uncovered files and missing updates are
  advisory findings, not failure exit statuses.
- For each covered behavior file, correlate its governing coverage with the
  project/feature specs changed in the same selected diff (FEAT-097). Human
  and JSON output distinguish files with and without an updated covering
  spec, and readiness includes an aggregate count. Correlation refines the
  mechanical presence signal but remains advisory and does not change exit
  status or the meaning of the original presence boolean.
- Default human output is compact and deterministic: source, file count
  and summary statistics when available, covered behavior and spec IDs,
  execution-only coverage, uncovered behavior, spec updates, workflow
  files, and readiness. At or above the `sharedFileCoverers` threshold,
  replace exhaustive human ID lists with count-oriented shared-coverage
  summaries; JSON retains the complete arrays. Do not print patch text
  unless requested.
- `--short` shows one Git status letter, quoted path, and annotation per
  inventory path, then advisory `ready` or `blocked: <reason>` (FEAT-120).
  It reuses the report's classifications, correlations, and presence signal.
  It is mutually exclusive with `--json` and with `--patch`.
- `--patch` adds the complete unified patch for the selected diff. In
  default mode, include untracked text as new-file diffs. Name binary files
  without embedding binary content. Do not apply the agent-review prompt
  truncation budget.
- `--json` emits a single machine-readable object with stable snake_case
  fields for source, classifications, coverage, spec updates, counts, and
  readiness. With `--json --patch`, include the patch in a JSON string
  field; do not mix human output into stdout.
- The command is deterministic, read-only, and offline. It invokes no
  agent, does not modify repository or workflow files, and does not turn
  findings into a gate.
- Document the command in `spec help diff`, top-level help, shell
  completion, README, and the bundled spec skill. Position it as normal
  pre-commit orientation while retaining read-only `git diff` as a
  legitimate detailed patch-inspection tool.

## Design

### Diff selection

Reuse or extract the selection logic used by `spec review` so source
selection has the same meaning in both commands. Separate collection from
agent-prompt truncation if necessary: review may retain its prompt budget,
but `spec diff --patch` must not inherit it. Preserve existing review
behavior when extracting shared helpers.

Build one deduplicated, sorted inventory for the selected diff and use it
for both classifications and counts. Use Git's path-safe output rather than
assuming paths contain no whitespace or newlines. Include deleted paths;
for renames, retain enough old and new path information to avoid silently
losing either side's classification or coverage. The patch and inventory
must refer to the same selected surface. When patch output is requested,
request the raw inventory, numstat, and patch from one `git diff` process
and split the NUL-terminated inventory prefix from the patch suffix; do not
run separate inventory and patch diffs that can observe different worktree,
index, or ref states. Retain one display status per path from the same
inventory, including rename/copy roles and counterparts when Git reports
them. The original choice of side for spec metadata and review paths is
unaffected. Use a temporary index outside the worktree to include
untracked files in the net comparison without staging real changes. Disable
external Git drivers and filters and prevent lazy object fetching so
inspection stays read-only and offline.

### Classification and coverage

Use current repository spec metadata for coverage in every source mode,
with `coveredBy` matching semantics. Do not infer coverage from filenames
or patch contents. Sort
paths and IDs deterministically. A behavior file can have multiple
governing specs and can also have task execution coverage.

A changed spec counts toward the readiness presence signal only when it
can be identified as a project or feature spec. Other files under `specs/`,
including tasks and unresolvable files, remain spec updates but do not
satisfy that signal. A deleted or renamed spec must not be silently omitted
from the inventory; resolve metadata from an available selected-side
version where possible. The signal remains advisory even when a spec is
deleted.

After classification, intersect each behavior file's governing coverage with
the structurally valid current-side project/feature IDs in `spec_updates`
(FEAT-097). Report the intersection per file as `updated_covering_specs` and
aggregate how many covered behavior files have a non-empty intersection. The
legacy presence signal remains independent: an unrelated project/feature
update can make it true without satisfying per-file correlation.

### Human output

Keep the information order stable; empty sections may be omitted except
for the source header and readiness line. Human output compacts governing
or execution coverage lists at or above `sharedFileCoverers` to forms such
as `5 governing specs (shared coverage)` or `5 execution specs (shared
coverage)`; below the threshold it prints the complete ID list. Correlation
annotations still appear after the compacted coverage summary; at the same
threshold, updated-covering IDs collapse to a count such as `(updated: 5
covering specs)`. JSON never compacts or truncates the arrays. For example:

```text
Diff: working tree vs HEAD — 5 file(s) (+120 -18)

Covered behavior:
  commit.go — FEAT-037 (updated: FEAT-037)
  review.go — FEAT-037, FEAT-086 (no covering spec update)

Execution coverage only:
  commit_test.go — TASK-020

Uncovered behavior:
  commit_test.go
  tools/new_tool.py

Spec updates:
  specs/features/FEAT-096-spec-aware-diff-readiness-report.md — FEAT-096 (feature, draft)

Spec workflow:
  .spec/config.yml

Readiness: behavior files changed; project/feature spec update present; governing-spec correlation: 1/2 covered behavior files (advisory; spec commit enforces the workflow)
```

An empty selected diff explicitly says there are no changes. A diff with
behavior but no project or feature update names the missing update and the
need for that update or a spec-neutral attestation or exemption.

### JSON output

Emit one object, including for an empty diff, with at least:

- `source` (`working_tree`, `staged`, or `base`), `base` (the requested
  ref or an empty string), and `staged` (boolean);
- `files`, with each `path`, its `classification` (`behavior`,
  `spec_update`, or `spec_workflow`), `covering_specs` and
  `execution_specs` ID arrays, the sorted `updated_covering_specs`
  correlation array, and the boolean `governing_spec_updated`. Each entry
  also has `change_status` (`A`, `M`, `D`, `R`, `C`, `T`, `U`, or `?`).
  For rename/copy endpoints, `change_role` names the endpoint
  (`rename-from`, `rename-to`, `copy-from`, or `copy-to`) and
  `related_path` contains the counterpart's repo-relative path (FEAT-120);
- `spec_updates`, with paths and resolved `id`, `type`, and `status` when
  available;
- `uncovered_behavior`, including task-only paths;
- `summary` counts for `total`, `behavior`, `covered`, `uncovered`,
  `spec_update`, and `spec_workflow` paths, plus line `additions`, line
  `deletions`, and `binary` diff entries;
- `readiness` booleans `behavior_changed` and
  `project_or_feature_spec_updated`, integer counts
  `covered_behavior_files` and
  `covered_behavior_files_with_updated_covering_spec`, plus a human-readable
  `reason`;
- `patch` as a string only when requested (empty when there are no changes).

Counts are based on the deduplicated inventory. Arrays and IDs have
deterministic ordering. The schema is additive: once shipped, existing
field names and meanings remain stable.

### Non-goals

- Replace `git diff` as a general patch tool.
- Conduct agent review or judge correctness; `spec review` remains the
  adversarial review command.
- Add an enforcement gate, `--check` mode, or hook integration.
- Infer coverage beyond explicit `covers:` metadata; confidence-ranked
  inference remains a separate concern in IDEA-011.

## Acceptance Criteria

- [x] An empty selected diff reports no changes and exits successfully in
      human and JSON modes. Invalid or mutually exclusive source arguments,
      invalid refs, and non-spec or non-Git repositories fail clearly.
- [x] Default mode includes staged, unstaged, and non-ignored untracked
      paths; staged mode excludes unstaged and untracked paths; base mode
      reports the committed range without working-tree changes. Initial
      repositories without `HEAD` behave as specified.
- [x] Inventory and counts handle deleted paths, renames, and paths with
      whitespace or newlines without silently dropping changed paths.
- [x] Behavior paths show all matching active project and feature IDs in
      deterministic order, including implemented and work-in-progress
      specs; archived, deprecated, and rejected specs do not contribute.
- [x] Task-only coverage is visibly distinguished and also appears as
      uncovered; it does not count as governing coverage.
- [x] `specs/` and `.spec/` paths are classified separately and never
      reported as uncovered behavior. Malformed and unresolvable spec
      updates remain visible without causing failure.
- [x] Readiness distinguishes spec/process-only diffs, behavior diffs with
      a project/feature update, and behavior diffs without one. It is
      advisory and identifies `spec commit` as the enforcement point.
- [x] Covered behavior files report which covering project/feature specs
      changed in the same diff; human output distinguishes both correlation
      outcomes, readiness aggregates the correlation count, and unrelated
      spec updates do not satisfy per-file correlation (FEAT-097).
- [x] Findings, including uncovered files and missing updates, do not
      cause a nonzero exit status.
- [x] Patch text appears only when requested, includes untracked text in
      default mode, names binary files without embedding their contents,
      and is not truncated by the review prompt budget.
- [x] JSON contains the documented stable metadata and counts; combined
      JSON and patch mode puts patch text in the JSON object.
- [x] The command performs no mutation, network access, or agent invocation.
- [x] Help, completion, README, and the bundled spec skill document the
      orientation workflow and continued legitimacy of read-only `git diff`.
- [x] Human output compacts governing and execution coverage lists at or
      above `sharedFileCoverers` with deterministic count-oriented shared
      coverage wording, while smaller lists and JSON output retain every ID.
- [x] Regression tests cover selection, classification precedence,
      multiple governing specs, task-only coverage, shared-coverage
      compaction boundaries, empty diffs, patch and JSON modes, readiness
      wording, path edge cases, single-process inventory/patch collection,
      and operational failures. Shared-helper changes preserve `spec review`
      behavior.
