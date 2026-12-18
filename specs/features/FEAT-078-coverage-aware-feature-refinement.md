---
covers: [internal/agent/prompt.go, internal/agent/catalog.go, internal/agent/output.go, internal/agent/run.go, internal/repo/agent.go, internal/cmdspec/refine.go, internal/cmdspec/apply.go, internal/repo/templates.go, skills/payload.go, internal/cmdspec/refine_idea_test.go, refine_idea_test.go, internal/cmdspec/spec_test.go, internal/cmdreview/driftcmd.go, internal/cmddoc/help.go, README.md, internal/cmdspec/refine_coverage.go, internal/cmdspec/refine_coverage_test.go]
created: 2026-12-07
id: FEAT-078
status: implemented
title: coverage-aware feature refinement
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# coverage-aware feature refinement

## Summary

Make feature refinement coverage-aware so a draft or accepted feature can
satisfy the pre-apply `spec-ready` gate without hand-editing frontmatter.
The refinement agent may propose the expected implementation surface; spec
validates and union-merges that proposal into `covers:` while preserving
all existing entries. Refinement remains responsible for the markdown body,
but frontmatter is no longer structurally impossible to improve.

## Motivation

`spec refine` currently instructs the agent to output only a markdown body
and then writes that body with the spec's existing unchanged metadata. As a
result, refinement cannot add `covers:` even when the agent understands the
intended implementation surface. New feature templates also lack coverage
guidance. The `spec-ready` pre-apply gate now requires feature coverage,
so a well-refined feature can still be blocked for metadata that the
refinement workflow had no channel to produce.

This is a workflow mismatch, not merely an agent omission. Users should not
need to know that they must manually repair frontmatter after refinement.
Coverage before implementation is useful because it communicates the
expected implementation surface and gives apply/drift an initial scope. It
is not a promise that implementation can never touch additional files:
apply already union-merges actual changed files into coverage.

## Requirements

Addresses: REQ-012

- Extend the feature-refinement agent contract so it can propose expected
  coverage in a machine-parseable form separate from the markdown body.
- Merge proposed coverage into feature frontmatter as a union with existing
  `covers:` entries. Never remove or reorder existing entries during
  refinement.
- Normalize and validate proposed entries as repository-relative paths.
  Reject absolute paths, parent traversal, empty entries, duplicates, and
  control characters. Do not require every path to exist, because tests or
  new implementation files may not exist yet.
- Give the agent enough repository context to make plausible coverage
  proposals without dumping the entire tree into the prompt.
- Keep body refinement behavior unchanged when no usable coverage proposal
  is returned: write the improved body when valid, but warn that coverage
  is still missing for a feature that has none.
- Do not use coverage proposals to silence drift. Refinement must not
  remove coverage, broaden it merely because drift was reported, or treat
  coverage as a recent-change log.
- Apply the behavior to features in configured pre-implementation statuses.
  Implemented features remain living documentation; any coverage changes there should
  continue to be deliberate user/apply updates rather than routine
  refinement side effects.
- Update the feature template or creation guidance so authors know that
  features need an expected implementation surface before apply.
- Update FEAT-012's living coverage description and FEAT-009/type-related
  refinement documentation if their behavior or rationale changes.

## Design

### Agent output contract

Keep the existing body-only output, then permit one final machine line
after the body and any `SPEC-TYPE-SUGGESTION:` line:

```text
SPEC-COVERS: agent.go, commands.go, spec_test.go
```

The line is optional in the wire format so older agents or refactors that
cannot infer coverage do not corrupt the spec. When present, spec strips it
from the body before writing. The comma-separated form is chosen for
consistency with the existing final-line type-suggestion protocol and
because config-free simple parsing is preferable to embedding YAML inside
agent prose. Paths containing commas are out of scope for this protocol.

The prompt should explain that coverage means the expected implementation
surface: implementation files, direct tests, docs/help, and templates that
the feature is likely to change. It should not include speculative broad
entries such as the whole repository root. It may include files that do not
exist yet when those files are clearly part of the design.

### Repository context

Current refinement context emphasizes specs, facts, requirements, and the
README. Add a small deterministic implementation-oriented inventory for
feature refinement, for example representative top-level source files,
test files, embedded skill files, and relevant docs, capped to a bounded
number of entries. This is not intended to enumerate every file; it gives
the agent concrete path spellings and reduces hallucinated paths.

### Parsing and merge semantics

Implement a small parser along the lines of the existing type-suggestion
parser:

1. detect and remove one final `SPEC-COVERS:` line;
2. split entries on commas and trim whitespace;
3. normalize slashes and leading `./`;
4. reject absolute paths, empty entries, `..` traversal, control
   characters, and duplicates after normalization;
5. union validated entries into existing `covers` metadata, preserving all
   existing entries in their current order and appending new entries in
   agent-proposed order.

Malformed entries do not block body refinement. Spec warns and ignores the
coverage proposal rather than risking corrupt frontmatter. If no valid
coverage exists after refinement of a feature with no prior coverage,
print guidance that `spec-ready` will still block apply until `covers:` is
added.

### Scope by status

Coverage refinement applies to live features in active statuses before
`implemented` in the configured lifecycle order. If `implemented` isn't
listed, all configured active statuses qualify. Archived, deprecated,
rejected, and configured done statuses don't qualify.

For `implemented` features, refinement ignores coverage proposals and does
not change `covers:`. Implemented coverage is living evidence about the
system and is already maintained by apply and deliberate edits. This
avoids routine refinement silently expanding coverage after drift.

### Template and guidance

The built-in feature template cannot simply include an empty `covers:`
field in frontmatter because empty coverage still fails the pre-apply gate
and would be easy to overlook. Instead, creation guidance and the refine
prompt must tell users and agents that a feature needs coverage before
apply. `spec new feature` output or the template body may include a short
guidance comment outside frontmatter if the template system supports it
without validation noise.

### Interaction with apply coverage tracking

Pre-implementation coverage is an estimate. Apply continues to union-merge
actual changed files when implementation succeeds. Thus implementation may
exceed the estimate, but refinement and apply both converge on additive
coverage. Neither path removes entries automatically.

## Acceptance Criteria

- [x] Feature refinement accepts a final machine-readable coverage proposal
  without leaving that line in the markdown body.
- [x] Valid proposed entries are union-merged into `covers:` with existing
  entries preserved in order and duplicates suppressed after normalization.
- [x] Absolute paths, parent traversal, empty entries, control characters,
  and malformed proposals are rejected with a warning while valid body
  refinement still succeeds.
- [x] A pre-implementation feature with no prior coverage records a
  plausible agent-proposed implementation surface; if the agent omits or
  cannot produce one, refinement warns that the pre-apply gate will still
  block apply.
- [x] Refinement of an implemented feature ignores coverage proposals and
  leaves `covers:` unchanged.
- [x] Repository context includes a bounded implementation-file inventory
  sufficient for agents to use real path spellings without relying only on
  speculation.
- [x] Existing type-suggestion parsing, body rewriting, frontmatter
  preservation, and non-feature refinement behavior remain unchanged.
- [x] Tests cover parse success, malformed input, path normalization,
  union semantics, missing proposals, implemented-feature immutability,
  and full `spec refine` behavior with a fake agent.
- [x] Feature creation guidance, user docs/help, FEAT-012, and any
  refinement-related living specs are updated in the same change.

## Deferred / known edges

- Coverage proposals for tasks, ADRs, projects, or inbox ideas.
- AI-free deterministic inference of intended coverage before implementation.
- Reordering, pruning, or semantic validation of coverage entries.
- Requiring every proposed file to exist before implementation.
- Applying the same machine-line protocol to initial `spec draft` output;
  this may be a natural follow-up but is not required to fix the refinement
  channel itself.
