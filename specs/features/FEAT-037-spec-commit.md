---
covers: [internal/cmdgit/commit.go, internal/git/git.go, internal/cmdgit/commit_test.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, README.md, skills/spec/SKILL.md]
created: 2026-11-23
id: FEAT-037
status: implemented
title: spec commit — staging, message, and spec attestation
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# spec commit — staging, message, and spec attestation

## Summary

`spec commit [-m msg] [--exempt reason] [--agent]` stages everything
and commits — a thin wrapper that owns the spec-coverage contract the
pre-push hook enforces, so callers (humans, `tasks.py`, agents) don't
re-implement the gate. Messages use conventional-commit style.

## Motivation

FEAT-036's hook made "behavior ships with its spec" mechanical, which
pushed the *attestation* question upstream: the attestation has to land
in the commit message. Putting that logic in each caller (tasks.py,
shell aliases, agents) forks the rule — the first attempt did exactly
that. `spec commit` keeps one implementation in the binary that
generates the hook.

## Requirements

Addresses: REQ-014

## Design

- Refreshes `VERSION` when the repo has one (`version_stamp: false`
  opts out — FEAT-039), then `git add -A`, then commit with `-m`, an
  agent-written message (`--agent`, FEAT-038), or a `chore:`-prefixed
  diff summary (`chore: update N files (+a -d): f, g, +k more`).
- **Gate** (same rule as the hook): spec repo, at least one staged
  file outside `specs/`/`.spec/`, and no `specs/` file staged → the
  commit needs attestation, which is any of:
  - a `Spec-Exempt: <reason>` trailer — explicit, wins over anything
    else (`--exempt` appends it);
  - a non-`feat` conventional-commit subject (`fix:`, `docs:`,
    `test:`, `chore:`, `refactor:`, `perf:`, `style:`, `ci:`,
    `build:`, `revert:`) — the routine spec-neutral categories;
  - anything else (`feat:`, `type!:`, bare text) → rejects the commit
    before updating HEAD and leaves the staged changes in place.
    `SPEC_SKIP=1` bypasses this coverage check.
- Use `spec diff` (FEAT-096) for read-only pre-commit orientation. Its
  project/feature update signal and explicit coverage report are advisory,
  not a prediction of the commit gate. Read-only `git diff` remains useful
  for detailed patch inspection.
- Nothing to commit prints `nothing to commit` and exits 0.
- Once a commit object exists, top-level `.spec/tmp/REVIEW_*.md` review
  reports are retired as stale transient handoff artifacts (FEAT-095).
  Cleanup prints a count when reports are removed, warns rather than
  failing on removal problems, happens before any `push_on_commit` push,
  and never runs on failure or nothing-to-commit paths.
- Requires a spec repo (`mustStore`); callers outside spec repos use
  plain `git commit` — matching how tasks.py delegates only in
  spec-managed dirs.
- The bundled skill separates caller workflow from the command's
  implementation: agents working in spec-managed repos must not mutate
  repository state with raw `git add`, `git commit`, or `git push`
  commands. `spec commit` and `spec push` are the supported mutation
  interfaces; raw-git escape hatches are user-directed recovery paths, not
  routine agent workflow.

## Acceptance Criteria

- [x] `spec commit` stages all changes and commits with `-m`, an
  agent message (`--agent`), or a `chore:`-prefixed summary
- [x] Uncovered commits pass silently when the message already
  attests — `Spec-Exempt:` trailer or non-`feat:` prefix; `--exempt`
  appends the trailer
- [x] An uncovered commit whose message attests nothing (bare or
  `feat:`) is rejected before updating HEAD
- [x] The bundled skill instructs agents not to mutate spec-managed repos
  with raw `git add`/`git commit`/`git push`, to use `spec commit` and
  `spec push` instead, and to include the governing spec update in each
  behavior-changing commit
- [x] Tasks-style callers can delegate wholesale; documented in help,
  completion, README, and the spec skill
- [x] Successful commits retire `.spec/tmp/REVIEW_*.md` artifacts while
  failure and nothing-to-commit paths preserve them
- [x] Tests cover the trailer, prefix, refusal, and nothing-to-commit
  paths against a real git repo
