---
covers: [internal/cli/report.go, internal/cmdreport/report.go, main.go, internal/cmddoc/help.go, internal/cmdreport/spec_test.go]
created: 2026-11-02
id: FEAT-018
status: implemented
title: spec ls lists specs with paths for editing
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# spec ls lists specs with paths for editing

## Summary

`spec ls` (alias `spec list`) prints one aligned line per typed object —
project, feature, task, ADR, or imported doc — with id, type,
status, title, and file path — so users can quickly find the id for
`spec edit <id>` or the path for `$EDITOR`. `--paths` prints paths only,
for piping to `xargs` or scripts; `--all` also lists archived specs.

## Motivation

`spec status` shows only aggregate counts and `spec view`/`spec edit`
require an id. There was no way to answer "which specs exist and where do
they live?" without listing files on disk.

## Requirements

Addresses: REQ-011

## Design

- `cmdList` iterates `Store.Specs()` (id-sorted) and writes tab-aligned
  columns via `text/tabwriter`: ID, TYPE, STATUS, TITLE, PATH (relative to
  the repo root). Ideas are skipped — they have their own `spec inbox`
  listing (FEAT-024).
- Consistent with REQ-011, archived specs are hidden by default; `--all`
  includes them, marked `(archived)` after the status.
- `--paths` suppresses the columns and prints one path per line for
  scripting (`spec ls --paths | xargs $EDITOR`).
- Registered as both `ls` and `list`; documented in usage and `help.go`.

## Acceptance Criteria

- [x] `spec ls` lists every non-archived typed object with id, type,
  status, title, and repo-relative path; ideas are excluded (see `spec inbox`, FEAT-024)
- [x] `spec ls --all` also lists archived specs, marked `(archived)` —
  still no ideas
- [x] `spec ls --paths` prints only paths, one per line
- [x] `spec list` is an alias
- [x] Unit test covers listing, `--all`, and `--paths`
