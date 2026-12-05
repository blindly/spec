---
name: spec-ready
description: Repository-local pre-apply gate that blocks spec apply when target specs are missing, template-like, or fail validation
---

# spec-ready

This repository-owned skill provides the `pre-invoke.py` hook configured in
`pre_apply_skills`. `spec apply` runs the hook before constructing execution
prompts; agents should not normally invoke it directly.

The gate is deterministic and read-only. It checks that every apply target is
a live spec, has no unresolved template placeholder lines, has type-specific
readiness content, and passes `spec validate`. When it fails, update the
named target spec and rerun `spec apply`; do not bypass the gate by generating
empty spec content.
