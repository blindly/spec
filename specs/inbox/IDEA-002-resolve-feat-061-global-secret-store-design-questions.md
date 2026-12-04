---
created: 2026-12-03
id: IDEA-002
status: new
title: Resolve FEAT-061 global secret store design questions
type: idea
---

# Resolve FEAT-061 global secret store design questions

## Notes

FEAT-061 now requires repositories to opt in to individual global keys
before they are visible through secret placeholders, `spec fact get`, or
`agent_env`. FEAT-061 also requires unique effective secret keys per repo.
Resolve the opt-in syntax and how to show key scope while keeping values
masked in FEAT-061.
