---
created: 2026-12-03
id: IDEA-005
status: refined
suggested_reason: This adds observable validation behavior for proposed and accepted work across checking, approval, and execution.
suggested_type: feature
title: Detect unresolved template placeholders before approval
type: idea
---

# Detect unresolved template placeholders before approval

## Notes

A feature or task can have all the required headings and still contain an untouched `TODO` section, an empty acceptance criteria list, or a stub `Addresses:` line. Drafts need room for those placeholders, but they should be flagged once work is proposed. A proposed task can be applied directly, so checking only at approval would miss that path.

Have `spec check` point to the affected spec and section. Open questions: Which template markers are reliable enough to distinguish from intentional text? Which findings should block `spec accept` or `spec apply`, and which should stay warnings?
