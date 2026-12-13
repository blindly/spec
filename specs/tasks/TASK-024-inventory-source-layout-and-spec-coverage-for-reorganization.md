---
created: 2026-12-13
id: TASK-024
kind: investigation
status: draft
title: Inventory source layout and spec coverage for reorganization
type: task
depends_on: []
---

# Inventory source layout and spec coverage for reorganization

## Problem

The Go source is a large flat `package main` at the repository root with a
mixed-family `commands.go` god file, and dozens of living specs name root
files in their `covers:`. FEAT-111 proposes reorganizing this into cohesive
`internal/` packages, but its own design requires an agreed package map,
dependency direction, coverage inventory, and phase order *before* any code
moves. None of that exists yet, so implementation cannot responsibly start.
This task produces that groundwork so FEAT-111 can be executed in safe,
verifiable phases instead of one risky mechanical move.

## Plan

1. Inventory the current tree: package `main` files, line counts, largest
   and most entangled files, and embedded assets.
2. Map import/dependency relationships between candidate clusters and flag
   potential import cycles that constrain a package split.
3. Inventory spec coverage: every spec's `covers:` entries that point at
   root files, and which files each of those specs actually describes.
4. Draft a target package map (which files move where, boundaries, what
   stays in the root entry point) and a phase order that keeps each phase
   small, compiling, and independently verifiable.
5. Identify shared test helpers, build/test references, and embedded-asset
   lookups that must travel with moved code.
6. Record open questions and risks (e.g. cycles, coverage ambiguity for
   split files) and summarize findings on FEAT-111.

Findings are a snapshot; FEAT-111 must re-check the tree at execution time
rather than treat this inventory as fixed.

## Spec Impact

No behavior change; spec-neutral for shipped functionality. The output
informs **FEAT-111** (organize Go source into cohesive packages): this task
does not move code, but it may refine FEAT-111's design and preamble the
coverage/phase plan its acceptance criteria require. No PROJ or feature spec
is created or updated by this investigation itself.

## Acceptance Criteria

- [ ] The current file inventory and dependency map are recorded, including
      identified import-cycle risks.
- [ ] A coverage inventory maps root-file `covers:` entries to the code each
      spec actually describes, with ambiguous split-file cases called out.
- [ ] A proposed package map and phase order are written, with each phase
      scoped to compile and verify independently.
- [ ] Shared test helpers, build/test references, and embedded assets that
      must move with code are identified.
- [ ] Findings and open questions are summarized on FEAT-111.
- [ ] `spec validate` passes.

## Outcome

TODO: record what changed when the task is done.
