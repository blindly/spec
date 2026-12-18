---
covers: [internal/cli/ps.go, internal/agent/journal.go, internal/cmdspec/applyjournal.go, internal/cmdspec/applyjournal_test.go, internal/cmdspec/apply.go, internal/cmdreport/ps.go, internal/cmdspec/worktree.go, internal/cmdreport/ps_json.go, main.go, internal/cmdhelp/completion.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, specs/project/PROJ-001-spec.md, internal/git/worktree.go]
created: 2026-12-11
id: FEAT-104
promoted_from: IDEA-009
status: implemented
title: Apply run journal and resume
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Apply run journal and resume

## Summary

`spec apply` can time out, fail verification, or leave partial diffs, and the
terminal output plus current git state do not always explain what happened.
Every apply run now records a durable, gitignored JSON entry under
`.spec/apply-journal/`. `spec apply log` shows the history and `spec ps` marks
each in-flight spec with its most recent run. The journal is debug history
only — it does not resume work — and writing it is best-effort, so it never
changes an apply outcome.

## Motivation

Diagnosing a failed or interrupted apply today means scrolling back through
output that may be gone and reconstructing intent from the working tree. A
structured local record — who ran, which model, when, how long, what changed,
and whether verification passed — makes postmortems concrete and lets `spec
ps` show whether a queued spec last failed an apply. Prompts may contain
secrets or code, so only a hash is stored; paths are repository-relative.

## Requirements

Addresses: REQ-032

## Design

### Record and location

Each run writes `.spec/apply-journal/<timestamp>-<target>.json` containing:
`target`, `agent`, `model` (when configured), `prompt_hash` (SHA-256 hex),
`started_at`/`finished_at` (RFC3339 UTC), `duration_seconds`, `worktree`
(+ `worktree_dir`), `changed_files` (sorted, repo-relative slash paths),
`verify` outcome, `disposition` text, and `ok`. The directory carries its own
`*` `.gitignore` (like `.spec/tmp`), so the journal never dirties git status
and never needs a tracked-ignore edit.

### Write points

- The normal agent loop records an entry after `applyOutcome` judging, using
  a tree snapshot for `changed_files`.
- Worktree apply records one entry on every exit path (pre-check failure,
  outcome failure, empty diff, apply failure, success), capturing the
  temporary worktree path and the imported changed files.
- `recordApplyJournal` swallows write errors: journaling is advisory and must
  never turn a successful apply into a failure.

### Read surfaces

- `spec apply log [--json] [--limit N] [target]` prints entries newest first
  with target, agent, model, duration, worktree flag, disposition, and
  changed files. `--json` follows ADR-006 (one object, arrays never null).
- `spec ps [--json]` marks each in-flight spec with its last journal run
  (`last apply <time> (<ok|failed>)`), and `--json` exposes `last_apply`.
  Malformed/partial journal files are skipped, so a crashed write hides only
  itself.

### Non-goals

No resume or automatic retry: the first version is a record, not a queue.
Prompts are never stored (hash only), no retention pruning ships, and the
journal never mutates specs or the git index.

## Acceptance Criteria

- [x] Every normal and worktree apply run records a JSON entry with target,
      agent, model, prompt hash, timestamps, changed files, and ok/disposition.
- [x] The journal directory self-ignores so it does not dirty git status.
- [x] `spec apply log` renders text and `--json`, supports `--limit` and a
      target filter, and rejects unknown flags.
- [x] `spec ps` shows each in-flight spec's last apply run in text and `--json`.
- [x] Journal writes are best-effort; a failed write never changes the apply
      outcome, and malformed entries are skipped on read.
