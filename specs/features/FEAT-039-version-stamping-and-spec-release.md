---
covers: [internal/buildinfo/stamp.go, internal/cmdgit/version.go, internal/cmdgit/version_test.go, internal/cmdgit/commit.go, internal/git/git.go, internal/config/config.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go]
created: 2026-11-24
depends_on: [FEAT-037, FEAT-036]
id: FEAT-039
status: implemented
title: VERSION stamping in spec commit and spec release
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# FEAT-039: VERSION stamping in spec commit and `spec release`

## Summary

Release versioning is owned by spec itself: `spec commit` refreshes a
build-stamp `VERSION` file on every commit, and `spec release` stamps a
VERSION-only commit, pushes, and tags `v<stamp>` for the release
workflow. This replaces external task tooling (`inv bump` in a personal
taskfile — unavailable where invoke isn't wired, e.g. Windows).

## Requirements

- `spec commit` stamps VERSION when the file exists and includes it in
  the commit
- `spec release` produces a VERSION-only `chore: bump <stamp>` commit,
  pushes the branch, and pushes `v<stamp>`
- Visible failure when `release: true` is unset, on a dirty tree, on
  missing VERSION, or on an existing tag

## Design

A `VERSION` file at the repo root **opts the repo in**. The stamp is
`<major>.<yy>.<mm>-build-<ddhhmm>` — a pure function of wall clock, so
it is always monotonic and needs no human input:

- The major is read from the existing file, so editing VERSION's major
  and committing is how a major bump rides a normal commit; `spec
  release --major N` forces it.
- The major auto-increments only when the fresh stamp would sort before
  the stored one (clock regression across machines/timezones).
- `version_stamp: false` in `.spec/config.yml` opts a repo back out —
  for repos that have a VERSION file under a different scheme.
- `release: true` in the repo's `.spec/config.yml` opts into releasing —
  `spec release` refuses without it. The key is repo-only by design: a
  global `release: true` would silently enable tagging everywhere.

`spec commit` stamps before staging so the refresh rides the same
commit; on an otherwise-clean tree this yields a stamp-only commit — a
bump without a release. `spec release` requires a clean tree (commit
first) so the VERSION commit stays bookkeeping-only and auditable; the
`chore:` subject self-attests spec-neutrality under FEAT-036 — no
trailer needed. Before pushing the branch, release runs the same
in-process coverage gate as `spec push` over the pending branch range.
The gate runs before stamping or committing, so a refused release leaves
the repo untouched; the release-created `chore:` commit is self-attesting
and need not be included in that range. The child branch and tag pushes
then carry `SPEC_SKIP=1`
for spec-managed hooks: the hook must not duplicate the gate, and a hook
trampoline newer than the installed binary must not deadlock the first
release that would publish the required binary. Raw `git push` remains
hook-enforced. When HEAD already carries the fresh stamp (a `spec
commit` in the same minute), no VERSION commit is made — release just
tags HEAD. An existing `v<stamp>` tag errors rather than retagging —
except the resumable failure shape: when VERSION still carries that
stamp and the local tag points at HEAD, release reuses the tag and
pushes it instead of forcing manual recovery. This makes a failed tag
push retryable by fixing the cause and rerunning `spec release`, even
after the minute has advanced; a tag pointing anywhere else remains an
error. For parseable git pushes, release checks the remote first: an
already-published tag is still a duplicate-release error. Opaque custom
push commands cannot be queried that way, so the matching local tag is
treated as the resumable shape and the custom command runs again.

## Acceptance Criteria

- [x] `spec commit` stamps VERSION when the file exists (config
  `version_stamp: false` opts out); the stamp rides the same commit
- [x] `spec release` produces a VERSION-only `chore: bump <stamp>`
  commit, runs the in-process coverage gate, pushes the branch, and
  pushes `v<stamp>` without depending on spec-managed hook trampolines.
  Branch and tag push output streams through, with confirmations naming
  the pushed ref, target, and remote when the command is parseable;
  `--major` forces the major
- [x] `release` fails visibly when `release: true` is unset
  (repo-only config key), on a dirty tree, a missing VERSION file, or
  an existing conflicting tag — no silent re-tag. A local tag matching
  VERSION and HEAD is reused so an interrupted tag push can resume by
  rerunning `spec release`
- [x] Stamp format `<major>.<yy>.<mm>-build-<ddhhmm>` with the
  clock-regression major bump
