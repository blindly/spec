---
created: 2026-12-10
id: TASK-023
kind: bug
status: draft
title: expose change status in spec diff
type: task
---

# expose change status in spec diff

## Problem

The detailed human `spec diff` report does not distinguish added, modified,
deleted, renamed, type-changed, copied, or unmerged paths. Rename source and
destination paths have no visible relationship in that view. FEAT-120
retains the status and endpoint metadata and exposes it in short and JSON
output; reuse it here rather than changing Git collection.

This is actively misleading for spec updates: a deleted project or feature
spec can look like an ordinary update and contribute to the presence signal
without the report making the deletion obvious. Users must inspect the patch
or run raw git commands to understand what kind of change they are about to
commit, even though the inventory already saw the status.

## Plan

1. Reuse FEAT-120's inventory status and rename/copy relationship fields,
   already present in JSON. Do not remove or redefine existing fields.
2. Show concise change-kind annotations in human output for behavior files,
   spec updates, and workflow files. Make deleted and unmerged paths
   impossible to mistake for ordinary modifications.
3. Keep the existing readiness boolean meaning unchanged for compatibility:
   it remains a mechanical presence signal when a project/feature spec path
   changes. The new visibility makes deletions clear; it does not turn the
   advisory signal into a gate.
4. Update FEAT-096 and regression tests for the richer inventory contract.

## Spec Impact

Behavioral output bug fix. Update FEAT-096, which owns `spec diff` inventory,
human output, and JSON output. `spec review` should continue to use only the
path inventory and patch shape it already needs; preserving additional status
metadata must not change review behavior.

## Acceptance Criteria

- [ ] Every JSON file entry includes a stable change-kind field; existing
      path, classification, and coverage fields retain their meanings.
- [ ] Added, modified, deleted, type-changed, renamed, copied, and unmerged
      Git statuses are represented distinctly where Git exposes them.
- [ ] Rename/copy output exposes enough source and destination information
      for JSON consumers to reconstruct the relationship deterministically.
- [ ] Human output labels deleted and unmerged paths clearly and labels
      rename endpoints so they are not mistaken for unrelated edits.
- [ ] A deleted project/feature spec remains visible as a spec update, is
      clearly identified as deleted, and does not alter the documented
      compatibility meaning of the existing readiness boolean.
- [ ] Inventory counts remain based on the deduplicated path inventory
      defined by FEAT-096, and patch output is unchanged.
- [ ] Regression tests cover each supported status, rename paths with
      whitespace/control characters, unmerged entries, JSON compatibility,
      human wording, and preservation of `spec review` behavior.

## Outcome

TODO: record what changed when the task is done.
