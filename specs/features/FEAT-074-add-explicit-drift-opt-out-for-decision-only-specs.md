---
created: 2026-12-06
id: FEAT-074
promoted_from: IDEA-003
status: draft
title: Add explicit drift opt-out for decision-only specs
type: feature
---

# Add explicit drift opt-out for decision-only specs

## Summary

Allow authors to declare explicitly that a spec has no meaningful file coverage. Use the frontmatter marker `drift: false` to suppress the missing-coverage warning for that spec. Omitting `covers:` without the marker continues to produce the warning.

The marker is available to any spec type, including decision-only ADRs and broad project specs. It does not expand the set of specs checked for drift.

## Motivation

Some ADRs record decisions without code to track, and some project specs are too broad for a useful file-coverage list. Repeated missing-coverage warnings for these specs make it harder to notice specs that genuinely need coverage.

An explicit opt-out distinguishes an intentional absence of coverage from an omission, without encouraging authors to invent misleading paths.

## Requirements

Addresses: REQ-002, REQ-014

## Design

- Use `drift: false` in frontmatter as the opt-out. Do not introduce `covers: none`: `covers` remains a list of file paths and patterns.
- The marker means that file-based drift detection is not applicable to the spec. It is available regardless of spec type, but only affects specs that would otherwise be included in drift detection.
- A spec with `drift: false` and no covered paths is excluded from the missing-coverage report wherever that report is surfaced. It cannot produce file-based stale warnings. Other drift behavior and reporting remain unchanged.
- An omitted or empty `covers:` without the marker still means coverage is missing and is reported as before.
- Validation rejects `drift: false` alongside any `covers` path or pattern, with a diagnostic identifying the spec and the conflict. The author must either remove the marker or remove the coverage entries; the tool must not silently choose one.
- If `drift` is present, validation accepts only the boolean `false`; other values are invalid. Omission retains the existing default behavior.
- Coverage inference and automatic post-apply coverage recording must not add paths to an opted-out spec. To begin tracking files, the author removes the marker and adds or infers coverage.
- Document the marker in drift and coverage guidance, including its effect, the validation conflict, and examples of suitable use. It is for specs with no meaningful file coverage, not a way to silence a stale warning for a spec that does describe code.

## Acceptance Criteria

- [ ] A system spec with `drift: false` and no covered paths is absent from the missing-coverage report and produces no file-based stale warning.
- [ ] Both a decision-only ADR and a broad project spec can use the marker; using it on another spec type does not change which specs are eligible for drift detection.
- [ ] An eligible spec with `covers:` omitted or empty and no marker is still reported as missing coverage.
- [ ] A normally covered spec without the marker continues to be checked and reported for drift under the existing rules.
- [ ] `spec validate` rejects the marker combined with a coverage path or pattern, and rejects unsupported `drift` values; its diagnostics identify the affected spec and problem.
- [ ] Coverage inference and post-apply recording leave an opted-out spec without coverage paths. Removing the marker permits coverage to be added or inferred normally.
- [ ] Documentation explains when to use the opt-out and how to return to file-based tracking.
