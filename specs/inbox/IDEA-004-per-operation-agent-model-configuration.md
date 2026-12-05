---
created: 2026-12-05
id: IDEA-004
status: new
title: Per-operation agent/model configuration
type: idea
---

# Per-operation agent/model configuration

## Notes

Use a different model/agent for refinement than for apply. Today one
`agent:`/`agent_cmd:` serves every agent operation (draft, refine, apply,
commit messages, advise, drift review, fact discovery).

Motivation: operations differ in difficulty, cost, and latency tradeoffs.
Refinement, commit messages, and advice are small bounded tasks where a
cheaper/faster model is usually enough; `spec apply` implements whole specs
and benefits from the strongest model. Users may also want different harnesses
per operation (e.g. codex for apply, a quick CLI for commit messages).

Open questions:

- Config shape: per-operation keys (`refine_agent:`, `apply_agent:`,
  `commit_agent` is already a bool — conflict?), a map
  (`agent_overrides: {refine: ...}`), or per-operation `*_agent_cmd`?
- Which operations get overrides — refine/apply only, or every agent call
  (draft, commit, advise, drift review, config suggest, fact discover)?
- Precedence with global vs repo config layering.
- Does the same apply to `agent_timeout` and `agent_env` per operation?
