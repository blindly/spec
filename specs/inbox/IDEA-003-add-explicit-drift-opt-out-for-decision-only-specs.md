---
created: 2026-12-03
id: IDEA-003
status: new
title: Add explicit drift opt-out for decision-only specs
type: idea
---

# Add explicit drift opt-out for decision-only specs

## Notes

`spec drift` warns permanently about system objects with no `covers:` data.
Some ADRs are negative or decision-only records with no code to cover, while
project specs may be too broad for file inference. Consider an explicit marker
such as `drift: false` or `covers: none`, with validation and docs, so an
intentional absence is distinguishable from missing bookkeeping.
