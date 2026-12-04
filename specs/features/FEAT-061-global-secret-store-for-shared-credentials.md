---
created: 2026-12-03
id: FEAT-061
promoted_from: IDEA-001
status: accepted
title: Global secret store for shared credentials
type: feature
---

# Global secret store for shared credentials

## Summary

When several repos use the same credential, rotating it means updating every copy in `.spec/secrets.yml`. Environment variables can pass credentials to agents, but `spec fact` has no shared store to manage.

Add a user-level secret store so a credential can be set or rotated once through `spec fact` and reused across repos. Keep values masked in listings and out of generated specs and agent prompts.

## Motivation

TODO

## Requirements

Addresses: TODO (list REQ-xxx ids this feature implements)

## Design

A global secret is available to a repository only after the repo explicitly
opts in to that key, following the per-repo selection model used for shared
personas. Apply the same opt-in rule to secret placeholders, `spec fact get`,
and `agent_env` mappings.

Each repository has one effective secret per key. Reject linking a global
secret when the key already exists locally, and reject creating a local secret
with a key already linked to a global secret.

Open decisions include the opt-in syntax and how the CLI shows the source
while keeping values masked.

## Acceptance Criteria

- [ ] A global key is unavailable through all three lookup paths until the
  repository opts in to that key.
- [ ] Linking a global key or adding a repo-local key fails if it would
  introduce a duplicate in the repository.
