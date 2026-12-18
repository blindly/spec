---
covers: [internal/agent/catalog.go, internal/agent/run.go, internal/cmdskill/skill.go, internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/config/config.go, internal/cmddoc/help.go, README.md, internal/agent/command_regression_test.go, internal/cmdconfig/spec_test.go, internal/cmdcheck/spec_test.go, internal/cmdskill/skill_integration_test.go, internal/cmdskill/skill_test.go, internal/cmdconfig/suggest_test.go, suggest_test.go, internal/skills/agents.go, internal/skills/inspect.go, internal/skills/install.go, internal/skills/source.go, internal/skills/resolve.go, internal/skills/tracked.go, internal/agent/output.go]
created: 2026-12-05
depends_on: [FEAT-045, FEAT-068]
id: FEAT-071
status: implemented
title: first-class freehand agent support
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# first-class freehand agent support

## Summary

Support Microsoft's Freehand harness as a named agent adapter and as a
known skill-install target. `agent: freehand` launches the documented
headless agent mode with the prompt on standard input, while repo and
global skill sync place skills where Freehand actually reads them.

## Motivation

Freehand already has the interface `spec apply` needs: `freehand -p -`
reads the task from stdin, runs a real non-interactive agent loop, writes
the final summary to stdout, and reports failures through its exit status.
Users can spell that through `agent_cmd`, but the skill-dir integration is
the important missing piece: without a named mapping, global operational
skills are not installed into `~/.freehand/skills`, and repo configuration
falls back to generic targets rather than the harness-specific model.

Freehand is alpha software and deliberately unsandboxed. Spec should make
the integration explicit and documented, not pretend the harness is safer
or more stable than it is.

## Requirements

Addresses: REQ-004, REQ-017

- `agent: freehand`, `design_agent: freehand`, and
  `implementation_agent: freehand` resolve to the documented headless
  Freehand command.
- The adapter sends the prompt on stdin through `freehand -p -`; it does
  not place the prompt in argv or use `--json`, preserving the plain final
  summary contract used by draft/refine/advice operations.
- Repo-level Freehand skills target `.agents/skills`, which Freehand reads
  in trusted repositories.
- User-level Freehand skills target `~/.freehand/skills`.
- Configuration metadata, generated config templates, shell suggestions,
  targeted configuration help, and README document Freehand as a supported
  adapter. Generic CLI help does not name adapters (FEAT-028).
- Documentation states the two important operational caveats: Freehand is
  unsandboxed, and headless runs in an untrusted repository do not
  automatically load that repository's `AGENTS.md` or project skills.

## Design

Add a `knownAdapters` entry:

```text
freehand -p -
```

The adapter intentionally contains no `{prompt}` or `{prompt-file}`
placeholder. Spec's existing delivery rule therefore writes the prompt to
stdin. This avoids argv length limits and uses Freehand's documented
`-p -` headless input mode. stdout remains the final human-readable
summary, which existing draft/refine parsing can consume.

Add these skill-dir mappings:

```text
repo:   freehand → .agents/skills
global: freehand → ~/.freehand/skills
```

`.agents/skills` is preferred over `.freehand/skills` at repo scope
because it is already spec's cross-harness standard and Freehand reads it.
The user-level mapping is required because Freehand does not read
`~/.agents/skills`.

Update the static adapter lists in configuration metadata, generated
configuration templates, targeted configuration help, README, and config
suggestions.
Tests assert the adapter argv/stdin contract and both skill mappings.
FEAT-075 additionally uses the read-only local `freehand models` catalog
for advisory configuration guidance; spec does not sync the catalog or
apply model choices automatically.

Spec does not edit Freehand's per-repository trust database. Trusting a
repository is a user decision in another tool and is security-relevant.
Documentation tells users to start Freehand interactively once in a
repository and trust it when they want repo `AGENTS.md` and project skills
automatically included in headless runs.

## Acceptance Criteria

- [x] `knownAdapters["freehand"]` is exactly `freehand -p -`, with no
  prompt placeholder, so large and small prompts are delivered on stdin.
- [x] Adapter completion/config suggestion order includes `freehand`, and
  unknown-agent errors name it as a supported adapter.
- [x] `agent: freehand` resolves repo skill targets to `.agents/skills`
  without falling back to the unconfigured target set.
- [x] `agent: freehand` resolves global skill targets to
  `~/.freehand/skills`.
- [x] `skill_agents: [freehand]` is a known skill target and does not
  produce an unknown-agent warning.
- [x] `spec config keys`, generated config comments, `spec help config`, and
  the README document `freehand` as an adapter.
- [x] The README states that Freehand runs unsandboxed and
  that headless untrusted repositories skip automatic repo instructions
  and project skills.
- [x] Tests cover the adapter shape and repo/global skill mappings.

## Deferred / known edges

- Freehand sends progress to stderr while spec captures stderr for error
  reporting; long apply runs may show little progress until completion.
  Adapter-aware stderr streaming is deferred.
- Spec does not parse or preflight Freehand's `projects` trust settings.
  A stale or missing trust entry degrades context injection but does not
  change command permissions.
- Freehand's provider, authentication, hooks, MCP servers, and retry
  behavior remain configured in Freehand itself. Model and effort can use
  FEAT-072's structured `agents:` settings; users needing other non-default
  launch flags can use `agent_cmd` or the per-operation custom
  command keys.
- The user-level mapping assumes Freehand's default `~/.freehand` home.
  Honoring a custom `FREEHAND_HOME` is deferred because spec's agent-dir
  model is static relative to the user's home directory.
