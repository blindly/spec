---
covers: [internal/web/render.go, internal/cmdreport/status.go, internal/config/config.go, internal/cmdweb/web.go, internal/agent/catalog.go, internal/agent/output.go, internal/agent/run.go, internal/repo/agent.go, internal/cmdspec/archive.go, internal/repo/repo.go, internal/cmddoc/help.go, main.go, internal/repo/templates.go, skills/payload.go, internal/cmdreview/system.go, internal/git/drift.go]
created: 2026-11-01
id: FEAT-006
status: implemented
title: Board shows active work by default
type: feature
verified: b4e420a69259da3f82ca5556a41d034f7d8a8757
---

# Board shows active work by default

## Summary

The web board (at `/board`) hides specs that are no longer valid
(deprecated, rejected) by default, behind a toggle, so the board shows what's
being worked on. Implemented specs aren't hidden either: they're the living
description of the system (ADR-003) and have their own view, `/system`
(FEAT-011), so the board holds work in progress (plus refined ideas in a
first "ready" column, FEAT-013).

## Motivation

Deprecated and rejected specs no longer describe the system, and they push
valid specs out of view. Implemented specs were originally hidden too, but
that made valid documentation disappear after implementation (see ADR-003
and FEAT-010), so they're now treated as live.

## Requirements

Addresses: REQ-011

## Design

- **Config key `done_statuses`**, default `[deprecated, rejected]`: the
  statuses that mean "no longer valid". It's configurable because
  `statuses:` is too.
- **Board default:** parked entries are grouped in a visible Deferred column
  (FEAT-118), regardless of their underlying status. Columns for done
  statuses are otherwise hidden. Below the board,
  a line reads "N finished spec(s) hidden — show". It links to
  `/board?all=1`, which shows every column, and that view has a "hide
  finished" link back.
- **Empty columns** stay hidden in both views.
- **`spec status`** shows counts for every status, but lists done statuses
  under a "finished" heading, after active and implemented ones.
- Active tasks appear in their status columns. Implemented tasks are
  available through direct lookup and history views.

## Acceptance Criteria

- [x] The board hides columns for statuses in `done_statuses` (default: deprecated, rejected)
- [x] Implemented specs stay visible by default (in `/system`, FEAT-011)
- [x] The board shows how many finished specs are hidden, with a link to `?all=1`
- [x] The board with `?all=1` shows every non-empty column, with a link back
- [x] `done_statuses` in config changes which columns are hidden
- [x] `spec status` groups done statuses under "finished"
- [x] Web and unit tests cover the default, `?all=1`, and a custom `done_statuses`
- [x] README config section documents `done_statuses`
