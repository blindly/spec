---
name: spec-ready
description: Managed global readiness gate that blocks spec apply or accept when target specs are missing, template-like, or fail validation
---

# spec-ready

This managed global skill provides the `pre-invoke.py` hook configured in
`pre_apply_skills` or `pre_accept_skills`. `spec apply` runs it before
constructing execution prompts; `spec accept` runs it before validation and
status writes. Agents should not normally invoke it directly. Enable it in a
repo with `pre_apply_skills: [spec-ready]`, `pre_accept_skills: [spec-ready]`,
or both; no `skills:` entry or repo copy is needed.

The gate is deterministic and read-only. It checks that every target is a
live spec, has no unresolved template placeholder lines, has type-specific
readiness content, and passes `spec validate`. When it fails, update the
named target spec and rerun the operation; do not bypass the gate by
generating empty spec content.
