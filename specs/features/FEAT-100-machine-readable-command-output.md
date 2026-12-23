---
covers: [internal/cli/report.go, internal/cmdreport/list_json.go, internal/cmdreport/roadmap_json.go, internal/cmdreport/ps_json.go, internal/cmdreport/status_json.go, internal/cmdspec/inbox_json.go, internal/cmdreview/drift_json.go, internal/repo/jsonout.go, internal/cmdreport/jsonout_test.go, internal/cmdreview/jsonout_test.go, internal/cmdspec/jsonout_test.go, internal/cmdreport/report.go, internal/cmdreport/status.go, internal/cmdreport/ps.go, internal/cmdreport/roadmap.go, internal/cmdreport/args.go, internal/cmdspec/inbox.go, internal/repo/metadata.go, internal/cmdreview/driftcmd.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, README.md, skills/spec/SKILL.md]
created: 2026-12-11
id: FEAT-100
promoted_from: IDEA-010
status: implemented
title: Machine-readable command output
type: feature
verified: 5e92335627e517fe51684ff4dd0eac41589142e3
---

# Machine-readable command output

## Summary

Agents and shell scripts need everyday repository state without scraping aligned tables, which can change or be awkward to parse. Human-readable output should remain the default.

Add an opt-in `--json` form to high-value read-only commands such as `status`, `inbox`, `ls`, `drift`, and `roadmap`. The output should expose useful state with documented, stable schemas so automation can rely on it. Consider `validate` and `check` later.

ADR-006 resolves the open questions (schemas, compatibility, paths, errors).

## Motivation

Scripts and agents already parse `spec` output, but only by scraping
aligned tables tuned for people; column widths and wording change for
readability and break parsers. `spec export` is a bulk metadata dump, not
the filtered per-command view a query wants. A small, consistent `--json`
form — governed by ADR-006 — lets automation across `status`, `inbox`, `ls`,
`drift`, and `roadmap` rely on one contract instead of five ad-hoc formats.

## Requirements

Addresses: REQ-010 (requirement coverage reporting) and REQ-018 (in-band
command help). Output contract: ADR-006.

## Design

Follow ADR-006 (machine-readable JSON output contract) for every command in
scope. Add `--json` to the read-only commands whose output automation needs:
`status`, `inbox`, `ls`, `drift`, and `roadmap`. `graph` already supports
`--format json`; align it with the same contract. Human output is unchanged
and remains the default.

Each command emits one JSON object with deterministic ordering,
snake_case keys, repository-relative slash paths, a self-describing echo of
the selection, and arrays (never null) for list fields. Diagnostics go to
stderr with a nonzero exit; warnings that accompany a success may also go to
stderr so stdout stays valid JSON.

With FEAT-118, `inbox --json` exposes a `deferred` boolean on each idea.
Operational `roadmap --json` groups parked entries into a separate
`deferred` array without modifying their `status` values.

## Acceptance Criteria

- [x] `ls`, `inbox`, `status`, `drift`, and `roadmap` accept `--json` and
      emit exactly one JSON object, with human output unchanged by default.
- [x] Output follows ADR-006: snake_case keys, deterministic ordering,
      repository-relative slash paths, and arrays (never `null`) for lists.
- [x] Each result echoes the effective selection (e.g. `all`, `paths`,
      `mode`, `git`, `review` basis) so it is self-describing.
- [x] A failed invocation (e.g. `drift --json --review`, or `roadmap --json`
      with a file argument) exits nonzero with a stderr diagnostic and no
      partial JSON success object.
- [x] Help, completion, and README document the new flags.
