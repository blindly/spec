---
created: 2026-12-03
id: IDEA-002
status: new
title: Resolve FEAT-061 global secret store design questions
type: idea
---

# Resolve FEAT-061 global secret store design questions

## Notes

FEAT-061 exists but is still a raw draft. Before it can be accepted, resolve
repo opt-in semantics, repo-local versus global precedence, consistent lookup
rules across `{secret:key}`, `spec fact get`, and `agent_env`, and how to show
key scope while keeping values masked. This is probably a refinement/design
task rather than a new competing feature.
