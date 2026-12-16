---
created: 2026-12-16
id: TASK-031
kind: bug
status: implemented
title: advise ranks maintenance over work suggestions
type: task
---

# advise ranks maintenance over work suggestions

## Problem

`spec advise` exists to answer "what spec work should I do next" — the best
item among not-yet-done specs and the inbox. The fixed precedence puts
dirty-worktree and drift maintenance above ready work, so routine or noisy
signals crowd out the actual recommendation.

## Plan

1. Reorder `selectAdvice` so the baseline is work-first: validation and
   repo-check failures stay on top (untrusted spec state can't rank work),
   then `spec apply` ready work, `spec accept` for not-yet-accepted active
   specs (new candidate), `spec edit` placeholder repair, `spec promote`
   refined ideas, `spec inbox triage` for unrefined active ideas (new
   signal), due reminders, then drift and dirty worktree last — shown in the
   signals summary and `--all` lanes but only becoming the baseline when
   nothing actionable exists.
2. Add signals: unrefined active inbox idea refs; active spec refs that are
   dependency-ready but not yet accepted.
3. Extend tests for the new precedence and signals; update FEAT-066's
   precedence list, snapshot description, lanes note, and acceptance
   criteria.

## Spec Impact

Not spec-neutral: updates FEAT-066 (spec advise command) — reorders the
deterministic precedence and adds inbox/acceptance candidates.

## Acceptance Criteria

- [x] Accepted dependency-ready work outranks drift and dirty worktree.
- [x] A dependency-ready spec that is not yet accepted produces a
      `spec accept <id>` candidate.
- [x] Unrefined active inbox ideas produce a `spec inbox triage` candidate;
      refined ideas keep their promote/view candidate.
- [x] Drift and dirty worktree remain visible in the signals summary and
      `--all` lanes and still become the baseline when no work or triage
      candidate exists.
- [x] Validation and repo-check failures still outrank everything.
- [x] FEAT-066 documents the new precedence and signals.

## Outcome

Done. `selectAdvice` reordered work-first: validation, repo check, apply, accept, placeholders, promote/view, inbox triage, reminders, drift, dirty — with a single ordered list driving both baseline and lane winners. New signals: acceptable (dependency-ready, not accepted) and untriaged_inbox (active ideas not refined/discarded), computed via shared adviceReadyRefs/adviceUntriagedIdeaRefs. Signals summary extended. Tests updated + added (accept, inbox triage, drift-wins-when-no-work); FEAT-066 updated.
