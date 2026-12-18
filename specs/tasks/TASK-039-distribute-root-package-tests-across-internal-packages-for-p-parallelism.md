---
acceptance: satisfied
acceptance_agent: freehand
acceptance_at: 2026-12-18T15:41:32Z
commit: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
completed: 2026-12-18
covers: [frontmatter.go, internal/maintenance/verify.go, internal/cmdweb/view.go, jsonout.go, args.go, internal/cmdconfig/describe.go, internal/cmdreview/diff.go, verify.go, internal/cmdspec/inbox_json.go, agent.go, advise.go, archive.go, applyjournal.go, worktree.go, internal/cmdweb/args.go, persona.go, internal/cli/terminal.go, factcheck.go, version.go, specdiff.go, internal/maintenance/args.go, help_topics.go, internal/testutil/agents.go, internal/testutil/build.go, internal/repo/validationcycle.go, globalsecrets.go, internal/testutil/repofixture/crossrepo.go, lint.go, internal/repo/reminders.go, commit.go, graph.go, internal/cmdskill/hooks.go, config.go, internal/cmdconfig/init.go, templates.go, internal/cmddoc/help_topics.go, internal/repo/globalsecrets.go, internal/cmdreview/specdiff.go, internal/cmdcheck/placeholders.go, inbox.go, internal/cmdconfig/migrate.go, internal/cmdspec/args.go, preapply.go, migrate.go, done.go, internal/cmdspec/worktree.go, commands.go, internal/cmdreview/acceptance.go, drift.go, web.go, preset.go, internal/repo/checkscope.go, internal/cmdspec/new.go, internal/cmdreport/analyze.go, imported.go, internal/cmdspec/defer.go, internal/cmdskill/skillownership.go, internal/cmdcheck/imported.go, suggest.go, internal/cmdspec/bootstrap.go, internal/testutil/temp_other.go, internal/cmdupdate/args.go, internal/buildinfo/build.go, internal/cmdreport/ps.go, internal/cmdspec/inbox_triage.go, factdiscover.go, internal/repo/factcheck.go, internal/repo/role.go, internal/testutil/specs.go, internal/cmdspec/applyjournal.go, internal/repo/persona_meta.go, review.go, completion.go, refine_coverage.go, internal/repo/jsonout.go, internal/cmdskill/prepush.go, internal/cmdspec/edit.go, internal/cmdreport/status_json.go, skill.go, internal/cmdspec/done.go, internal/cmdgit/push.go, internal/cmdreview/verify_paths.go, internal/testutil/repofixture/repo.go, internal/repo/init.go, internal/cmdskill/skilldiff.go, crossrepo.go, system.go, internal/repo/factdiscover.go, store.go, internal/cmdreport/list_json.go, internal/cmdreview/drift_json.go, update.go, persona_meta.go, facts.go, driftcmd.go, skillownership.go, internal/repo/persona.go, internal/cmdconfig/preset.go, acceptance.go, internal/testutil/output.go, internal/cmdcheck/dependency.go, internal/testutil/repofixture/review.go, push.go, internal/repoinfo/files.go, internal/cmdcheck/lint.go, reminders.go, help.go, internal/cmdcheck/import.go, internal/repoinfo/detect.go, internal/testutil/fixtures.go, placeholders.go, view.go, internal/cmdgit/version.go, inbox_triage.go, internal/cmdcheck/crossrepo.go, internal/testutil/temp_linux.go, internal/cmdreport/ps_json.go, internal/cmdreport/graph.go, internal/cmdspec/refine_coverage.go, prepush.go, diff.go, internal/cmdreport/args.go, agentconfig.go, internal/cmdspec/flow.go, describe.go, role.go, skilldiff.go, internal/buildinfo/stamp.go, internal/cmdspec/preapply.go, internal/testutil/git.go, internal/cmdreport/roadmap_json.go, defer.go, internal/testutil/testutil.go, verifyconfig.go, internal/cmdreport/advise.go, internal/repo/pointers.go, flow.go, hooks.go]
created: 2026-12-18
id: TASK-039
kind: chore
result: Moved command families and tests into internal packages. The uncached default suite ran in 46 seconds with all 683 top-level tests accounted for; all verification checks passed.
status: implemented
title: move command layer and tests into internal packages for -p parallelism
type: task
---

# move command layer and tests into internal packages for -p parallelism

## Problem

`go test ./...` takes ~9min wall-clock because all 63 test files (641
tests) live in package `spec` (root, `package main`) and run fully
serially — `t.Parallel` is unusable (tests mutate process state via
`t.Setenv`/`os.Chdir`), so the only lever is `go test -p` package
parallelism. Measured in TASK-038: summed test elapsed 469s ≈ the whole
478s package wall.

Test files cannot move on their own: package main is not importable and
nearly every test calls unexported command functions (`cmdApply`,
`invokeFlow`, `setupRepo`…). The tests can only relocate alongside the
code they exercise.

## Plan

1. Move command implementations out of `package main` into cohesive
   internal packages — continuing the FEAT-111 direction. Group by
   domain (e.g. `internal/cli` already exists, or new `internal/cmd*`
   groupings); `main.go` keeps only the dispatch table calling the moved
   entrypoints, which must be exported.
2. Promote shared test scaffolding (`setupRepo`, `setHome`, `writeFile`,
   `gitInit`, fake-agent writers, `invoke*`, spec builders) into
   `internal/testutil` as exported helpers.
3. Move each test file beside the code it exercises; tests covering
   cross-command wiring stay in root or a dedicated `package main_test`
   grouping. Several test binaries are the goal, not a specific layout.
4. Keep behavior identical — this is a code-motion refactor. No exported
   CLI surface changes; `spec` the binary works exactly as before.
5. Verify `go test ./...` wall-clock drops materially (target < ~3min)
   with every test still running.

## Spec Impact

Structural change: update FEAT-111 (organize Go source into cohesive
packages) in the same change to record that the command layer and tests
completed the move into internal packages. No user-visible behavior
change.

## Acceptance Criteria

- [x] `go test ./...` runs in < ~3min wall-clock (from ~9min) on the
  same machine, all tests still running.
- [x] `main.go` is dispatch-only; command implementations live in
  internal packages with their tests beside them.
- [x] `spec verify`, `pre_commit`, and `spec check` all pass.
- [x] FEAT-111 is updated to reflect the completed restructure.

## Outcome

`main.go` now wires internal command families together. Command tests run
beside their implementations and use shared fixtures in `internal/testutil`;
CLI wiring and selected cross-command tests stay at the root.

On the task machine, the uncached default suite took **45.6 seconds**
(`go test -count=1 -json ./...`), down from the 478-second root package
baseline in TASK-038. On the same explicit tmpfs, the old and new full
suites took about 38 and 21 seconds, respectively. The full-suite inventory
still has 683 top-level tests, with the same environment-dependent skip.

The rebuilt binary matched baseline help, JSON, errors, exit codes, and
shell completion candidates across 94 invocations. `spec verify` (including
`go test ./...`, `go vet ./...`, `spec validate`, and `spec check`) and
`spec precheck` passed. FEAT-111 now documents the package layout, and living
coverage follows relocated files. FEAT-119 also documents the existing
no-design-agent behavior in flow previews.
