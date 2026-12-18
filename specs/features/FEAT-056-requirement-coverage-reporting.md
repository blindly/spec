---
covers: [internal/cli/report.go, internal/cmdreport/report.go, internal/cmdreport/status.go, internal/repo/repo.go, internal/cmdspec/archive_test.go, internal/cmdweb/archive_test.go, internal/cmdreport/spec_test.go, internal/cmdhelp/task_test.go, internal/cmdspec/task_test.go, internal/cmdweb/task_test.go, task_test.go]
created: 2026-12-03
id: FEAT-056
status: implemented
title: Requirement coverage reporting
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Requirement coverage reporting

## Summary

`spec trace` reports each `REQ-xxx` defined by project specs together with
the feature specs that implement it. `spec status` reports the aggregate
coverage count. Tasks, ADRs, imported docs, and ideas do not satisfy project
requirements.

## Motivation

Requirement coverage is the main traceability signal in a spec-managed
repository: it shows which canonical project requirements have feature-level
documentation and which still need a feature spec.

## Requirements

Addresses: REQ-010

## Design

- `spec trace` scans project specs for `REQ-xxx` tokens in body order,
  records the defining project spec, then scans feature specs for matching
  requirement references.
- The trace table prints `REQ`, `DEFINED-IN`, and `IMPLEMENTED-BY`.
  Multiple implementing features are comma-separated; archived features are
  labeled `(archived)` and still count as historical coverage.
- `spec status` performs the same project-requirement scan and feature
  coverage check, but prints only the aggregate
  `Requirements: N/M traced to features` count.
- Only `type: feature` objects count as implementing requirements. This
  preserves the strict PROJ → FEAT traceability boundary after executable
  tasks were added: implemented tasks are work history, not behavior
  specifications.
- Requirement matching is intentionally textual: a feature implements a
  requirement by naming `REQ-xxx` in its requirements section or body.

## Acceptance Criteria

- [x] `spec trace` prints every project-defined `REQ-xxx`, its defining
      PROJ spec, and all feature specs that reference it.
- [x] `spec status` prints aggregate requirement coverage.
- [x] Tasks and other non-feature objects never satisfy requirement
      coverage.
- [x] Archived implementing features remain labeled and counted as
      historical coverage.
