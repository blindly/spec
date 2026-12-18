---
covers: [internal/cmdgit/commit.go, internal/git/git.go, internal/cmdgit/commit_test.go, internal/cli/exitcode.go, internal/cmdreview/review.go, skills/spec_test.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, specs/project/PROJ-001-spec.md, specs/features/FEAT-037-spec-commit.md, specs/features/FEAT-086-spec-review-command-for-agent-driven-code-review.md, specs/features/FEAT-088-spec-clean-run-the-clean-command-list.md]
created: 2026-12-10
depends_on: [FEAT-037, FEAT-086]
id: FEAT-095
status: implemented
title: spec commit cleans review reports
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# spec commit cleans review reports

## Summary

After `spec commit` successfully creates a commit, it removes transient
`REVIEW_*.md` reports from the top level of `.spec/tmp/`. Commit is the
lifecycle boundary for pre-commit review handoff artifacts: the reviewed
working tree has been committed, so retaining the reports only risks reuse
of stale findings. The final review in `spec flow` writes the same
handoff artifact and follows the same cleanup rules; flow itself does not
commit or remove reports.

## Motivation

`spec review` reports exist so one harness can hand findings to another
without copying a large review through the conversation. They are not living
documentation and are already ignored as transient generated state. Manual
cleanup is easy to forget, however, and a stale report is worse than no
report because a later agent may apply findings against code that has
already changed.

`spec commit` is a reliable boundary because it stages the entire working
tree before committing. Once that commit exists, every pending pre-commit
review report describes a tree state that no longer exists. Deleting those
spec-owned reports at that point removes an operational chore from agents
without invoking user-configured repository cleanup or inferring arbitrary
deletion targets.

## Requirements

Addresses: REQ-028, REQ-029

- A successful `spec commit` removes every top-level `.spec/tmp/REVIEW_*.md`
  report, regardless of which spec scope produced it, because `spec commit`
  stages and commits the whole working tree.
- Reports remain untouched when `spec commit` fails, when pre-commit or
  verify checks fail, when coverage refuses the commit, or when there is
  nothing to commit.
- Cleanup happens once the commit object exists. When `push_on_commit` is
  enabled, a later push failure does not resurrect or preserve reports.
- Removal is best-effort after the commit: failures produce a warning but do
  not turn the already-successful commit into a failed command.
- Only top-level files matching `REVIEW_*.md` beneath `.spec/tmp/` are
  removal candidates. `.spec/tmp/.gitignore`, unrelated files, nested
  directories, and user content remain untouched.
- When reports are removed, stdout includes a concise count so the artifact
  lifecycle is visible. No output is added when there are no reports.
- This is deterministic retirement of spec-owned transient artifacts, not
  execution of the repository's `clean:` commands and not a general
  delete-by-glob feature. REQ-029 must be clarified so its explicit-cleanup
  safety boundary governs user/repository cleanup configuration without
  prohibiting documented lifecycle cleanup of spec-owned transient files.

## Design

### Commit integration

Run cleanup immediately after `git commit` succeeds and before the optional
`push_on_commit` push. At that point the commit exists even if the push
later fails. Do not run cleanup on the early `nothing to commit` path or on
any error path before a commit is created.

Enumerate only `filepath.Join(root, ".spec", "tmp", "REVIEW_*.md")` — the
review report directory's top level, never recursively. Remove regular
report files and report-named symlinks; leave directories or unusual entries
in place and warn rather than treating them as report cleanup success.
Aggregate removal failures into a warning on stderr after the commit output,
but return success unless the optional push itself fails.

When one or more reports are removed, print a concise line such as
`removed 2 review report(s) from .spec/tmp` after the commit output. The
line is informational only; report cleanup is not part of coverage
attestation, pre-commit checks, or push gating.

### Safety boundary

This behavior is narrower than REQ-029's cleanup prohibition as originally
written. It does not scan the repository, infer generated artifacts, execute
configured `clean:` entries, or expose a general deletion mechanism. It
deletes only deterministic files created by `spec review` in a spec-owned,
self-ignored transient directory, and only after the command boundary that
makes them stale. Update REQ-029's wording to preserve the user-configured
cleanup guarantee while naming this narrow artifact-lifecycle exception.

FEAT-037 documents the commit-side behavior. FEAT-086 continues to own the
review report format and storage location, with its lifecycle guidance
updated so agents know a successful `spec commit` performs final cleanup.
The spec skill should still teach agents not to delete reports before the
follow-up harness has consumed them; manual deletion is only a fallback for
review work abandoned without a commit.

## Acceptance Criteria

- [x] A successful `spec commit` removes all top-level
      `.spec/tmp/REVIEW_*.md` files and prints the concise removal count.
- [x] Multiple reports from different review scopes are all removed;
      `.spec/tmp/.gitignore`, unrelated files, nested directories, and
      non-matching names remain.
- [x] Reports remain in place when `spec commit` reports nothing to commit
      and when pre-commit checks, coverage attestation, or the git commit
      itself fail.
- [x] With `push_on_commit` enabled, reports are removed once the commit
      exists even if the subsequent push fails.
- [x] Removal failure is a warning rather than a commit failure.
- [x] `spec commit` never invokes configured `clean:` entries, and cleanup
      does not recurse or remove user-defined paths.
- [x] REQ-029, FEAT-037, FEAT-086, command help/README, and the spec skill
      document the automatic artifact lifecycle and its safety boundary.
- [x] Tests cover successful cleanup, multiple scopes, preservation of
      unrelated tmp content, no-op/failure paths, push failure ordering, and
      best-effort removal warnings.
