---
covers: [agent.go, suggest.go, suggest_test.go, facts.go, facts_test.go, spec_test.go, agentconfig_test.go, help.go, README.md]
created: 2026-12-07
id: FEAT-079
status: accepted
title: devin model catalog and injection support
type: feature
---

# devin model catalog and injection support

## Summary

Extend structured agent configuration to the devin harness: `--model`
injection for configured model settings, local model-catalog discovery via
`devin models` for `spec config suggest` guidance and `spec check` catalog
warnings. Devin encodes effort in model UID suffixes rather than a separate
flag, so this feature is model-only injection; `effort` remains unsupported
for devin.

## Motivation

FEAT-075/FEAT-076 wired model discovery, advisory guidance, and catalog
warnings only for freehand (the only adapter with a verified read-only
catalog command). Repos configured with `agent: devin` get no model guidance
from `spec config suggest` and no typo warnings from `spec check`, and
structured `agents.*.model` settings are rejected for devin because it is
not in `adapterStructuredOptionFlags`. Devin is a first-class spec harness
and supports both required primitives: `--model <MODEL>` for injection and
`devin models` for catalog listing.

## Requirements

Addresses: REQ-012

- Register devin in `adapterStructuredOptionFlags` with model-only injection
  (`--model`). Structured `effort` for devin must remain a configuration
  error, consistent with other adapters lacking a verified effort flag.
- Add devin model discovery using `devin models` (or a verified read-only
  variant), with the same constraints as freehand discovery: short timeout,
  no mutation of devin state, no credential inspection, failures degrade to
  warnings rather than errors.
- Parse devin's family-grouped catalog output accurately: model UIDs are
  the indented first-column tokens; family headers, aliases lines, pricing
  annotations, and summary lines must not be captured as model names.
- Before wiring discovery into `spec check`, verify whether `devin models`
  is a local/cached catalog or a live account API query. If it is
  API-backed, document that explicitly and decide: either accept it with
  the existing short-timeout/degrade-on-failure behavior, or restrict
  devin discovery to `spec config suggest` (explicitly invoked) and skip
  catalog warnings in `spec check`. The decision and rationale must be
  recorded in this spec before implementation.
- Model-family aliases (e.g. `swe-2-1` resolving within the family) and
  effort-suffixed UIDs (`swe-2-1-high`) are all valid catalog entries;
  catalog warnings must accept any UID the catalog lists.
- `spec config suggest` model guidance for devin must not apply or suggest
  effort settings, since devin has no separate effort flag.
- Update help, README, FEAT-072/FEAT-075/FEAT-076 living-spec text where
  they enumerate supported adapters for model features.

## Design

### Injection

Devin is model-only, mirroring codex:

```go
"devin": {modelFlag: "--model"}
```

With no `effortFlag`, existing validation already rejects structured
`effort` for devin with a clear error. Effort-in-model-UID translation
(e.g. mapping `effort: high` to a `-high` suffix) is explicitly rejected:
it is fragile magic that breaks on lightning variants, families without
effort suffixes, and future catalog changes. Users who want a devin effort
level pick the corresponding model UID directly:

```yaml
agents:
  implementation:
    model: swe-2-1-high
```

### Catalog parsing

`devin models` output is grouped by family:

```text
SWE-2.1 (swe-2.1)
  swe-2-1-medium    SWE-2.1 Medium  [262K context, Free]
  ...
```

The parser must use indentation and line shape, not just the first
whitespace field of every line: family headers are unindented, `aliases:`
lines and the summary header are not model entries, and pricing brackets
are trailing annotation. Only indented lines whose first token is a
plausible model UID count. The parser must be unit-tested against captured
representative output, including aliases lines and lightning variants.

### Network behavior

This is the one open design question. `devin models` describes its output
as "models available to your account", which may be API-backed. The
implementation must first determine (e.g. by observing behavior offline or
documentation) whether it reads a synced local cache. Record the finding
in this spec. If API-backed, prefer restricting warnings-independent
discovery to suggest-time use rather than making `spec check` depend on
account reachability; check-time catalog warnings are only appropriate for
a local cache.

## Acceptance Criteria

- [ ] `agents.implementation.model: swe-2-1-high` with `agent: devin`
  injects `--model swe-2-1-high` into devin launches.
- [ ] Structured `effort` for devin is rejected with a clear configuration
  error.
- [ ] `spec config suggest` in a devin-configured repo prints devin model
  guidance with accurately parsed UIDs and no effort suggestions.
- [ ] The catalog parser ignores family headers, aliases lines, pricing
  annotations, and summary lines in captured representative output.
- [ ] Discovery failure (devin missing, timeout, nonzero exit) degrades to
  a warning with normal output otherwise unaffected.
- [ ] The network-vs-local-cache finding is recorded in this spec, and
  `spec check` warning behavior matches the recorded decision.
- [ ] If catalog warnings are enabled for devin, a typo'd model produces a
  WARN (not failure) naming the setting key and source.
- [ ] Tests cover parsing, injection, effort rejection, discovery failure
  degradation, and suggest/check integration with a fake devin binary.
- [ ] Help, README, and living specs FEAT-072/075/076 updated in the same
  change.

## Deferred / known edges

- Effort translation into model UID suffixes.
- Model ranking or cost-aware recommendations (pricing data is in the
  catalog output but deliberately unused).
- Interactive model selection in suggest.
- Codex catalog discovery remains separately deferred.
