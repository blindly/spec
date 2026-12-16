---
created: 2026-12-16
id: TASK-034
kind: bug
status: implemented
title: spec validate ignores custom template sections
type: task
---

# spec validate ignores custom template sections

## Problem

FEAT-060 lets a repo commit `.spec/templates/<type>.md` to define its own
spec format, but the required-section check is a hardcoded map
(`requiredSections`) of the built-in section names. A repo that renames
or drops a section (e.g. `## Goal` instead of `## Summary`) produces
specs that fail `spec validate`/`spec lint`/web-edit save with
"missing section" — validation enforces the built-in format, not the
repo's.

## Plan

1. Add `requiredSectionsFor(root, specType)`: when a readable
   `.spec/templates/<type>.md` override exists, the required sections are
   its `## ` headings (headings containing `{{.Title}}` are dynamic and
   can't be required); otherwise the built-in map applies. Types outside
   the template surface keep no required sections.
2. Use it at the three enforcement sites: `spec validate`, `spec lint`'s
   empty-section rule (thread `root` through `lintSpecs`/`lintSpec`/
   `reportLint`), and the web editor's save-time section check.
3. Update FEAT-060 to document that required sections come from the
   effective template.

## Spec Impact

Updates FEAT-060 (validation enforces the repo template's sections, not
the built-in set).

## Acceptance Criteria

- [x] A repo `feature` template with renamed sections validates specs
  written in the new format; a spec missing a template section fails
- [x] Repos without overrides keep the built-in required sections
- [x] `spec lint` empty-section and the web editor use the same
  template-derived sections
- [x] Tests cover both

## Outcome

`requiredSectionsFor` in templates.go resolves the effective template's
level-two headings (skipping `{{.Title}}`-bearing ones); validate, lint's
empty-section rule (`lintSpecs`/`lintSpec`/`reportLint` take `root`), and
the web edit save guard all use it. FEAT-060 updated;
`TestValidateUsesRepoTemplateSections` covers both branches.
