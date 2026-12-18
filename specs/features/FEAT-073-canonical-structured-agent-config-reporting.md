---
covers: [internal/config/agent.go, agentconfig_test.go, internal/cmdcheck/agentconfig_test.go, internal/cmdconfig/agentconfig_test.go, internal/cmdconfig/configcmd.go, internal/config/config.go, README.md, internal/cmddoc/help.go, internal/cmdconfig/spec_test.go, internal/agent/output.go, internal/agent/run.go]
created: 2026-12-06
id: FEAT-073
status: implemented
title: canonical structured agent config reporting
type: feature
---

# canonical structured agent config reporting

## Summary

Make `spec config` report effective agent settings under the canonical
structured dotted paths introduced by FEAT-072, regardless of whether the
winning input used legacy flat keys or a nested `agents:` block.

This is a presentation-only change. Accepted configuration syntax,
precedence, inheritance, validation, and agent launch behavior remain
unchanged.

## Motivation

FEAT-072 introduced canonical paths such as
`agents.implementation.model`, but `spec config` still labels some
effective settings with legacy flat names:

```text
implementation_agent_cmd: none
implementation_agent_env: inherit all
implementation_agent_timeout: 3600s
agents.implementation.model: gpt-6.2-sol
```

This mixed presentation makes legacy names look preferred, even when the
user chose structured input. In particular, an
`implementation_agent_cmd: none` row appears even when no custom command
is configured.

A consistent set of report labels makes the agent settings easier to
understand without removing legacy input or obscuring the source that won.

## Requirements

Addresses: REQ-004

- Report the effective harness, command, environment, timeout, model, and
  effort for each of the base, design, and implementation classes under
  canonical dotted labels.
- Use `harness`, not `agent`, as the canonical harness field:
  `agents.base.harness`, `agents.design.harness`, and
  `agents.implementation.harness`.
- Preserve source reporting for the input spelling that actually won.
  Legacy input must retain its legacy key in the source; structured input
  must retain its structured path and line information where available.
- Keep accepted syntax and resolution semantics unchanged, including
  precedence, inheritance, `null` resets, custom-command handling,
  adapter injection, environment redaction, and validation.
- Keep custom command contents and secret values hidden exactly as today.
- Update documentation and help examples to distinguish canonical report
  labels from nested `agents:` input and accepted legacy flat input.
- Update FEAT-072's living description to match the new reporting
  behavior.

## Design

### Canonical presentation model

`spec config` reports six effective rows for each class, using the
following labels:

| Class | Canonical labels |
| --- | --- |
| Base | `agents.base.harness`, `agents.base.cmd`, `agents.base.env`, `agents.base.timeout`, `agents.base.model`, `agents.base.effort` |
| Design | `agents.design.harness`, `agents.design.cmd`, `agents.design.env`, `agents.design.timeout`, `agents.design.model`, `agents.design.effort` |
| Implementation | `agents.implementation.harness`, `agents.implementation.cmd`, `agents.implementation.env`, `agents.implementation.timeout`, `agents.implementation.model`, `agents.implementation.effort` |

Values, source annotations, reset notices, and redaction retain their
existing meanings. For example:

```text
agents.base.harness: freehand (/home/wk/.config/spec/config.yml (agent))
agents.base.cmd: none
agents.base.env: inherit all (built-in default)
agents.base.timeout: 3600s (/home/wk/.config/spec/config.yml (agent_timeout))
agents.base.model: none (built-in default)
agents.base.effort: none (built-in default)

agents.design.harness: freehand (/home/wk/.config/spec/config.yml (agent))
agents.design.cmd: none
agents.design.env: inherit all (built-in default)
agents.design.timeout: 3600s (/home/wk/.config/spec/config.yml (agent_timeout))
agents.design.model: gpt-6.1-terra (/home/wk/.config/spec/config.yml:14 (agents.design.model))
agents.design.effort: medium (/home/wk/.config/spec/config.yml:15 (agents.design.effort))
```

Spacing may follow the existing line-oriented format; blank lines are
illustrative, not required. A separate class-reset notice, when applicable,
remains distinct from the six effective rows.

### Input versus reporting vocabulary

Canonical dotted labels are report names, not new literal flat input keys.
Users continue to write either accepted legacy keys:

```yaml
implementation_agent_cmd: mycli {prompt}
```

or nested structured fields:

```yaml
agents:
  implementation:
    cmd: mycli {prompt}
```

A literal flat key such as `agents.implementation.cmd: ...` remains
unsupported unless a future feature adds it. This change does not tighten
existing parser behavior. `spec config keys`
descriptions for canonical dotted rows must make the nested-input
distinction clear and identify legacy flat keys as accepted compatibility
input where applicable.

### Source reporting

The row label identifies the effective conceptual setting; its source
annotation identifies the input that supplied it. For example:

```text
agents.implementation.cmd: configured (/repo/.spec/config.yml (implementation_agent_cmd))
```

A structured source instead identifies the structured path, with a line
number where available:

```text
agents.implementation.harness: freehand (/home/wk/.config/spec/config.yml:7 (agents.implementation.harness))
```

Inherited values continue to identify their actual source, even when it is
a base setting rather than a class-specific setting. Built-in defaults,
`null` resets, and class-reset notices retain their existing source and
reset wording. Rows that currently have no source annotation need not gain
one.

### Implementation shape

Refactor `Config.describeAgentSettings` to derive all six row labels from
the canonical class prefix (`agents.base`, `agents.design`, or
`agents.implementation`). Keep the existing `agentSetting.source()`
values and value-formatting behavior unchanged. No parser or resolver
changes should be needed.

Update output assertions and add coverage for flat, structured, and mixed
input. Tests should check both canonical labels and the distinct winning
source spellings, including inherited sources and structured line numbers
where available.

### Compatibility posture

`spec config` is a human diagnostic report rather than a stable
machine-readable interface. Changing its row labels is intentional; it does
not change configuration compatibility. A machine-readable interface, if
needed later, should be designed separately.

## Acceptance Criteria

- [x] `spec config` emits the six canonical dotted effective-setting rows
  listed above for each of base, design, and implementation.
- [x] Harness rows use `agents.*.harness`, never `agents.*.agent`.
  Effective agent rows are not labeled with legacy flat names.
- [x] Flat input retains the exact winning legacy key in its source;
  structured input retains its structured path and line information where
  available. Inherited rows identify the actual winning source.
- [x] Flat-only, structured-only, and valid mixed repository/global
  configurations use the same canonical row labels while preserving their
  existing effective values and sources.
- [x] Leaf and class `null` resets, custom-command redaction, environment
  secret redaction, and inherited/default source labels remain correct.
- [x] Parsing, merge precedence, validation, adapter injection, and launch
  behavior are unchanged; existing resolution tests continue to pass.
- [x] `spec config keys` distinguishes nested structured input from
  canonical report paths and accepted legacy flat input.
- [x] README/help output and FEAT-072 are updated in the same change, and
  reporting tests cover the input forms and source behavior above.
