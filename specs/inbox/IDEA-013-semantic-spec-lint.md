---
created: 2026-12-05
id: IDEA-013
status: new
title: Semantic spec lint
type: idea
---

# Semantic spec lint

## Notes

Validation enforces structure, but specs can still be structurally valid and operationally misleading. Examples include implemented specs with unchecked acceptance criteria, empty required sections, living documentation written as future plans, or status/version contradictions.

Add semantic lint rules as warnings or check failures, potentially shared with `spec-ready`. Rules should be conservative and configurable because prose false positives are inevitable.

Open questions: initial rule set, warning versus failure severity, per-repo configuration, whether autofixes are appropriate, and how this interacts with agent refinement rather than replacing it.

