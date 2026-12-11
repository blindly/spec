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

`spec diff` parses Git's raw status but discards it. Human and JSON output
cannot distinguish added, modified, deleted, renamed, type-changed, copied,
or unmerged paths. Rename sources and destinations both appear as ordinary
paths with no visible relationship, and an unmerged path is treated like an
ordinary behavior change.

This is actively misleading for spec updates: a deleted project or feature
spec can look like an ordinary update and contribute to the presence signal
without the report making the deletion obvious. Users must inspect the patch
or run raw git commands to understand what kind of change they are about to
commit, even though the inventory already saw the status.

## Plan

1. Extend the parsed inventory model to retain Git's raw status, normalized
   to a small documented set of change kinds: added, modified, deleted,
   renamed, copied, type-changed, unmerged, and other/unknown only as a
   compatibility fallback.
2. Preserve rename/copy relationship information where Git reports it, so
   JSON consumers can connect source and destination paths without parsing
   patch text.
3. Add the change kind additively to every JSON file entry. Include rename
   endpoints or relationship fields in a stable snake_case form. Do not
   remove or redefine existing fields.
4. Show concise change-kind annotations in human output for behavior files,
   spec updates, and workflow files. Make deleted and unmerged paths
   impossible to mistake for ordinary modifications.
5. Keep the existing readiness boolean meaning unchanged for compatibility:
   it remains a mechanical presence signal when a project/feature spec path
   changes. The new visibility makes deletions clear; it does not turn the
   advisory signal into a gate.
6. Update FEAT-096 and regression tests for the richer inventory contract.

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
