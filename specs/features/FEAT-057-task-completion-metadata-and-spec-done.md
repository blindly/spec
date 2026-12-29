---
covers: [internal/cmdcheck/validate.go, internal/cmdspec/done.go, main.go, internal/repo/store.go, internal/spec/spec.go, internal/spec/store.go, internal/repo/templates.go, skills/payload.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, internal/cmdhelp/task_test.go, internal/cmdspec/task_test.go, internal/cmdweb/task_test.go, task_test.go, README.md, AGENTS.md, skills/spec/SKILL.md]
created: 2026-12-03
id: FEAT-057
status: implemented
title: Task completion metadata and spec done
type: feature
verified: 5e92335627e517fe51684ff4dd0eac41589142e3
---

# Task completion metadata and spec done

## Summary

Tasks can carry a lightweight `kind:` classification and a completion record.
`spec done TASK-xxx` marks a task implemented for work completed outside
`spec apply`, optionally recording a result and running repo verification.
The same command supports features (FEAT-125).

## Motivation

Executable tasks can be completed by humans as well as agents. Requiring a
manual frontmatter edit makes the common completion path awkward and loses
useful execution history. Classification makes later filtering and reporting
possible without turning tasks into feature specs.

## Requirements

Addresses: REQ-001, REQ-011, REQ-014

## Design

- When present, task frontmatter `kind:` specifies a single value from
  `bug`, `refactor`, `migration`, `investigation`, or `chore`. `spec new task`
  defaults to `chore` when `--kind` is omitted and reports a usage error
  when the flag is explicitly empty.
- `spec validate` rejects unknown or multiple task kinds and requires the
  `Outcome` section on tasks.
- The task template gains `## Outcome` for a short completion summary.
- `spec done <id>...` accepts non-archived tasks and features whose status
  is neither `implemented` nor a configured done-status. Already implemented
  specs of these types are reported as no-ops. The command sets:
  - `status: implemented`
  - `completed: <today>`
  - `commit: <current git HEAD>` when the repository has one
  - `result: <text>` when `--result <text>` is supplied
- When a result is supplied, `spec done` creates `## Outcome` if absent or
  replaces its content and preserves subsequent sections. It ignores headings
  inside fenced code blocks when locating section boundaries.
- Without a result, `spec done` preserves the existing outcome content.
- `--verify` runs the full `verify:` list, including path-mapped checks, before
  marking any specs done. If verification fails, no status or metadata is changed.
- Completed tasks retain existing presentation semantics: they leave the
  in-flight queue, stay out of `/system`, and remain searchable history.

## Acceptance Criteria

- [x] `spec new task` creates `kind: chore`; `--kind bug` selects `bug`.
- [x] `spec validate` rejects unknown task kinds and missing `Outcome`.
- [x] `spec done TASK-001` marks an unfinished task implemented and records
      completion metadata without requiring an agent.
- [x] `spec done --result "fixed parser" TASK-001` stores the result and
      updates `## Outcome`.
- [x] `spec done --verify TASK-001` verifies first and makes no metadata
      change when verification fails.
- [x] IDs of unsupported types, archived or missing specs, and already
      implemented tasks or features are reported per id without stopping later ids.
- [x] Help, completion, README, AGENTS, and the managed spec skill document
      the command and metadata.
