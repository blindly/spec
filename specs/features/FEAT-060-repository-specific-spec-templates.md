---
covers: [internal/web/render.go, internal/repo/templates.go, skills/payload.go, internal/cmdspec/new.go, internal/cmdspec/draft.go, internal/cmdspec/refine.go, internal/cmdcheck/validate.go, internal/cmdspec/inbox.go, internal/repo/metadata.go, internal/cmdweb/web.go, internal/cmddoc/help.go, internal/cmdspec/templates_test.go, internal/cmdweb/templates_test.go, internal/repo/templates_test.go, templates_test.go, README.md, skills/spec/SKILL.md]
created: 2026-12-03
id: FEAT-060
status: implemented
title: Repository-specific spec templates
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Repository-specific spec templates

## Summary

Repositories can customize the Markdown generated for project, feature, task,
and ADR specs by committing a template for each type they want to customize.

## Motivation

Teams use different review checklists, prompts, and sections. A shared template
puts those expectations into each new spec without requiring manual edits.

## Requirements

Addresses: REQ-001, REQ-002, REQ-004, REQ-007

## Design

- Read `.spec/templates/<type>.md` relative to the repository root, with
  `project`, `feature`, `task`, and `adr` as supported types. Resolve each
  independently. A missing file uses the existing built-in behavior.
- Treat the file as a Markdown body and expand the literal `{{.Title}}` token
  to the requested title. Generate frontmatter through the existing creation
  path and apply the usual spec validation rules to the resulting document —
  except the required-section set: when a readable override exists, the
  template's own `## ` headings define the required sections (validation,
  lint's empty-section rule, and web-edit save all enforce the repo's
  format, not the built-in one; headings carrying `{{.Title}}` are dynamic
  and can't be required). Without an override the built-in required
  sections apply. Idea templates and imported documents are outside this
  feature's scope.
- Use the override in `spec new` and web spec creation. Pass the rendered
  feature template to the draft agent. When drafting falls back to offline
  creation, use the rendered override as the body if present.
- Agent prompts stay template-faithful (TASK-035): the refine prompt names
  the effective required sections and forbids renaming headings to
  canonical spec sections, and the draft/bootstrap/apply prompts reference
  the template's headings and concepts instead of hardcoded `## ` names —
  so agent-written bodies keep validating under the repo's format.
- Use the destination type's template when promoting an idea in the CLI or
  web UI. Preserve the template's prompts and insert idea notes at the start
  of the first level-two section for custom templates. If there is no such
  section, append the notes. Keep existing promotion metadata and dependency
  handling.
- Report unreadable, empty, or frontmatter-bearing overrides with the template
  path before creating a spec or changing the source idea. Document the file
  convention, title token, supported types, and required spec sections in the
  README, bundled spec skill, and `spec help new` command help.

## Acceptance Criteria

- [x] Each supported type uses its own repository override from both the root
  and subdirectories, and omitted overrides retain built-in behavior.
- [x] CLI and web creation render the same custom body for the same type and
  title while generating the standard frontmatter.
- [x] Agent and offline feature drafts use the custom feature template when
  present.
- [x] CLI and web promotion use the destination override and preserve idea
  notes, provenance, and dependency rewrites.
- [x] Invalid override files report their path without creating a spec or
  modifying the source idea.
- [x] A generated spec with missing required sections or invalid requirement
  references is reported by the existing validator; with an override, the
  required sections are the template's level-two headings (TASK-034).
- [x] `spec help new` and `spec new --help` name the template convention,
  supported types, idea exclusion, title token, and no-frontmatter rule.
