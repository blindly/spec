---
acceptance: satisfied
acceptance_agent: freehand
acceptance_at: 2026-12-18T16:05:02Z
covers: [internal/cmdreview/diff.go, internal/cmdreview/specdiff.go, internal/cmdreview/specdiff_test.go, internal/cmddoc/help.go, skills/spec/SKILL.md, skills/spec_test.go, completion_test.go, internal/cmdhelp/completion.go]
created: 2026-12-18
id: FEAT-120
promoted_from: IDEA-028
status: implemented
title: Compact spec diff --short status
type: feature
verified: 5e92335627e517fe51684ff4dd0eac41589142e3
---

# Compact spec diff --short status

## Summary

Add `spec diff --short` as a spec-aware complement to `git status --short`. It renders the selected diff as one compact line per reported path, followed by an advisory readiness line. It uses the existing diff inventory, classification, coverage correlation, and readiness calculation rather than performing a separate detection pass.

The managed `spec` skill should distinguish raw worktree orientation (`git status --short`), spec-aware diff orientation (`spec diff --short` for people or `spec diff --json` for automation), and repository and spec health (`spec status --json`).

## Motivation

The existing human-readable `spec diff` report is useful for detail, but its grouped sections are too verbose for a quick scan. Raw Git status is concise but cannot show whether behavior files are covered by governing specs or whether those specs changed in the selected diff.

## Requirements

Addresses: REQ-016, REQ-018.

- Provide a compact, deterministic view without changing the meaning of existing diff selection, coverage, or advisory readiness.
- Keep detailed human and JSON output available and unchanged except for any additive inventory metadata needed to retain change status.
- Document the option in command help and the managed skill.

## Design

### Selection and inventory

`--short` supports the existing default, `--staged`, and `--base <ref>` selections and their existing validation. It renders the same deduplicated, sorted path inventory as the report, including untracked files in the default selection. It does not invoke a second Git scan.

Retain the status from the existing Git inventory in the report. Expose it
additively in JSON as `change_status` with optional `change_role` and
`related_path` for rename/copy endpoints, sharing the inventory work with
TASK-023. Detailed human output, review's path selection, classification,
and coverage semantics are unchanged.

### File lines

Use the form `<status> <quoted-path>  <annotation>`, in report path order. Quote every path using Go string-literal escaping so spaces, quotes, tabs, newlines, and non-ASCII characters cannot create ambiguous or extra output lines.

- Use Git's leading status letter: `A` added, `M` modified, `D` deleted,
  `R` renamed, `C` copied, `T` type-changed, or `U` unmerged, when reported
  for the selected comparison. Untracked additions and unknown status use
  `?`. A net modification or rename can have a path that is untracked in
  the index; use the net status in that case. This is not Git short status's
  two-column staged/unstaged display.
- Keep both endpoints of a rename or copy reported by Git, with one line per
  path. Label endpoints with `rename-from` / `rename-to` or `copy-from` /
  `copy-to` and the quoted counterpart path; apply each path's own
  classification and coverage annotation. If records share a path, prefer
  unmerged, then rename/copy destinations, then sources, then other known
  statuses, then `?`. Ties keep the first raw record in Git's order. This
  choice does not affect which version of a spec is read for classification
  or coverage correlation.
- For behavior paths, use `uncovered` if there are no governing coverers, including task-only coverage. Otherwise show `covering: <IDs>` and `updated: <IDs>` in deterministic ID order; use `updated: none` when none changed. This makes partial updates distinguishable from all coverers changing. Task coverage does not count as governing coverage.
- For spec and workflow paths, use `spec` and `workflow` respectively instead of `uncovered`. These classifications follow the existing report.

### Readiness and options

Finish with `ready` when there are no behavior changes or the report's project/feature-update presence signal is true. Otherwise print `blocked: <reason>`, using the report's advisory reason. The label is a shorthand for that existing mechanical signal: it does not assert that changed specs cover every file or that a commit will pass. Uncovered paths and partial correlation do not independently change it.

For an empty diff, print only `ready`. A blocked advisory remains a successful command; invalid arguments and operational failures retain their existing nonzero exits and diagnostics.

Reject `--short` combined with either `--json` or `--patch`, with an actionable diagnostic. JSON remains the machine-readable interface and patch output remains available through the existing modes.

## Acceptance Criteria

- [ ] Default, staged, and base selections produce deterministic short output from the same selected inventory and coverage data as the existing report; existing selection errors remain errors.
- [ ] Added, modified, deleted, type-changed, unmerged, untracked, and unknown changes have distinguishable documented status letters. Rename and copy endpoints are identified with their quoted counterparts, and path deduplication is deterministic.
- [ ] Every reported path has exactly one file line; paths containing spaces, quotes, tabs, newlines, and non-ASCII characters cannot break the line format or obscure the path.
- [ ] Uncovered and task-only behavior paths say `uncovered`; covered paths show all governing IDs and the updated subset, including none, some, and all updated. Spec and workflow paths have their own annotations.
- [ ] Empty and spec/process-only diffs end in `ready`; behavior changes with a project/feature update end in `ready`; behavior changes without one end in `blocked: <reason>`. The latter still exits successfully, and the output is described as advisory.
- [ ] `--short --json` and `--short --patch` fail with clear diagnostics; existing human, JSON, and patch modes retain their documented behavior.
- [ ] Command help and the managed skill explain the new option and the distinction among Git status, spec-aware diff, and repository health. Tests cover the output, edge cases, and option conflicts.
