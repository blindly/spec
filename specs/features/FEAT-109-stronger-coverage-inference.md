---
covers: [internal/git/drift.go, internal/cmdreview/driftcmd.go, internal/cmdreview/drift_json.go, apply_drift_test.go, drift_docs_test.go, internal/cmdreview/drift_test.go, internal/cmdspec/apply_drift_test.go, internal/cmdweb/drift_test.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, specs/project/PROJ-001-spec.md]
created: 2026-12-12
id: FEAT-109
promoted_from: IDEA-011
status: implemented
title: Stronger coverage inference
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Stronger coverage inference

## Summary

Drift detection hinges on `covers:`, but an incomplete list is easy to miss and
git-history inference can suggest files a spec never really covered. Coverage
inference now ranks candidates by **evidence**, and every drift entry says
**why** a file is associated with the spec — explicit `covers:` versus a
weaker inferred association — so a warning can be judged instead of trusted
blindly.

## Motivation

Today `spec covers --infer` adds every code file that happened to share a
commit with the spec, and `spec drift` reports files with no indication of
whether the spec explicitly claims them. Authors cannot tell a real signal
from churn, and a single shared commit can pull unrelated files into
coverage.

Evidence-based candidates make the suggestion honest: a file that regularly
travels with a spec across several commits is a stronger candidate than one
that appeared once. And explaining provenance in drift output lets a
maintainer decide whether to verify, update, or leave the spec alone. Nothing
here should change current behavior unexpectedly: explicit `covers:` still
govern drift exactly as before, and inferred associations are advisory, never
written automatically.

## Requirements

Addresses: REQ-037

## Design

### Candidate evidence

`inferCovers` becomes evidence-weighted. For each spec it walks the commits
that touched the spec (newest first for recency), and for each code file that
still exists, excludes shared plumbing and computes:

- `co_changes` — how many of the spec's commits also touched the file.
- `newest` — index of the most recent such commit (0 = newest) for recency,
  compared with `specNewest`, the index of the newest commit that touched the
  spec.

Confidence tiers:

- **strong** — `co_changes >= 2`: the file repeatedly travels with the spec.
- **moderate** — `co_changes == 1` in the newest spec-touching commit: the
  usual "spec and its code landed together" case.
- **weak** — `co_changes == 1` in an older spec-touching commit.

Ordering is strong → moderate → weak, then by `co_changes` descending, then
newest first, then path for stability. Only files that exist and pass
`isCodeFile`/not-shared are candidates, so the candidate set is unchanged;
only ordering and labeling improve.

Whole-repo `spec covers --infer` (no explicit ids) auto-writes only **strong**
candidates and prints moderate and weak ones as `suggested (not written)`
lines the author can confirm — the conservative bulk path. A single co-change
can come from ordinary `git add -A` churn, so writing it automatically would
launder a weak guess into a permanent claim. Explicitly naming an id
(`spec covers --infer <id>`) writes every candidate for that id, since naming
it is the confirmation. Every infer line shows the tier and `co_changes`.

### Drift provenance

Drift entries record, per changed file, whether it is **explicit** (`coveredBy`
the spec's `covers:`) and, for explicitness, the count of covering `covers:`
entries. Because drift only ever watches explicit `covers:` today, this
feature adds a **secondary, advisory** view: it lists inferred-but-uncovered
files whose evidence is **strong** and that changed, labeled `inferred`, so a
gap in a hand-maintained spec becomes visible without changing what counts as
drift. Crucially, this also applies when none of the spec's explicit files
changed: such a spec is **not stale**, but it is reported as a `coverage_gap`
(human output and a separate JSON array) because a spec that under-covers is
exactly where the signal is most useful. Low-confidence inferred changes stay
out of both lists.

Human output prefixes each file with `explicit`/`inferred`, e.g.
`app.go changed (explicit)`. The JSON drift contract gains, per spec, a
`files` array (unchanged: still the explicit changed files that define
staleness) plus `explicit_files` and `inferred_files` arrays, and a top-level
`coverage_gaps` array for inferred-only specs; this is additive per ADR-006 —
existing consumers keep working. An `inferred_files` entry is present only
under strong evidence, so it never invents noise.

### Compatibility

- `covers:` semantics, drift staleness, `verified:` stamping, and shared-file
  rules are unchanged; explicit coverage drives staleness exactly as before.
- Inference never writes `covers:` for ids the user did not name unless the
  candidates are strong; moderate and weak stay suggestions.
- Existing tests that assert `inferCovers` returns `thing.go` (one commit)
  are updated to reflect that a single co-change is now `weak`, not
  auto-written for the whole-repo `--infer` sweep; explicit-id behavior is
  preserved.

### Non-goals

No source anchors/annotations in code, no new persistent cache, no automatic
adoption of inferred coverage. No confidence scoring stored in frontmatter.

## Acceptance Criteria

- [x] `inferCovers` ranks candidates by co-change evidence with strong (≥2),
      moderate (single newest spec-touching commit), and weak (older single
      co-change) tiers and deterministic ordering.
- [x] Whole-repo `spec covers --infer` auto-writes strong candidates only and
      reports moderate and weak ones as suggestions; explicitly named ids
      write that spec's full inference.
- [x] `spec drift` marks each changed file explicit vs inferred, surfaces
      strong inferred-but-uncovered changes separately (even when not stale),
      and keeps explicit coverage as the sole staleness driver.
- [x] `spec drift --json` adds `explicit_files` and `inferred_files` without
      changing `files`, plus a `coverage_gaps` array, per ADR-006 additive
      compatibility.
- [x] Low-confidence inferred changes remain visible as suggestions, never
      silently dropped or auto-adopted.
- [x] Help, README, and the managed `spec` skill explain tiers, provenance,
      and that inference never replaces explicit coverage.
