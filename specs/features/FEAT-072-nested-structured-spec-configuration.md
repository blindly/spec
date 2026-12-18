---
covers: [internal/config/config.go, internal/config/agent.go, internal/agent/catalog.go, internal/agent/output.go, internal/agent/run.go, internal/repo/agent.go, internal/cmdconfig/configcmd.go, internal/cmdspec/draft.go, internal/cmdspec/apply.go, internal/cmdcheck/check.go, internal/cmddoc/help.go, README.md, agentconfig_test.go, internal/cmdcheck/agentconfig_test.go, internal/cmdconfig/agentconfig_test.go, internal/cmdconfig/spec_test.go]
created: 2026-12-05
id: FEAT-072
promoted_from: IDEA-015
status: implemented
title: nested structured spec configuration
type: feature
---

# nested structured spec configuration

## Summary

Add an optional structured `agents:` configuration overlay for base,
design, and implementation agent settings. The overlay lets users group
operation-specific harness, model, effort, command, environment, and
timeout settings in the existing config files while flat keys remain
valid. Structured model and effort settings are injected into supported
named adapters without replacing the
adapter launch contract.

This is intentionally not a full config-file migration. It is an
additive YAML-inspired mapping syntax for agent configuration, backed by
spec's existing stdlib-only, line-oriented configuration model.

## Motivation

Per-operation agent configuration currently uses long flat keys. That
works mechanically, but model and effort selection would add even more
keys (`implementation_agent_model`, `design_agent_effort`, and so on)
that would later need migration if grouped configuration became the
preferred spelling. Since those flat model/effort keys never shipped,
spec can avoid creating that transitional surface.

The user-facing shape should match the mental model:

```yaml
agent: freehand

agents:
  implementation:
    model: gpt-6.2-sol
    effort: high
  design:
    model: gpt-6.1-terra
    effort: medium
```

At the same time, spec is a small stdlib-only CLI with existing flat
configuration in active use. A full YAML migration would be a much
larger project involving deep-merge semantics, machine writers,
comments, malformed-file recovery, and compatibility behavior. This
feature deliberately takes the smaller useful step: structured agent
settings as an overlay, with legacy flat keys preserved.

## Requirements

Addresses: REQ-004

- Support an optional top-level `agents:` mapping in repository and
  global config files with `base`, `design`, and `implementation`
  groups.
- Each group accepts `harness`, `cmd`, `env`, `timeout`, `model`, and
  `effort`. The first four are structured equivalents of the existing
  flat launch, environment, and timeout keys; `model` and `effort` are
  new harness options.
- Keep every existing flat key valid. Do not migrate, rewrite, or
  deprecate existing configuration in this feature.
- Resolve structured settings through the same repository-over-global
  and design/implementation inheritance model as existing agent
  settings. Within one file, configuring the same semantic field in both
  flat and structured form is an error.
- Inject model and effort into supported named adapters without a shell
  and without disturbing prompt delivery. Claude and Freehand support both;
  Codex and Devin support model only. Unsupported combinations fail with
  clear errors.
- Report all effective agent settings under canonical dotted labels in
  `spec config` (FEAT-073), with the winning input spelling as the source.
  Document nested input paths and legacy flat equivalents in `spec config keys`.
- Treat malformed structured syntax, duplicate keys, unknown groups or
  fields, conflicting flat/structured duplicates, and unsupported
  model/effort use as configuration errors. Agent execution fails
  closed; repair-oriented commands such as `spec config edit` remain
  usable.
- Preserve the existing secret/environment model. Structured `env` is a
  grant list using the same pass-through names and `NAME=secret_key`
  indirection; it must not become a direct secret-value mapping.

## Design

### User-facing syntax

The structured overlay is a fixed, indentation-based mapping subset, not
arbitrary YAML. Example:

```yaml
agent: freehand

agents:
  base:
    model: gpt-6.1-terra
  design:
    harness: freehand
    model: gpt-6.1-terra
    effort: medium
  implementation:
    harness: freehand
    model: gpt-6.2-sol
    effort: high
    env: [OPENAI_API_KEY]
    timeout: 3600
```

Groups are `base`, `design`, and `implementation`. Fields are:

| field | meaning |
| --- | --- |
| `harness` | named adapter; equivalent to `agent`, `design_agent`, or `implementation_agent` |
| `cmd` | custom launch argv; equivalent to the matching `*_agent_cmd` key |
| `env` | environment grant list; equivalent to the matching `*_agent_env` key |
| `timeout` | timeout or `null`; equivalent to the matching `*_agent_timeout` key |
| `model` | opaque model name passed to a supporting named harness |
| `effort` | opaque effort name passed to a supporting named harness |

Use `harness`, not `agent`, inside groups. Besides being clearer, this
avoids dangerous partial reads by old binaries: the legacy parser trims
indentation and would otherwise mistake nested `agent:` for the
top-level base agent.

### Parsing model

Spec remains stdlib-only. Implement a small indentation-aware parser for
this fixed `agents:` block rather than adding a general YAML dependency
or accepting arbitrary YAML. The subset supports nested mappings two
levels below `agents:`, plain or quoted scalar values, inline flow lists
such as `[OPENAI_API_KEY]`, `null`/`~`/empty leaf values for reset
semantics, and inline comments using the existing config convention.
Unsupported nested structures, tabs in the structured block, duplicate
groups or fields, inconsistent indentation, unknown groups, and unknown
fields produce file/line configuration errors.

Outside the `agents:` block, existing flat parsing is unchanged. The
parser flattens structured leaves internally to canonical dotted paths
such as `agents.implementation.model`. This keeps per-field merging and
source reporting conceptually identical to the existing flat key model.

### Merge and inheritance

Structured `harness`, `cmd`, `env`, and `timeout` are normalized into
the existing agent-setting resolution while retaining the structured key
name in source reporting. This means current class behavior is reused:
repository class settings beat global class settings, command beats
harness within one class pair, `null` reset semantics are preserved, and
omitted class launches inherit the base launch.

A file may use either the flat spelling or the structured spelling for
one semantic field, not both. For example, `implementation_agent` and the
nested field reported as `agents.implementation.harness` conflict. Across
different files there is no conflict: the normal repository-over-global
priority decides.

Model and effort have no legacy flat spelling. Resolve them per class in
this order: repository class value, global class value, repository base
value, global base value. A leaf value of `null` stops inheritance for
that class. Base values apply to base invocations and to classes that do
not set their own value. Values must be nonempty after unquoting; model
and effort names themselves are opaque because harnesses change their
model catalogs independently of spec.

A class using a custom command owns its complete launch flags. If an
effective model or effort reaches a custom-command invocation, resolution
fails and tells the user to put the flag in the command or reset the
inherited structured value with `null`. This avoids the silent failure
mode of a displayed model that is never passed to the subprocess.

### Adapter injection

Adapter metadata records which structured options each named adapter
supports and which argv flags receive them. Support is limited to flags
verified against the installed CLIs:

- Freehand: `model` → `--model`, `effort` → `--effort`
- Claude: `model` → `--model`, `effort` → `--effort` (FEAT-080)
- Codex: `model` → `--model`; structured `effort` is unsupported
- Devin: `model` → `--model`; structured `effort` is unsupported. Choose
  an effort-suffixed model UID directly when desired (FEAT-079).

Other adapters reject structured model/effort settings with a clear
unsupported-adapter error until their flags are verified and added.

Injection inserts options before the adapter's prompt argument (before
the flag/value pair for a prompt file), or appends them when the adapter
reads the prompt from stdin. Values are separate argv entries. No shell is involved, and the
adapter's existing prompt channel does not change.

### Reporting, documentation, and validation

`spec config` reports `harness`, `cmd`, `env`, `timeout`, `model`, and
`effort` under `agents.base`, `agents.design`, and `agents.implementation`
regardless of how each setting was configured (FEAT-073). Source annotations
retain the winning file and input spelling (legacy flat key or structured path,
with a line number for structured input where available). Custom command
contents and secret values remain hidden.

`spec config keys` lists canonical dotted report paths such as
`agents.implementation.model` in its dynamically sized table. Descriptions
show how to write nested `agents:` fields and name the accepted legacy flat
key where one exists. Dotted report paths are not supported as literal flat
YAML keys.

Structured parse and semantic errors are collected with file and line
information. Agent resolution returns the first error before launching a
subprocess. `spec config` reports the error. `spec check` reports
structured configuration errors as failures. Commands that do not need
agent resolution continue to load valid flat settings so users can repair
the file; in particular, `spec config edit` remains available using the
normal editor fallback chain.

### Writers and migration posture

Existing machine writers continue to write legacy flat keys. `spec
config suggest`, `spec persona use`, and `spec skill use` do not rewrite
or reformat an `agents:` block in this feature. This is deliberate: it
avoids comment-destroying YAML round trips while keeping every existing
config valid. Users write structured blocks by hand or through `spec
config edit`.

No automatic migration or `version: 2` gate is introduced. Presence of
`agents:` enables the overlay. Older spec binaries do not understand the
block and silently ignore it; because the schema uses `harness` rather
than nested `agent:`, they do not accidentally promote an operation-
specific setting to the base agent. Users mixing binary versions should
keep flat base settings in place as a compatibility fallback. Complete
version-skew prevention cannot be retrofitted into already released
binaries.

### Living-spec impact

Update REQ-004 in PROJ-001 to include structured model/effort
configuration. Update FEAT-068 so per-operation configuration describes
the structured overlay rather than saying model flags are only available
through custom commands. Update FEAT-071 so Freehand model/effort are no
longer described as only Freehand-owned or custom-command configuration.

## Acceptance Criteria

- [x] An `agents:` block with base/design/implementation groups parses
  harness, cmd, env, timeout, model, and effort using strict
  indentation-aware subset rules; valid flat config outside the block is
  unchanged.
- [x] Unknown groups, unknown fields, duplicate groups/fields,
  inconsistent indentation, tabs, and malformed lines in the structured
  block produce file/line errors; agent resolution fails closed and
  `spec check` reports them.
- [x] Structured harness/cmd/env/timeout follow the existing class
  resolution, inheritance, null-reset, and repo-over-global behavior.
- [x] Configuring the same semantic launch, env, or timeout field in both
  flat and structured form in one file is an error, while equivalent
  settings across repo and global files merge normally.
- [x] Model and effort resolve class-first with base fallback and `null`
  reset; empty values are errors.
- [x] Freehand receives `--model` and `--effort` as separate argv entries
  while retaining exactly the stdin `freehand -p -` prompt contract.
- [x] Codex receives `--model` without disturbing `codex exec` or prompt
  placement; structured effort with Codex and structured options with
  unverified adapters produce clear unsupported errors.
- [x] Effective model/effort reaching a custom command produces an error
  rather than being silently ignored.
- [x] `spec config keys` distinguishes dotted report paths from nested YAML
  and accepted legacy flat keys. `spec config` uses the same canonical labels
  for all effective agent settings, preserving their winning sources without
  exposing command contents or secret values.
- [x] Existing machine writers still write only flat keys, do not alter
  `agents:` blocks, and existing flat configs require no migration.
- [x] Tests cover parse errors, conflict detection, inheritance/reset,
  adapter argv injection, unsupported adapters, custom-command conflict,
  config reporting, and backward compatibility.
- [x] PROJ-001, FEAT-068, and FEAT-071 are updated in the same change.

## Deferred / known edges

- Full YAML parsing, block sequences, anchors, multiline scalars, and
  arbitrary nested non-agent configuration are out of scope.
- General structured machine writes, migration commands, and
  comment-preserving YAML round trips remain deferred. FEAT-075 adds
  read-only model-aware guidance to `spec config suggest`; FEAT-076 adds
  a narrow line-preserving writer for model/effort leaves and local model
  catalog warnings.
- Model and effort values are opaque at launch. `spec check` can warn
  from Freehand’s local model catalog (FEAT-076) but does not check Devin
  catalog membership or provider availability (FEAT-079) or validate
  Claude model names (FEAT-080).
- Structured options for adapters other than Claude, Freehand, Codex, and
  Devin wait for per-CLI flag verification.
- Older spec binaries ignore `agents:` blocks. Spec documents the
  version-skew caveat but cannot make already released binaries reject a
  format they do not know.
