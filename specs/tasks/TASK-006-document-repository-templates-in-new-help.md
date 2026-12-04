---
commit: 0dfb7f2997ff95d2d4c9719de7442929cb4f0b83
completed: 2026-12-03
created: 2026-12-03
id: TASK-006
kind: bug
result: The shared new-command help now documents repository template filenames, supported types, the idea exclusion, the title token, and the no-frontmatter rule, with regression coverage.
status: implemented
title: Document repository templates in new help
type: task
---

# Document repository templates in new help

## Problem

`spec help new` explains creation flags but not where repository-specific
templates live or how they are named. Users cannot discover from the command
help that `.spec/templates/feature.md` is the override for feature specs, or
that idea templates are unsupported.

## Plan

1. Add the repository template naming convention and title-token rules to the
   shared `new` command help block.
2. Add a regression test for `spec help new` / `spec new --help`.
3. Update FEAT-060 so the living spec includes command-help documentation.

## Spec Impact

Update FEAT-060: repository template documentation now includes the `new`
command help in addition to the README and bundled spec skill.

## Acceptance Criteria

- [x] `spec help new` names `.spec/templates/<type>.md`, lists the supported
  types, excludes idea templates, and mentions `{{.Title}}` plus the
  no-frontmatter rule.
- [x] `spec new --help` prints the same guidance through the shared command
  help source.

## Outcome

The shared new-command help now documents repository template filenames, supported types, the idea exclusion, the title token, and the no-frontmatter rule, with regression coverage.
