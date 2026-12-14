---
covers: [internal/agent/catalog.go, help.go, agent.go, suggest.go, commands.go, facts.go, spec_test.go, suggest_test.go, agentconfig_test.go, README.md, internal/agent/output.go, internal/agent/run.go]
created: 2026-12-07
id: FEAT-081
status: draft
title: context-sensitive harness capability reporting
type: feature
---

# context-sensitive harness capability reporting

## Summary

Remove unconditional harness-specific prose from `spec` usage output and
replace it with uniform, registry-driven reporting. Harness capability
information (which settings each adapter accepts) is generated from the
adapter registry rather than hardcoded prose. Harness operational caveats
(sandboxing posture, trust behavior) move out of generic usage entirely
and surface only in contexts where that harness is actually relevant —
principally when it is the user's configured harness or is being suggested
for configuration.

## Motivation

Usage currently embeds freehand-specific operational warnings (unsandboxed,
trust-dependent AGENTS.md injection) shown to every user regardless of
whether they have freehand installed, let alone configured. Relevance is a
function of the user's configured harness: a devin user gains nothing from
freehand's trust model, and the coverage is arbitrary — devin's
`--permission-mode smart` default is equally security-relevant but
undocumented, and custom `agent_cmd` harnesses can never be covered.

The capability enumeration (`X accepts model/effort; Y accepts model only`)
is different in kind: which flags spec injects is spec's own behavior and
users must be able to discover it. But it is currently hardcoded prose in
multiple places (usage footer, config-suggest help block) and drifts every
time an adapter is added — it went stale within hours of FEAT-079/080
landing, and users on older binaries see a capability matrix describing a
registry their binary does not have. The matrix must be generated from the
registry it describes.

The example config block also uses real freehand model names, reinforcing
the coupling.

## Requirements

Addresses: REQ-012

- Usage output contains no unconditional harness-specific operational
  warnings or behavior descriptions. At most one generic sentence noting
  that harnesses are external tools with their own permission/sandboxing
  models documented in their own docs.
- The structured-config example in usage uses placeholder values
  (`<model>`, `<effort>`), not real harness-specific model names.
- Capability reporting (which of model/effort each adapter supports, and
  whether a local catalog exists) is generated from the adapter registry
  at runtime — never hardcoded prose. All registered adapters are listed
  uniformly; no harness gets special treatment or special wording.
- Capability details live in one canonical place (`spec config keys` or
  the detailed help for agent configuration); usage carries at most a
  pointer, not the matrix itself.
- Harness operational caveats become a per-adapter `notes` field in the
  adapter registry — a uniform data-driven mechanism, not per-harness
  prose blocks. Notes are short, attributed as general guidance, and
  defer to the harness's own documentation.
- Notes surface only where the harness is relevant:
  - `spec config` / `spec check` output when that harness is the
    configured harness for any class;
  - `spec config suggest` output when that harness is detected or
    suggested for configuration.
  They must never appear for harnesses the user neither uses nor is
  being asked to consider.
- Security-relevant adapter choices that spec itself makes (e.g. the
  argv spec passes, such as devin's `--permission-mode smart`) are
  spec's own behavior and may be reported as part of adapter
  configuration reporting, uniformly for all adapters.
- Treating notes as guidance rather than gospel is acceptable: they are
  static one-line pointers, not attempts to mirror a harness's evolving
  behavior. Anything more detailed belongs in the harness's own docs.

## Design

### Adapter registry as the single source

Extend the adapter metadata into one registry structure per harness:
binary/argv template, model/effort injection flags, catalog command, and
an optional one-line notes string. All reporting — usage pointers,
config-suggest guidance, config/check caveats, capability rows — reads
this registry. Adding or changing an adapter then updates exactly one
place, and every consumer stays accurate automatically, including older
prose surfaces that currently drift.

### Venue split

- **Usage**: generic. What structured config is, the groups and fields,
  placeholder examples, one generic harness sentence, pointer to
  `spec config keys` for per-harness capabilities.
- **`spec config keys`** (or equivalent detailed surface): generated
  capability rows for every registered adapter — model/effort support,
  catalog availability. Uniform table, no prose blocks.
- **`spec config`**: when reporting the effective harness per class,
  include that harness's note if one exists. Only configured harnesses
  produce notes.
- **`spec config suggest`**: include the note for any harness it
  detects or proposes, since the user is being asked to consider it.
- **`spec check`**: no new note output beyond what config reporting
  already implies; catalog warnings from FEAT-076 are unchanged.

### What gets deleted

The freehand unsandboxed/trust-injection paragraph moves out of usage.
Its content may inform freehand's registry note (one line), which then
surfaces only for freehand users — the users for whom it is relevant.
The `gpt-6.1-terra`/`gpt-6.2-sol` example values become placeholders.

### Out of scope judgment

The trust-injection interaction (untrusted repos skip context injection,
affecting refine/apply quality) is freehand behavior, not spec behavior.
A one-line note pointer is the most spec should carry; users needing the
interaction explained need freehand's docs. Do not build a troubleshooting
database into spec.

## Acceptance Criteria

- [ ] `spec` usage output contains no harness-specific operational warning
  and no harness-specific model names; a grep of usage output for
  registered harness binary names finds them only in the generic
  adapter-list/capability context that applies to all uniformly.
- [ ] Capability rows are generated from the registry: adding a fake
  adapter to the registry in a test changes generated output without any
  prose edit.
- [ ] No capability prose is duplicated in two places; usage carries a
  pointer at most.
- [ ] A user with `agent: devin` configured never sees freehand's note in
  `spec`, `spec config`, `spec check`, or `spec config suggest` output.
- [ ] A user with `agent: freehand` configured sees freehand's note in
  `spec config` output.
- [ ] `spec config suggest` shows the note for a detected/suggested
  harness even when unconfigured.
- [ ] Registry notes are uniform in mechanism: no adapter's note is
  rendered through a different code path than another's.
- [ ] Tests cover usage cleanliness, registry-driven generation, note
  relevance gating per configured/unconfigured harness, and suggest-time
  note display.
- [ ] README and living specs (FEAT-051, FEAT-072, FEAT-075, FEAT-076,
  FEAT-079, FEAT-080 as applicable) updated in the same change.

## Deferred / known edges

- Per-harness troubleshooting content beyond one-line notes.
- Runtime freshness checking of harness behavior (impossible to do
  honestly; notes are explicitly static pointers).
- Internationalization or templating of notes.
