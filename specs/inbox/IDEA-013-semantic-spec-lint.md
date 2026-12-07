---
created: 2026-12-05
id: IDEA-013
status: refined
suggested_reason: This adds user-visible linting behavior with checkable rules, reporting, and configuration.
suggested_type: feature
title: Semantic spec lint
type: idea
---

# Semantic spec lint

## Notes

Structural validation can pass a spec that is still misleading or hard to act on: an implemented spec might have unchecked acceptance criteria, a required section might be empty, or living documentation might describe shipped behavior as a future plan. Status and version metadata can also contradict each other.

Add conservative semantic linting to flag likely problems with useful, actionable messages. It should complement structural validation and agent refinement, not claim to understand all prose or replace human judgment.

Start by considering rules that can be checked reliably, such as empty sections and unchecked criteria on implemented specs. Open questions: which status and version combinations are genuinely contradictory; whether findings belong in `spec validate`, a separate command, or both; and which should warn versus fail a check. Repos may need to configure or suppress rules to manage false positives. Also decide whether `spec-ready` should share these checks and whether any safe autofixes are worth offering.
