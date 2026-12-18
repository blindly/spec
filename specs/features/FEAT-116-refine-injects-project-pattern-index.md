---
covers: [internal/cmdspec/refine.go, internal/cli/exitcode.go, internal/cmdreview/review.go, internal/cmdspec/spec_test.go]
created: 2026-12-14
id: FEAT-116
status: implemented
title: refine injects project pattern index
type: feature
---

# refine injects project pattern index

## Summary

`spec refine` asks the design agent to improve a spec's body, but today it
gives the agent no awareness of the repo's `.spec/patterns/` library —
`spec review` already injects the pattern index into its prompt
(review.go) so findings can cite pattern conventions, yet refinement
rewrites specs blind to the same conventions. The pattern index is now
read once and appended to the refine prompt context, with instructions to
reference relevant patterns in the spec rather than silently contradict
them.

## Motivation

Patterns are pull-based: an agent only consults them when something puts
`.spec/patterns/README.md` in front of it. A repo that records an
"accrual decoupled from consumers" pattern (measurement tables must not
write behind a consumer flag) gains nothing at refine time: a spec can be
polished by the agent while still implying an implementation the repo's
own patterns forbid. `spec review` established that the index injection is
cheap and safe — same shape applied to refinement closes the other half
of the loop.

## Requirements

Addresses: REQ-027

- Requirement (a): when `.spec/patterns/README.md` exists, `spec refine`
  includes its contents in the agent prompt as a clearly labeled pattern
  index section.
- Requirement (b): the section instructs the agent to read pattern files
  relevant to the spec's domain and to align the spec with them (cite the
  pattern in requirements/design, or flag a conflict) — mirroring the
  review prompt's "check against it" instruction, adapted for spec
  rewriting rather than diff review.
- Requirement (c): when the index file is absent, the prompt is unchanged
  — no empty section, no error.
- Requirement (d): the index-reading logic is shared with `spec review`
  rather than duplicated.

## Design

Extract review.go's inline `os.ReadFile` of
`.spec/patterns/README.md` into a small shared helper that returns the
formatted `## Project pattern index` section (or an empty string when the
file is missing). `refine()` appends that section to the existing `repo`
context argument already passed to `RefinePromptFmt`, so no format-string
contract changes. Idea refinement (`refineIdea`) is out of scope: untyped
ideas are unformed by design; patterns attach once an idea becomes a
typed spec.

## Acceptance Criteria

- [x] `spec refine` on a repo with `.spec/patterns/README.md` produces an
  agent prompt containing the index contents
- [x] `spec refine` on a repo without the file produces a prompt without
  a pattern section
- [x] `spec review` output is unchanged (shared helper, same text)
- [x] New tests cover the with-index and without-index refine prompt paths
- [x] `spec validate` and `go test ./...` pass
