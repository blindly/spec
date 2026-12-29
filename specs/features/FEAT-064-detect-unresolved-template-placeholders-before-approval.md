---
covers: [internal/cmdcheck/placeholders.go, internal/cmdspec/placeholders_test.go, internal/cmdspec/accept.go, internal/cmdspec/apply.go, internal/cmdcheck/check.go, internal/cmddoc/help.go, internal/cmdhelp/task_test.go, internal/cmdspec/task_test.go, internal/cmdweb/task_test.go, task_test.go, internal/cmdspec/apply_test.go, README.md, skills/spec/SKILL.md]
created: 2026-12-04
id: FEAT-064
promoted_from: IDEA-005
status: implemented
title: Detect unresolved template placeholders before approval
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Detect unresolved template placeholders before approval

## Summary

Typed specs can pass validation while still containing untouched template
placeholder text — every required heading present, no real content. Drafts
legitimately need that workspace, but placeholders must be flagged once work
is proposed, block `spec accept`, and block `spec apply` unless forced.
`spec check` warns about accepted or implemented specs that still carry
placeholder text, pointing at the affected spec, section, and line.

## Motivation

A feature or task can have all the required headings and still contain an
untouched template line, an empty acceptance criteria list, or a stub
`Addresses:` line. Validation only checks structure, so half-formed specs
sail into the approval and apply queue, where an agent may implement a
specification nobody actually wrote. The approval gate is not sufficient by
itself: proposed specs can be applied directly by id, bypassing acceptance
entirely.

## Requirements

Addresses: REQ-022

- Drafts must not be flagged: they are the legitimate workspace for
  unfinished content.
- Detection must be conservative enough that prose mentioning placeholders,
  and template examples quoted in documentation, do not produce findings.
- The gates must cover both approval paths: `spec accept` and direct
  `spec apply` of proposed work.

## Design

### Detection rules

A spec body is scanned line by line. Lines inside fenced code blocks
(indented or not, backtick or tilde fences) are skipped: implemented specs
legitimately quote the templates as documentation examples. Outside fences,
a line is an unresolved placeholder when it matches any of:

- a line whose first word is the uppercase marker `TODO` — covers both the
  bare template line and template hint lines such as `TODO: Describe…`
- a list item (`-`, `*`, `+`, or numbered, including checkbox items
  `- [ ]` / `- [x]`) whose item text starts with the `TODO` marker
- an `Addresses: TODO` requirements stub
- an H1 that is exactly the unexpanded template token `# {{.Title}}`

Each finding records the line number, the nearest preceding level-two
section heading, and the trimmed line text. Matching is case-sensitive and
word-boundaried: prose that merely mentions the marker mid-sentence, or
words like `TODOs`, produces no finding.

### Which specs are scanned

Typed specs — project, feature, task, adr — whose status is not `draft` and
not in `done_statuses`. Drafts are exempt as working space;
deprecated/rejected specs are retired and not worth noise. Proposed,
accepted, implemented, and custom active statuses are all scanned.
Inbox ideas are not scanned: they are freeform notes outside the approval
lifecycle, and a promoted idea's placeholders are caught in the resulting
typed spec instead.

### Gates

- `spec check` warns (never fails) once per finding:
  `WARN  <id>: unresolved template placeholder in <section> (line <n>): <text>`.
  Warning rather than failure matches the existing treatment of possible
  secret leaks and drift, and avoids blocking all verification over a
  documentation-quality issue.
- `spec accept` refuses a spec that has findings, printing them and leaving
  the status unchanged; other ids in the same invocation still process.
  There is no override flag: the fix is always to write the content, and
  rewording is the escape hatch for the rare intentional use.
- `spec apply` refuses an explicitly named spec that has findings unless
  `--force` is given (`--force` is the existing general override). In the
  implicit no-id sweep, accepted specs with findings are skipped with a
  printed warning rather than blocking the whole batch, since implicit
  apply is a convenience scan and skipping is the safe direction.

`spec validate` is unchanged: it enforces structural invariants, not
content quality, and has no warning channel. The placeholder gate does
not run for `spec done` (including feature completion in FEAT-125) or in
the web UI.

## Acceptance Criteria

- [x] A proposed/accepted/implemented typed spec with a bare template marker line, a template hint line, a checkbox placeholder item, or an `Addresses:` stub produces findings with correct section and line number
- [x] Draft specs and done-status specs produce no findings
- [x] Placeholder-shaped lines inside fenced code blocks produce no findings
- [x] Prose mentioning the marker mid-sentence produces no findings
- [x] `spec check` warns per finding but still exits successfully
- [x] `spec accept` refuses a spec with findings and leaves its status unchanged
- [x] `spec apply <id>` refuses a proposed spec with findings; `--force` overrides
- [x] Implicit `spec apply` skips accepted specs with findings, warning rather than blocking the batch
- [x] Help, README, the spec skill, and tests are updated
