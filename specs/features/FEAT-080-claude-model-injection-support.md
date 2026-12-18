---
covers: [internal/agent/run.go, internal/agent/catalog.go, internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/cmdconfig/suggest_test.go, suggest_test.go, agentconfig_test.go, internal/cmdcheck/agentconfig_test.go, internal/cmdconfig/agentconfig_test.go, internal/agent/command_regression_test.go, internal/cmdcheck/spec_test.go, internal/cmddoc/help.go, README.md, internal/agent/output.go]
created: 2026-12-07
id: FEAT-080
status: implemented
title: claude model injection support
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# claude model injection support

## Summary

Extend structured agent configuration to the Claude harness: structured
`agents.*.model` and `agents.*.effort` settings become `--model` and
`--effort` arguments on Claude launches. Claude has no verified read-only
catalog command, so there is no discovery, suggest-time catalog listing,
or `spec check` typo warning.

## Motivation

Claude is the first harness in spec's detection preference order and a
common configuration, but before this feature it rejected structured
`agents.*.model` settings.
Claude supports `--model <model>` accepting either aliases (`opus`,
`sonnet`, `fable`) or full model names (`claude-fable-5`), so injection
is straightforward. What claude lacks is a non-interactive local catalog
command: there is no `claude models` subcommand (the words are treated
as a prompt), so catalog discovery cannot be implemented within
FEAT-075's read-only discovery constraints.

## Requirements

Addresses: REQ-012

- Register Claude in `adapterStructuredOptionFlags` for `--model` and
  the verified `--effort` flag documented below.
- Both aliases (`opus`, `sonnet`) and full model names pass through
  verbatim; spec does not validate, rewrite, or canonicalize them.
- Do not ship a static built-in model/alias list for validation or
  warnings. Static lists go stale silently and would produce false
  typo warnings — worse than no validation.
- `spec config suggest` in a claude-configured repo must not print a
  misleading empty guidance section; ideally it notes that claude model
  injection is configurable but no local catalog exists for guidance.
- `spec check` must not emit catalog warnings for claude (no catalog
  exists); it must also not error or warn spuriously about the absence
  of a catalog.
- Update help, README, and FEAT-072/075/076 living-spec text where they
  enumerate per-adapter model-feature support.

## Design

### Injection

```go
"claude": {modelFlag: "--model", effortFlag: "--effort"}
```

Model and effort values pass through as separate argv entries before the
prompt. Claude resolves aliases and interprets effort for the selected model.

### No catalog, honestly represented

Claude has no entry in `adapterModelCatalogs`. `spec config suggest`
prints a standalone advisory rather than a catalog section for Claude:

```text
claude: no local model catalog; set agents.<class>.model to an alias or full model name (Claude resolves it at launch).
```

This line must not imply validation will catch typos, because it will
not: an alias typo becomes a claude launch-time error, which is the
accepted trade-off documented in this spec.

### Effort investigation

On 2026-12-07, installed Claude Code 2.1.220 documented `--effort <level>`
as a session flag in `claude --print --help`, with no interactive-only
restriction. The [Claude Code CLI reference](https://code.claude.com/docs/en/cli-reference.md)
confirms that it overrides the session's effort without persisting it,
and that available levels depend on the model. Spec passes the setting
through to the existing `claude -p` launch without validating levels.

## Acceptance Criteria

- [x] `agents.implementation.model: opus` with `agent: claude` injects
  `--model opus` into claude launches; full model names pass through
  equally.
- [x] Structured `effort` for Claude injects `--effort <level>` using the
  verified session flag.
- [x] No static model list exists anywhere in the change.
- [x] `spec config suggest` in a claude-configured repo prints an honest
  one-line advisory rather than silence or a misleading catalog section.
- [x] `spec check` neither warns about missing claude catalogs nor
  validates claude model values.
- [x] Tests cover model and effort injection for base/design/implementation,
  suggest advisory output, and check silence with a fake Claude binary.
- [x] Help, README, and living specs FEAT-072/075/076 updated in the
  same change.

## Deferred / known edges

- Claude model catalog discovery (blocked on a verified read-only local
  catalog mechanism existing at all).
- Typo warnings for claude models (impossible without a catalog).
- `--fallback-model` or other claude-specific launch options.
