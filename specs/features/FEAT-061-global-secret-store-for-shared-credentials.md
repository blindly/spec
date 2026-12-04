---
created: 2026-12-03
id: FEAT-061
promoted_from: IDEA-001
status: draft
title: Global secret store for shared credentials
type: feature
---

# Global secret store for shared credentials

## Summary

When several repos use the same credential, rotating it means updating every copy in `.spec/secrets.yml`. Environment variables can pass credentials to agents, but `spec fact` has no shared store to manage.

Add a user-level secret store so a credential can be set or rotated once through `spec fact` and reused across repos. Keep values masked in listings and out of generated specs and agent prompts.

Should each repo opt in to individual shared keys, and should the same rule govern `{secret:key}`, `spec fact get`, and `agent_env`? If both stores have the same key, should the repo-local value win, or should the caller have to choose a scope? How should the CLI show which store supplied the key while keeping its value masked?

## Motivation

TODO

## Requirements

Addresses: TODO (list REQ-xxx ids this feature implements)

## Design

TODO

## Acceptance Criteria

- [ ] TODO
