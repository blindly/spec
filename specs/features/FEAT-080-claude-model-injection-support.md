---
covers: [agent.go, suggest.go, suggest_test.go, agentconfig_test.go, spec_test.go, help.go, README.md]
created: 2026-12-07
id: FEAT-080
status: accepted
title: claude model injection support
type: feature
---

# claude model injection support

## Summary

Extend structured agent configuration to the claude harness with
model-only injection: structured `agents.*.model` settings become
`--model` arguments on claude launches. Unlike devin, claude has no
verified read-only local catalog command, so this feature is injection
only — no discovery, no suggest-time catalog listing, no `spec check`
typo warnings.

## Motivation

Claude is the first harness in spec's detection preference order and a
common configuration, yet structured `agents.*.model` settings are
rejected for it because claude is not in `adapterStructuredOptionFlags`.
Claude supports `--model <model>` accepting either aliases (`opus`,
`sonnet`, `fable`) or full model names (`claude-fable-5`), so injection
is straightforward. What claude lacks is a non-interactive local catalog
command: there is no `claude models` subcommand (the words are treated
as a prompt), so catalog discovery cannot be implemented within
FEAT-075's read-only local-catalog constraints.

## Requirements

Addresses: REQ-012

- Register claude in `adapterStructuredOptionFlags` with model-only
  injection (`--model`). Structured `effort` for claude must remain a
  configuration error unless a verified claude effort mechanism is
  documented during implementation; if one is found, record it in this
  spec before wiring it.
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
"claude": {modelFlag: "--model"}
```

With no `effortFlag`, existing validation rejects structured `effort` for
claude with a clear error. Model values pass through verbatim — claude
itself resolves aliases against the account's available models, which is
more accurate than anything spec could hardcode.

### No catalog, honestly represented

The adapter capability model should treat catalog discovery as optional
per adapter — which it already is (`adapterModelCatalogArgs` simply has
no claude entry). The gap is user communication: suggest output currently
says nothing at all for adapters without catalogs. A single advisory
line such as the following is sufficient:

```text
claude: no local model catalog; set agents.<class>.model to an alias
(opus, sonnet) or full model name — claude resolves it at launch
```

This line must not imply validation will catch typos, because it will
not: an alias typo becomes a claude launch-time error, which is the
accepted trade-off documented in this spec.

### Effort investigation

Claude's effort/thinking configuration surface may exist in some form
(settings, environment, or flags not evident in top-level help). During
implementation, check the installed claude version's documented flags.
If a verified non-interactive effort mechanism exists, record it here
and wire it; otherwise effort stays unsupported and this spec is the
record of why.

## Acceptance Criteria

- [ ] `agents.implementation.model: opus` with `agent: claude` injects
  `--model opus` into claude launches; full model names pass through
  equally.
- [ ] Structured `effort` for claude is rejected with a clear
  configuration error (unless a verified mechanism was found and the
  spec updated accordingly).
- [ ] No static model list exists anywhere in the change.
- [ ] `spec config suggest` in a claude-configured repo prints an honest
  one-line advisory rather than silence or a misleading catalog section.
- [ ] `spec check` neither warns about missing claude catalogs nor
  validates claude model values.
- [ ] Tests cover injection for base/design/implementation, effort
  rejection, suggest advisory output, and check silence with a fake
  claude binary.
- [ ] Help, README, and living specs FEAT-072/075/076 updated in the
  same change.

## Deferred / known edges

- Claude model catalog discovery (blocked on a verified read-only local
  catalog mechanism existing at all).
- Typo warnings for claude models (impossible without a catalog).
- Effort support (pending verified mechanism).
- `--fallback-model` or other claude-specific launch options.
