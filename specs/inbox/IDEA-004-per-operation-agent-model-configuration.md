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

Motivation: operations differ in difficulty, cost, and latency tradeoffs,
and reasonable users allocate model quality in opposite directions. Two
defensible allocation theories:

- Strong-refine / cheap-apply: design errors are latent and amplifying (the
  implementation "succeeds" at the wrong thing), while implementation errors
  are loud and recoverable (`verify:` fails, diffs get reviewed). Refinement
  is a small bounded prompt, so even the strongest model costs little there;
  apply is the token-hungry operation, so downgrading it saves the most. In
  spec-driven development, spec quality caps everything downstream.
- Cheap-refine / strong-apply: `spec accept` is an explicit human gate on
  design — the strong reviewer at refine time is the user. Apply has no
  human backstop beyond `verify:`, and it is the harder agentic task
  (long context, multi-step tool use, recovery from broken tests), so it
  needs the most capable model.

Which theory holds depends on factors that vary per repo and user: how
carefully humans review refines before accepting, how strong the repo's
`verify:` suite is, task complexity, and token-volume asymmetry. The
disagreement itself is the strongest argument for the feature: one global
`agent:` cannot express either allocation, let alone per-repo variation.
Small bounded operations (commit messages, advise, fact discovery) are
cheap-model candidates under both theories. Users may also want different
harnesses per operation (e.g. codex for apply, a quick CLI for commit
messages).

Open questions:

- Config shape: per-operation keys (`refine_agent:`, `apply_agent:`,
  `commit_agent` is already a bool — conflict?), a map
  (`agent_overrides: {refine: ...}`), or per-operation `*_agent_cmd`?
- Which operations get overrides — refine/apply only, or every agent call
  (draft, commit, advise, drift review, config suggest, fact discover)?
- Precedence with global vs repo config layering.
- Does the same apply to `agent_timeout` and `agent_env` per operation?
