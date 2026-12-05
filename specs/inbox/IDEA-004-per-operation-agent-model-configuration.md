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

Design analysis (2026-12-05 discussion):

Model selection is harness-specific launch detail: flags differ per harness
(`--model`, `-m`, env vars like `ANTHROPIC_MODEL`), model names are
harness-relative, and harness CLIs churn. Spec should not understand models
at all — `agent_cmd` already expresses harness+model+flags in one string
(`claude --model opus -p {prompt}`). The feature is honestly per-operation
launch resolution; model is just the most visible thing users will vary.

Options considered:

- Per-operation `*_agent_cmd` only: zero harness knowledge in spec, works
  with every current/future harness, simple resolution
  (operation key → agent_cmd → agent → none). Cost: users repeat full
  incantations, and reproducing adapter flags by hand (e.g. codex's
  `exec --skip-git-repo-check --dangerously-bypass-approvals-and-sandbox`)
  is error-prone — that's why known adapters exist.
- First-class per-operation `*_model` keys with adapters splicing model
  flags: nicer UX but a maintenance surface (flag/env divergence, harness
  churn), plus a semantic wrinkle — model names are harness-relative, so
  changing the harness must drop the inherited model.
- Composite syntax (`refine_agent: claude/opus`): sugar with parsing
  ambiguity and the same coupling problem. Rejected.

Recommendation: v1 is per-operation `*_agent` and `*_agent_cmd` keys (plus
`*_agent_env`/`*_agent_timeout` if justified — env vars are a free model
channel for harnesses that read them). No model keys anywhere; models ride
inside `*_agent_cmd`. If usage later shows repetition is the real pain
point, add model-key sugar with adapter injection as a separate feature.

Open questions:

- Config shape detail: flat per-operation keys vs a map; `commit_agent` is
  already a bool — naming conflict to resolve.
- Which operations get overrides — refine/apply only, or every agent call
  (draft, commit, advise, drift review, config suggest, fact discover)?
- Precedence with global vs repo config layering.
- Exact per-operation inheritance of `agent_timeout` and `agent_env`.
