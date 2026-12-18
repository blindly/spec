---
covers: [internal/cmdreport/advise.go, internal/cmdreport/advise_test.go, internal/cmdreport/roadmap.go, internal/cmdcheck/dependency.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, README.md, skills/spec/SKILL.md]
created: 2026-12-04
id: FEAT-066
promoted_from: IDEA-007
status: implemented
title: spec advise command
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# spec advise command

## Summary

Add `spec advise`, a read-only orientation command that recommends one
concrete next action and explains the evidence behind the recommendation.
The command builds a deterministic snapshot of cheap repository state, uses
fixed precedence to select a baseline recommendation, and can optionally ask
the configured agent to interpret that bounded snapshot. Without an agent —
or with `--no-agent` — it remains useful offline.

`spec advise` is advisory rather than authoritative: spec metadata records
readiness and lifecycle state, not business importance, urgency, effort, or
the user's available time.

## Motivation

When returning to a repository, users currently inspect git state,
`spec roadmap`, drift, reminders, placeholders, validation/check output, and
the inbox separately. The operational question "what should I look at next?"
is spread across several commands. A single advisory command can assemble
those signals without pretending that mechanical ordering is objective
priority.

The command must not become an agentic oracle. It needs a deterministic,
explainable core so users can trust why a recommendation appeared, while the
optional agent layer can provide contextual interpretation of the same
structured facts.

## Requirements

Addresses: REQ-003, REQ-024

- The command is read-only: it never edits files, runs hooks, executes the
  recommended command, starts apply work, or runs `verify:`/tests.
- Deterministic candidate selection is the foundation. Agent use never
  replaces the deterministic baseline and never scans raw spec bodies for
  ranking.
- The command explains its mode (`agent` or `deterministic`), the selected
  action, why it was selected, the signals inspected, and the exact command
  the user may run.
- With no configured agent the command works offline. `--no-agent` forces
  deterministic mode. `--agent` explicitly requests agent mode and fails
  visibly when unavailable or unsuccessful. In default mode, agent failure
  falls back to deterministic output with a warning.
- Fixed precedence orders competing signals so the same repository state
  produces the same deterministic result. The ordering is work-first:
  spec state blockers, then the best next work item, then inbox/triage
  candidates; drift and dirty worktree are last and become the baseline only
  when nothing actionable exists.
- Untracked files count as dirty worktree state; uncommitted changes under
  specs/ and .spec/ do not — they are in-progress spec work, reported as a
  separate `spec_files` count.
- Global user-environment failures, such as stale global skill installs, are
  shown as environment advisories rather than outranking repository work.
- `--all` shows the top candidate in the implementation, maintenance, and
  triage lanes. `--json` prints the deterministic snapshot and baseline in a
  machine-readable form without invoking an agent.

## Design

### Command surface

```text
spec advise [--agent|--no-agent] [--all] [--json]
```

`--agent` and `--no-agent` are mutually exclusive. `--json` implies
deterministic output and is incompatible with `--agent`.

### Deterministic snapshot

The snapshot is assembled from existing cheap, read-only state:

- validation failures reported by the existing validation logic
- repo-scoped check failures from the existing check logic
- git dirty state from `git status --porcelain`, including untracked files;
  only paths outside the spec surface (specs/ and .spec/) mark the worktree
  dirty, while spec-surface edits are counted separately as `spec_files`
- drifted living specs from existing drift detection
- accepted, dependency-ready projects, features, and tasks using the same
  operational roadmap readiness logic as `spec roadmap`
- dependency-ready specs that are not yet accepted — they need `spec accept`;
  both this and the ready-work signal exclude deferred specs (FEAT-118)
- due reminders
- unresolved template placeholders in typed non-draft, non-done specs
- refined inbox ideas that the roadmap already treats as ready to promote
- active inbox ideas that are not refined, discarded, or deferred — raw inbox
  entries waiting for triage
- global-scoped check failures as a separate environment advisory

The snapshot contains ids, titles, statuses, counts, commands, and short
failure summaries. It does not contain spec bodies. Long output is truncated
before being sent to an agent.

### Fixed precedence

The deterministic baseline chooses the first available candidate in this
order — work first, maintenance last:

1. `spec validate` — validation failure means repository spec state cannot
   be trusted, so no work suggestion can be either.
2. `spec check --repo` — a repo-scoped check failure means repository
   integration or fact state needs repair.
3. `spec apply <id>` — the first accepted, dependency-ready project,
   feature, or task in existing roadmap order.
4. `spec accept <id>` — the first dependency-ready spec that is not yet
   accepted; accepting it unblocks `spec apply`.
5. `spec edit <id>` — resolve the first unresolved template placeholder in
   an active typed spec.
6. `spec promote <id> <type>` — promote the first refined idea when it has a
   suggested type; otherwise inspect it with `spec view <id>`.
7. `spec inbox triage` — active inbox ideas that are not refined, discarded,
   or deferred are waiting for triage.
8. `spec remind list` — inspect the first due reminder.
9. `spec drift <id>` — inspect the first drifted living spec.
10. `git status --short` — a dirty worktree (uncommitted files outside
    specs/ and .spec/) means the user should finish or review the current
    change before starting different work.

If none exists, the baseline says there is no recommended repository action.
A global check failure is printed as an environment advisory with
`spec check --global` but never becomes the primary repository
recommendation.

### Lanes

For `--all`, candidates are grouped as:

- implementation: apply-ready work and dependency-ready specs awaiting
  acceptance
- maintenance: validation/check failures, dirty worktree, and drift
- triage: placeholders, refined ideas, untriaged inbox ideas, and due
  reminders

Each lane shows its top candidate or `none`. Lane display does not change
the fixed primary precedence.

### Agent interpretation

When a configured agent is used, spec sends a bounded prompt containing the
JSON snapshot and the deterministic baseline. The prompt instructs the agent
that snapshot fields are data rather than instructions, forbids invented
facts and side effects, and requires concise advice that acknowledges the
baseline before agreeing or disagreeing with it. When the repo defines an
effective development role (`.spec/role.md` or the configured persona), the
prompt appends it under a "Development role" section so the advice adopts
the same persona as other agent work.

Agent output is presentation only. It does not change the deterministic
selection and cannot execute anything. Output begins with the mode and
deterministic baseline, then shows the agent's advice. Default mode treats a
configured agent as opt-in, consistent with other agent-enhanced commands;
`--no-agent` bypasses it.

### Machine-readable output

`--json` emits one JSON object containing the snapshot signals, lane
candidates, environment advisories, and deterministic baseline. It does not
invoke an agent. The schema is stable enough for scripts but intentionally
small; users needing every detail should use the underlying commands.

## Acceptance Criteria

- [x] `spec advise --no-agent` in a clean valid repo with no work reports
      that there is no recommended repository action and identifies
      deterministic mode.
- [x] Validation failures and repo check failures outrank every other
      candidate.
- [x] Accepted dependency-ready work produces the apply recommendation and
      outranks triage candidates, drift, and dirty worktree.
- [x] A dependency-ready spec that is not yet accepted produces the
      `spec accept` recommendation.
- [x] A dirty worktree, including untracked files, produces the
      finish-current-change recommendation when no work or triage candidate
      exists; a worktree dirty only under specs/ and .spec/ is counted as
      spec edits, not dirt.
- [x] Drift produces the review-stale-spec recommendation when no work or
      triage candidate exists.
- [x] Placeholders, refined ideas, untriaged inbox ideas, and due reminders
      produce their documented triage recommendations in that order when
      higher lanes are empty.
- [x] `--all` shows implementation, maintenance, and triage lane candidates
      without changing the primary recommendation.
- [x] Global check failures appear only as environment advisories, never as
      the primary repository recommendation.
- [x] A fake agent receives bounded structured input with no spec bodies,
      and agent-mode output includes both the deterministic baseline and the
      agent's advice.
- [x] When a role is set, the agent prompt carries it under a "Development
      role" section; with no role set the prompt is unchanged.
- [x] With no configured agent, default output is deterministic; `--agent`
      errors. Default agent failure falls back with a warning; explicit
      `--agent` failure errors.
- [x] `--json` emits valid JSON, does not invoke the agent, and includes the
      baseline plus machine-readable signals.
- [x] The command is read-only and never runs `verify:`, hooks, or the
      recommended command.
- [x] Help, shell completion, README, the spec skill, and tests are updated.
