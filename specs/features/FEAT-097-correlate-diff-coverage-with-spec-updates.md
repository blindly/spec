---
covers: [internal/cmdreview/specdiff.go, internal/cmdreview/specdiff_test.go, specdiff_test.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, skills/spec_test.go, specs/features/FEAT-096-spec-aware-diff-readiness-report.md]
created: 2026-12-10
depends_on: FEAT-096
id: FEAT-097
status: implemented
title: correlate diff coverage with spec updates
type: feature
verified: 5e92335627e517fe51684ff4dd0eac41589142e3
---

# correlate diff coverage with spec updates

## Summary

Extend `spec diff` to connect explicit governing coverage with spec updates in
the selected diff. For each changed behavior file, report which of its covering
project or feature specs also changed. Show when a covered file has no updated
covering spec in both human and JSON output.

The correlation is advisory. It neither determines whether a spec update is
substantively adequate nor changes the enforcement performed by `spec commit`.

## Motivation

FEAT-096 reports whether *any* project or feature spec changed. For example, a
diff may change `foo.go`, covered only by FEAT-010, and also change unrelated
FEAT-096. The existing presence signal is true even though FEAT-010 did not
change. Comparing the coverage and update sections manually is especially
awkward when files have shared coverage.

The more precise orientation question is: for each covered behavior file, did
at least one spec that explicitly covers it participate in the same diff?
Coverage may be stale, and not every behavior change requires a spec update, so
the answer remains a heuristic rather than a verdict.

## Requirements

Addresses: REQ-014

### Correlation

- For each behavior-surface file in a `spec diff` report, compute the
  intersection of its governing `covering_specs` and the resolved project or
  feature spec IDs in `spec_updates` for the same selected diff.
- Use FEAT-096's existing classification, selected-diff, spec-resolution and
  coverage semantics. In particular, use current repository coverage metadata
  for every source mode; do not reconstruct coverage at a base ref.
- A changed spec counts only when its changed `specs/` path resolves to a
  project or feature spec ID matching a covering ID. Malformed or
  unresolvable Markdown remains visible as a spec update but cannot satisfy
  correlation. Task spec updates never satisfy governing correlation.
- A resolved covering spec counts whether its participation is an addition,
  edit, or rename while the spec still contributes current coverage metadata.
  A deletion normally removes that spec from current coverage metadata, so it
  cannot create governing correlation once the deletion is visible in the
  metadata source; it remains a spec update for the legacy presence signal.
  This signal does not judge whether a change is a valid or sufficient update.
- Return all matching IDs once, in deterministic sorted order.
- A file with no governing coverage remains uncovered, including when it has
  task-only execution coverage. An empty correlation must not reclassify or
  conceal that status.

### Output and compatibility

- Preserve all existing FEAT-096 JSON fields and the meanings of its readiness
  booleans. In particular, `project_or_feature_spec_updated` remains the
  presence signal for any resolved changed project or feature spec, including
  an unrelated one.
- Add the following fields to each JSON file entry:
  - `updated_covering_specs`: a sorted array of matching governing IDs; use
    `[]`, not `null`, when there are none.
  - `governing_spec_updated`: `true` exactly when that array is non-empty.
- For non-behavior entries, emit an empty array and `false`; these values do
  not classify the entries as uncovered behavior.
- Add these integer fields to JSON `readiness`:
  - `covered_behavior_files`: number of behavior files with at least one
    governing covering spec.
  - `covered_behavior_files_with_updated_covering_spec`: number of those
    files with a non-empty `updated_covering_specs` array.
- Count files, not spec matches. Both counts are zero when there are no
  covered behavior files; do not represent the zero denominator as a
  percentage.
- Detailed human output must visibly distinguish covered behavior files with and
  without an updated covering spec and remain readable when a file has
  multiple covering specs. The presentation composes with shared-coverage
  compaction (TASK-022): when a long coverage list collapses, correlation
  annotations remain visible after the compacted summary; long updated-ID
  annotations collapse to a count at the same threshold. It must also show
  the aggregate count or fraction and retain
  the advisory message identifying `spec commit` as the enforcement point.
  The layout may use concise annotations or sections; if absence of an
  annotation conveys the negative case, explain that convention in output.
- Short output (FEAT-120) reuses the same correlation but lists all governing
  IDs and their updated subset inline (or `updated: none`), without the
  detailed summary's compaction. The short footer uses the original presence
  signal, not the aggregate correlation count.
- Findings do not add a gate, alter exit status, or mutate repository state.
  Existing operational errors retain their normal behavior.

### Guidance

- Documentation and the bundled spec skill must explain that an unrelated
  spec update can satisfy the legacy presence signal without correlating to a
  particular file, and that correlation is advisory.
- Update FEAT-096 in the same implementation so its description of the base
  `spec diff` report remains accurate.

## Design

After the existing classification pass, collect the resolved IDs of changed
project and feature specs from `SpecUpdates`. Include only current-side entries
with valid status metadata and consistent ID/type/directory metadata; deleted
or malformed sides cannot create correlation. For each behavior file, intersect
that set with its `CoveringSpecs`; deduplicate and sort the result. Compute the
two readiness counts from the resulting per-file data.

This second pass makes the result independent of the order in which changed
paths were classified. The legacy presence boolean remains independent of
per-file correlation. Existing coverage exclusions and task execution coverage
continue to apply as defined by FEAT-096.

The report describes participation in the selected diff, not the historical
coverage at that diff's base or the substantive correctness of a spec change.
Do not infer coverage beyond explicit `covers:` metadata.

## Acceptance Criteria

- [x] A behavior file covered by one project or feature spec reports that ID
      in `updated_covering_specs` and `governing_spec_updated: true` when the
      spec changes in the selected diff.
- [x] A covered file whose covering specs do not change has an empty array and
      `governing_spec_updated: false`.
- [x] A file covered by multiple specs reports every changed covering ID once
      in deterministic order, excluding unchanged covering IDs.
- [x] An unrelated project or feature spec update still satisfies the legacy
      presence boolean but does not satisfy correlation for files it does not
      cover.
- [x] Malformed or unresolvable spec updates — including missing status or
      type/directory mismatch — remain visible but never satisfy correlation.
      Task spec changes never satisfy governing correlation, including for
      files they cover.
- [x] Additions, edits, and renames of resolvable covering specs participate
      in correlation while they still contribute current coverage metadata.
      A deletion that removes that coverage does not create correlation,
      while remaining visible as a spec update.
- [x] Uncovered and task-only files retain their existing uncovered status;
      their correlation array is empty and boolean is false.
- [x] Human output distinguishes both correlation outcomes for covered files,
      remains readable with multiple covering specs, composes with
      shared-coverage compaction, and reports the aggregate with an advisory
      explanation.
- [x] JSON adds the specified per-file and readiness fields with stable names
      and types, including empty arrays and zero counts, without removing or
      redefining FEAT-096 fields.
- [x] Findings do not change exit status or mutate repository state.
- [x] Regression tests cover single and multiple covering specs, unrelated
      updates, malformed specs, task-only coverage, uncovered files, all
      specified change kinds, zero counts, JSON compatibility, human output,
      and staged and base diff selections using current coverage metadata.
- [x] FEAT-096, documentation and bundled skill guidance are updated in the
      same implementation to explain the correlation and its advisory nature.
