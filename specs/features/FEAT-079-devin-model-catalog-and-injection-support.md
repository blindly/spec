---
covers: [internal/agent/catalog.go, internal/agent/run.go, internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/cmdconfig/suggest_test.go, suggest_test.go, internal/cmdcheck/check.go, internal/repo/facts_test.go, internal/agent/command_regression_test.go, internal/cmdcheck/spec_test.go, agentconfig_test.go, internal/cmdcheck/agentconfig_test.go, internal/cmdconfig/agentconfig_test.go, internal/cmdconfig/devin_models_test.go, internal/cmdconfig/testdata/devin-models.txt, internal/cmddoc/help.go, README.md, internal/agent/output.go]
created: 2026-12-07
id: FEAT-079
status: implemented
title: devin model catalog and injection support
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# devin model catalog and injection support

## Summary

Extend structured agent configuration to the devin harness: `--model`
injection for configured model settings and account model-catalog discovery
via `devin models` for advisory `spec config suggest` guidance. Devin encodes
effort in model UID suffixes rather than a separate flag, so this feature is
model-only injection. `spec check` does not query the Devin catalog.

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
- Restrict account-backed Devin discovery to explicit `spec config suggest`
  runs. Keep `spec check` offline: it must not call `devin models` or emit
  Devin catalog warnings.
- Model-family aliases and slugs are accepted verbatim at launch. A family
  default listed as a UID (e.g. `swe-2-1`) and effort-suffixed UIDs
  (`swe-2-1-high`) both appear in guidance; `aliases:` metadata is not a
  list of model UIDs.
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

On 2026-12-07, Devin 3000.16.16 returned the account catalog from
`devin models --process-model in-process` with network access. With
`connect` calls blocked via `strace`, the same command failed on
`ApiServerService/GetCliModelConfigs` and returned no catalog. The
catalog is API-backed, not a synced local cache.

Use this read-only listing only during explicit `spec config suggest`
runs, with a five-second timeout and nonfatal warnings. In-process mode
avoids starting or contacting the Devin daemon; spec does not sync
catalogs, change Devin settings, or inspect credentials. Keep
`spec check` limited to verified local catalogs so its results and
runtime are independent of Devin account or network availability.

## Acceptance Criteria

- [x] `agents.implementation.model: swe-2-1-high` with `agent: devin`
  injects `--model swe-2-1-high` into devin launches.
- [x] Structured `effort` for devin is rejected with a clear configuration
  error.
- [x] `spec config suggest` in a devin-configured repo prints devin model
  guidance with accurately parsed UIDs and no effort suggestions.
- [x] The catalog parser ignores family headers, aliases lines, pricing
  annotations, and summary lines in captured representative output.
- [x] Discovery failure (devin missing, timeout, nonzero exit) degrades to
  a warning with normal output otherwise unaffected.
- [x] The network-vs-local-cache finding is recorded in this spec, and
  `spec check` warning behavior matches the recorded decision.
- [x] `spec check` never runs Devin catalog discovery or warns about Devin
  model names, including names not listed by `devin models`.
- [x] Tests cover parsing, injection, effort rejection, discovery failure
  degradation, and suggest/check integration with a fake devin binary.
- [x] Help, README, and living specs FEAT-072/075/076 updated in the same
  change.

## Deferred / known edges

- Effort translation into model UID suffixes.
- Model ranking or cost-aware recommendations (pricing data is in the
  catalog output but deliberately unused).
- Interactive model selection in suggest.
- Codex catalog discovery remains separately deferred.
