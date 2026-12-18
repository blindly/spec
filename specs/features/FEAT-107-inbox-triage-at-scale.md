---
covers: [internal/cmdspec/inbox.go, internal/repo/metadata.go, internal/cmdspec/inbox_triage.go, internal/cmdspec/inbox_triage_test.go, main.go, internal/cmdhelp/completion.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, specs/project/PROJ-001-spec.md]
created: 2026-12-11
id: FEAT-107
promoted_from: IDEA-006
status: implemented
title: Inbox triage at scale
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Inbox triage at scale

## Summary

A large refined inbox still takes one-by-one `spec promote`/`spec discard`
work to clear. `spec inbox triage` walks active ideas in ID order with enough
context to decide — title, suggested type, a notes excerpt, and likely
overlaps with other ideas — and offers promote, discard, mark-duplicate, skip
(defer), or quit per idea. `--json` emits the same review as a deterministic
report for harnesses and scripts, with no prompts.

## Motivation

Batch refinement (FEAT-017) prepares ideas, but deciding what to do with them
is still manual and scattered: promote one, list again, discard one, forget
where you were. At scale the missing pieces are (a) a single pass that keeps
place, (b) enough inline context to decide without opening each file, and
(c) a cheap signal for likely duplicates so overlapping ideas get merged or
closed deliberately instead of silently duplicated.

Triage is intentionally conservative: it never auto-promotes or auto-merges,
similarity is advisory, and every mutating choice asks for confirmation unless
`--yes` is passed. Skipping leaves the idea untouched, so a triage pass is
safe to interrupt.

## Requirements

Addresses: REQ-035

## Design

### Command surface

`spec inbox triage [--json] [--yes] [IDEA-id...]`

- No IDs: active ideas only — type `idea`, not archived, status in
  `idea_statuses`, not `discarded` and not deferred — in ID order. Deferred
  ideas also stay out of the similarity pool unless explicitly selected.
  Explicit IDs select ideas regardless of discard status or deferral
  (archived ideas are refused), so a
  previous discard can be revisited.
- `--json`: read-only report (ADR-006): one object with `ideas` (id, status,
  title, suggested type, path, `similar` IDs and `similarity` scores) and
  `similar_groups` (arrays of IDs likely to overlap). Deterministic order,
  arrays never null. No prompts, no mutations.
- `--yes`: skip the per-action confirmation prompt; the interactive choice
  still comes from stdin.
- Interactive triage requires a terminal. Without one, refuse with a pointer
  to `--json` rather than consuming EOF as "quit".

### Interactive loop

For each idea, show ID, status, suggested type, title, a short plain-text
excerpt of its notes (headings and template TODO stripped), and any similar
ideas with rounded scores. Prompt:

`[p]romote [d]iscard [m]ark duplicate [s]kip [q]uit >`

- `p` — promote with the suggested type; if none, ask for
  `project|feature|task|adr`. Reuses `promoteIdea`, so dependents'
  `depends_on` are rewritten and the idea file is removed exactly as
  `spec promote` does. With no confirmation, double-check the target before
  writing.
- `d` — mark discarded via `discardIdea` (reversible by editing status).
- `m` — mark the idea a duplicate: set status `discarded` and
  `duplicate_of: <ID>`, leaving the notes in place as history. No body merge;
  the surviving idea keeps its content. Refuses a missing or self target.
- `s` — skip: leave the idea unchanged and move on.
- `q` — stop the pass; remaining ideas are untouched. Any other input
  re-prompts for that idea.

A summary line reports how many were promoted, discarded, marked duplicate,
and skipped.

### Similarity

Offline and deterministic: normalize title+body to lowercase alphanumeric
words, drop stopwords and very short tokens, and compare word sets with the
Jaccard coefficient. Two ideas are flagged as similar when they share at least
three meaningful tokens and score at or above a conservative threshold
(0.4). Results are advisory context only; triage never merges automatically.

### Non-goals

No agent calls, no automatic promotion or merging, and no web-UI change.
Merging bodies is out of scope: duplicates are closed with a cross-reference,
not concatenated. Skipping a triage item does not set the persistent marker;
use `spec defer <id>` separately to park it (FEAT-118).

## Acceptance Criteria

- [x] `spec inbox triage` walks active ideas in ID order, showing context and
      advisory similar ideas, with promote/discard/duplicate/skip/quit choices.
- [x] Promote reuses the existing promotion path (suggested type, dependency
      rewrite, `promoted_from`), and discard/duplicate are reversible metadata
      changes rather than deletions.
- [x] Every mutating choice requires confirmation unless `--yes`; skip leaves
      the idea untouched; `q` stops cleanly.
- [x] `spec inbox triage --json` emits a deterministic ADR-006 report with
      per-idea state and similar IDs plus `similar_groups`, and performs no
      mutations.
- [x] Triage refuses non-interactive use without `--json` and refuses archived
      or non-idea IDs.
- [x] Help, completion, README, and the managed `spec` skill document triage.
