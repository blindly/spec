---
created: 2026-12-05
id: IDEA-005
status: refined
suggested_reason: This adds durable, checkable behavior for expressing and reporting dependencies across local repositories.
suggested_type: feature
title: Cross-repo spec references
type: idea
---

# Cross-repo spec references

## Notes

Coordinated projects can have dependencies across repositories: for example, a Trust consumer feature may need an upstream ts-engine API feature. Today, a local dependency alone can't clearly express that relationship or show whether the upstream work is blocking progress.

Allow a spec to reference work in another local spec-managed repo, perhaps as `ts-engine:FEAT-020`. Resolve the reference through the repo registry or a local alias, without requiring a network service. Roadmap, validation, and advise could identify external dependencies separately from local ones and show enough upstream state to make blockers useful.

Questions to settle:

- What syntax and repo identity should references use, and are aliases portable between machines?
- What should happen when a repo, alias, or spec ID is missing or unavailable? Should validation warn or fail?
- Should commands read current upstream state directly or cache it, and how should stale state be shown?
- Which upstream statuses count as blockers, and how much detail belongs in roadmap and advise output?
- Should references be one-way and read-only, and how should cross-repo cycles be handled?
