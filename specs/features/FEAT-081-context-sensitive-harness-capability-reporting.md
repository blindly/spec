---
covers: [internal/agent/catalog.go, internal/cmddoc/help.go, internal/agent/run.go, internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/cmdconfig/configcmd.go, internal/cmdcheck/check.go, internal/cmdconfig/spec_test.go, internal/cmdcheck/spec_test.go, internal/cmdconfig/suggest_test.go, suggest_test.go, agentconfig_test.go, internal/cmdcheck/agentconfig_test.go, internal/cmdconfig/agentconfig_test.go, README.md, internal/agent/output.go]
created: 2026-12-07
id: FEAT-081
status: draft
title: context-sensitive harness capability reporting
type: feature
---

# context-sensitive harness capability reporting

## Summary

Generate harness capability information from the adapter registry rather
than hardcoded prose. Show short operational caveats only where the harness
is relevant, principally when it is configured or suggested.

TASK-032 already removed harness-specific content from generic CLI help
(FEAT-028). This feature concerns the detailed configuration and reporting
surfaces, not another redesign of generic usage.

## Motivation

Which options spec passes is spec's own behavior, and users need to be
able to discover it. The capability descriptions in targeted config and
check help and the README can drift as adapters are added or changed. A
registry-driven report can describe the adapters in the user's own binary.

Operational caveats are useful only to users who are running or considering
the relevant harness. Put those notes where spec reports or suggests the
harness rather than in generic help.

## Requirements

Addresses: REQ-012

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
an optional one-line notes string. All adapter reporting — config-suggest guidance, config/check
caveats, capability rows — reads
this registry. Adding or changing an adapter then updates exactly one
place, and every consumer stays accurate automatically, including older
prose surfaces that currently drift.

### Venue split

- **Usage**: stays generic and points to configuration help as in FEAT-028.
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

### Out of scope judgment

The trust-injection interaction (untrusted repos skip context injection,
affecting refine/apply quality) is freehand behavior, not spec behavior.
A one-line note pointer is the most spec should carry; users needing the
interaction explained need freehand's docs. Do not build a troubleshooting
database into spec.

## Acceptance Criteria

- [ ] Capability rows are generated from the registry: adding a fake
  adapter to the registry in a test changes generated output without any
  prose edit.
- [ ] No capability prose is duplicated in two places; usage carries a
  pointer at most.
- [ ] A user with `agent: devin` configured never sees freehand's note in
  `spec config`, `spec check`, or `spec config suggest` output, unless
  Freehand is also suggested for configuration.
- [ ] A user with `agent: freehand` configured sees freehand's note in
  `spec config` output.
- [ ] `spec config suggest` shows the note for a detected/suggested
  harness even when unconfigured.
- [ ] Registry notes are uniform in mechanism: no adapter's note is
  rendered through a different code path than another's.
- [ ] Tests cover registry-driven generation, note relevance gating per
  configured/unconfigured harness, and suggest-time note display.
- [ ] README and living specs (FEAT-051, FEAT-072, FEAT-075, FEAT-076,
  FEAT-079, FEAT-080 as applicable) updated in the same change.

## Deferred / known edges

- Per-harness troubleshooting content beyond one-line notes.
- Runtime freshness checking of harness behavior (impossible to do
  honestly; notes are explicitly static pointers).
- Internationalization or templating of notes.
