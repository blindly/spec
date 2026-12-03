---
covers: [commands.go, done.go, main.go, store.go, templates.go, help.go, completion.go, task_test.go, README.md, AGENTS.md, skills/spec/SKILL.md]
created: 2026-12-03
id: FEAT-057
status: implemented
title: Task completion metadata and spec done
type: feature
---

# Task completion metadata and spec done

## Summary

Tasks can carry a lightweight `kind:` classification and a completion record.
`spec done TASK-xxx` marks a task implemented for work completed outside
`spec apply`, optionally recording a result and running repo verification.

## Motivation

Executable tasks can be completed by humans as well as agents. Requiring a
manual frontmatter edit makes the common completion path awkward and loses
useful execution history. Classification makes later filtering and reporting
possible without turning tasks into feature specs.

## Requirements

Addresses: REQ-001, REQ-011, REQ-014

## Design

- Task frontmatter supports `kind:` with the values `bug`, `refactor`,
  `migration`, `investigation`, and `chore`. `spec new task` defaults to
  `chore`; `spec new task --kind <kind> <title>` selects another kind.
- `spec validate` rejects an invalid task kind and requires the `Outcome`
  section on tasks.
- The task template gains `## Outcome` for a short completion summary.
- `spec done <TASK-id>...` accepts only non-archived tasks that are not
  already implemented. It sets:
  - `status: implemented`
  - `completed: <today>`
  - `commit: <current git HEAD>` when the repository has one
  - `result: <text>` when `--result <text>` is supplied
- `spec done` replaces the task's `## Outcome` placeholder/content with the
  result text when supplied; otherwise it leaves existing outcome content
  unchanged.
- `--verify` runs the configured `verify:` commands before marking tasks
  done. If verification fails, no task status or metadata is changed.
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
- [x] Non-task, archived, missing, and already-implemented ids are reported
      per id without stopping later ids.
- [x] Help, completion, README, AGENTS, and the managed spec skill document
      the command and metadata.
