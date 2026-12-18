---
covers: [internal/agent/catalog.go, internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/agent/output.go, internal/agent/run.go, internal/repo/agent.go, internal/config/agent.go, internal/cmdconfig/suggest_test.go, suggest_test.go, README.md, internal/cmddoc/help.go, internal/config/config.go]
created: 2026-12-06
depends_on: [FEAT-072]
id: FEAT-075
status: implemented
title: model-aware agent config suggestions
type: feature
---

# model-aware agent config suggestions

## Summary

Make `spec config suggest` aware of first-class agent model and effort
configuration. The command should be able to inspect supported harnesses
for available models, report that evidence usefully, understand
existing structured agent settings, and present copyable structured
configuration guidance. It must not silently apply opinionated model or
effort choices that encode unstated cost, latency, or quality preferences.

## Motivation

`spec config suggest` currently detects only the first supported agent
binary on `PATH` and suggests the legacy flat `agent` key. It has no
knowledge of the structured `agents:` overlay introduced by FEAT-072,
cannot inspect available harness models, and cannot represent model or
effort suggestions through its existing flat `key: value` suggestion
pipeline.

Model and effort are now first-class configuration concepts. Users
reasonable expect configuration guidance to account for them. At the same
time, repository inspection can establish which harnesses and models are
available, but cannot determine the user's price/performance preference.
A fully automatic suggestion such as "use the strongest model at high
effort for implementation" would be opinionated, potentially expensive,
and not justified by repository evidence.

The useful middle ground is model-aware, evidence-preserving guidance:
show what is installed and locally available, recognize what is already
configured, and provide structured examples without silently committing
the user to a model policy.

## Requirements

Addresses: REQ-004

- Extend agent suggestion beyond executable detection so supported
  harnesses can expose structured-option capabilities and available model
  information.
- Use `freehand models` for local, read-only discovery without credentials
  or catalog synchronization. Devin discovery uses its read-only account
  listing only during `spec config suggest` (FEAT-079). Claude has no
  verified listing; show an advisory without running a catalog command
  (FEAT-080).
- Represent model-discovery failures as warnings or absent evidence, not
  as hard configuration-suggestion failures.
- Make suggestions aware of existing effective base/design/implementation
  harness, model, and effort settings so already configured structured
  settings are reported rather than redundantly suggested.
- Present model/effort guidance in the structured `agents:` syntax, with
  canonical dotted paths used only for reporting and explanation.
- Do not auto-apply model or effort settings by default. `spec config
  suggest --apply` must not choose a cost/quality policy on the user's
  behalf.
- Preserve the current suggestion behavior for build, verify, pre-commit,
  deploy, release, and harness detection unless explicitly changed here.
- Keep machine writes flat-key-only for existing flat suggestions. This
  feature does not require a general comment-preserving structured YAML
  writer.
- Update documentation and FEAT-072's deferred-edge description when
  implemented.

## Design

### Adapter model discovery

Adapter metadata describes structured-option support and optional model
discovery:

- Freehand supports `model` and `effort` injection and can list locally
  available models with `freehand models`.
- Devin supports `model` injection only. `devin models` queries a live
  account catalog, so the output is account availability, not local
  availability. It runs in-process with a short timeout on explicit
  `spec config suggest` invocations only, never in `spec check` (FEAT-079).
  Its implementation example omits `effort`.
- Claude supports both `model` and `effort` injection. Suggest prints a
  one-line advisory that Claude resolves configured aliases or model names
  at launch; it does not show a catalog section for Claude (FEAT-080).
- Codex supports `model` injection, but no model-catalog command is
  verified, so it does not list models.
- Other adapters continue to have no structured-option discovery until
  their commands and flags are verified.

Discovery only runs read-only harness commands. Spec does not run
`freehand models --sync`, call provider APIs directly, or inspect or
mutate credentials. A missing executable, nonzero exit, timeout, or
unparseable output means no catalog evidence is available.

Do not read Freehand's private configuration files to infer its default
model unless Freehand exposes that as a stable public interface. Spec may
document that an unset model uses the harness default without claiming to
know that default.

### Suggestion output

Separate applyable configuration suggestions from advisory agent-model
information. Applyable suggestions remain the existing `key: value`
entries. Advisory model information is displayed but not written by
`--apply`.

For example, output might include:

```text
Agent harness:
  freehand on PATH

Freehand models available locally:
  gpt-6.2-sol, gpt-6.2-astra, gpt-6.1-terra, ...

Structured model/effort settings are not applied automatically. Example:
  agents:
    base:
      model: gpt-6-luna
      effort: low
    design:
      model: gpt-6.1-terra
      effort: medium
    implementation:
      model: gpt-6.2-sol
      effort: high
```

The example is illustrative documentation, not evidence that those exact
assignments are right for a repository. Output must make that distinction
clear. It may be better to use placeholders rather than concrete models
when catalog evidence does not justify a recommendation.

With catalog guidance, report already configured settings using canonical
dotted paths:

```text
Already configured:
  agents.design.model: gpt-6.1-terra
  agents.implementation.model: gpt-6.2-sol
```

Do not print secrets, custom command contents, or harness credentials.

### Apply behavior

`spec config suggest --apply` continues to append only supported flat
suggestions such as `agent: freehand`, `build`, `verify`, `pre_commit`,
`deploy`, and `release`. It must not append dotted keys such as
`agents.implementation.model`, because those are not valid input syntax.
It must not create or rewrite an `agents:` block in this feature.

A future structured writer can be considered separately. Such a writer
will need duplicate-block detection, merge behavior, comments, and
conflict handling; those problems are intentionally not hidden inside
this model-discovery feature.

### Interaction with agent-generated suggestions

The existing agent-first repository inspection remains focused on build
and verification evidence. Do not rely on the agent to invent model or
effort recommendations. Model catalog information should be deterministic
adapter evidence so repeated scans are stable and explainable.

If a configured agent emits model-related lines despite the prompt, they
remain outside the applyable schema unless this feature explicitly adds a
safe representation for them.

## Acceptance Criteria

- [x] `spec config suggest` can detect Freehand's locally listed models
  without network access, credential inspection, or mutation of Freehand
  state.
- [x] Model-discovery failure degrades to a warning or absent evidence
  while ordinary suggestions still appear.
- [x] Existing base/design/implementation harness, model, and effort
  settings are recognized and reported as already configured rather than
  redundantly suggested.
- [x] Output clearly separates applyable config suggestions from advisory
  model/effort guidance.
- [x] Any structured example uses nested `agents:` syntax and explains
  that canonical dotted paths are reporting names, not flat input keys.
- [x] `spec config suggest --apply` does not write model or effort
  settings and does not create duplicate or conflicting `agents:` blocks.
- [x] Existing flat suggestions and application behavior for build,
  verify, pre-commit, deploy, release, and agent harness remain covered
  by regression tests.
- [x] Tests cover a fake local Freehand model catalog, discovery failure,
  already-configured structured settings, and apply behavior.
- [x] README/help and FEAT-072 are updated in the same change.

## Deferred / known edges

- Reading Freehand's private default-model configuration is deferred
  unless Freehand exposes a stable public query.
- Claude and Codex model catalog discovery are deferred until verified
  read-only CLI commands exist.
- Automatic ranking of models by cost, quality, speed, or provider is out
  of scope; local catalogs may not carry enough trustworthy metadata.
- Comment-preserving edits to existing structured `agents:` blocks remain
  deferred except for FEAT-076's narrow model/effort writer.
- Interactive selection of model/effort preferences is out of scope for
  this feature.
