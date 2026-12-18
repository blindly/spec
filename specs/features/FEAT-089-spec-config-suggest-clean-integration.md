---
covers: [internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/cmdconfig/suggest_test.go, suggest_test.go, internal/cmddoc/help.go, README.md, specs/project/PROJ-001-spec.md, specs/features/FEAT-051-spec-config-suggest-repo-detected-config-entries.md, specs/features/FEAT-088-spec-clean-run-the-clean-command-list.md]
created: 2026-12-09
depends_on: FEAT-088
id: FEAT-089
promoted_from: IDEA-017
status: implemented
title: spec config suggest clean integration
type: feature
verified: 1a86176b0592f9cc3f248bf6872c3b666ac8f100
---

# spec config suggest clean integration

## Summary

Extend `spec config suggest` to discover existing repository cleanup
entrypoints and propose them for `spec clean`. This is a follow-up to
FEAT-088 and depends on its `clean:` configuration and execution semantics.

A suggestion must be backed by explicit repository evidence. It must not
invent cleanup commands or infer deletion targets such as `node_modules`
or `__pycache__` from the detected stack. An existing entrypoint is not
necessarily safe: users must review what it does before applying or running it.

## Motivation

Repositories often already expose cleanup through a package script or
Makefile target, but users must find and transcribe that entrypoint into
spec configuration. Evidence-backed suggestions make the existing cleanup
path discoverable without giving spec its own deletion policy or running
cleanup as a side effect.

## Requirements

Addresses: REQ-020 (repository inspection and config suggestions) and
REQ-029 (explicitly configured and invoked cleanup).

- Suggest only supported, explicitly evidenced cleanup entrypoints.
- Preserve FEAT-088’s configuration precedence and explicit-invocation
  boundary: suggesting or applying configuration never runs cleanup.
  REQ-029’s boundary concerns configured cleanup; documented lifecycle
  retirement of deterministic spec-owned transient artifacts is orthogonal
  and does not affect this feature.
- Treat evidence as proof that an entrypoint exists, not proof that its
  behavior is safe.
- Update REQ-020’s examples to name `clean` explicitly; do not change
  REQ-029’s configured-cleanup safety requirements.

## Design

### Detection and evidence

Use deterministic detection for `clean` even when a configured agent supplies
other suggestions. Do not accept agent-produced `clean` values: an agent’s
citation alone cannot establish that an arbitrary command is supported by
repository evidence. Preserve the existing agent-first and fallback behavior
for other keys.

Inspect repository-root files only:

- A valid root `package.json` with a string-valued `scripts.clean` entry
  supports the corresponding package-manager `run clean` command. Select the
  package manager using the existing package-manager detection rules.
- A root Makefile with an explicit `clean` target supports `make clean`.
  Do not infer a target from a filename, comment, or recipe alone.

Cite the source file and script or target in the suggestion output. If both
entrypoints exist, propose both in a stable order, package script first, as
separate entries in the `clean:` list. Do not copy script bodies or Makefile
recipes into configuration, infer cleanup commands from stack signals, or
execute entrypoints while inspecting them. Missing, unreadable, or malformed
evidence produces no suggestion from that source.

### Review and apply

Show `clean` in the existing suggestion and already-configured output. Respect
effective configuration, including a repo-level `clean: []` that disables
inherited cleanup: do not suggest over or overwrite a configured key. Apply
only an unset key using the existing append-only, idempotent flow and FEAT-088’s
list format, with explicit `--apply --include-risky` approval (FEAT-090).

FEAT-090 classifies cleanup as destructive and requires `--include-risky`
alongside `--apply`; default bulk apply skips it and preserves the candidate
for later opt-in. Do not add an interactive confirmation prompt. Whenever a `clean` suggestion is shown or applied, warn that the
entrypoint may delete files, that its behavior must be reviewed, and that
applying config does not run it. Running `spec clean` remains the separate,
explicit invocation.

The existing suggestion cache may support review and apply, but cached
`clean` candidates must be revalidated against current repository evidence
before display or application. Drop a candidate whose evidence no longer
supports it; never apply an unvalidated cached or agent-provided `clean`
command. Preserve existing cache behavior for other keys.

### Documentation

Update config-suggest help and the README to describe supported evidence,
the review warning, and the distinction between applying configuration and
running cleanup. Keep FEAT-088’s `spec clean` execution semantics unchanged.

## Acceptance Criteria

- [x] A root package manifest with a string `scripts.clean` produces the
  appropriate package-manager `run clean` list entry with evidence; a root
  Makefile with an explicit `clean` target produces `make clean` with evidence.
  When both exist, both appear in the specified stable order.
- [x] Missing, malformed, or unsupported evidence, including stack detection
  alone, produces no `clean` suggestion and no inferred deletion targets.
- [x] With or without a configured agent, `clean` suggestions come only from
  deterministic detection; unsupported or invented agent commands are neither
  displayed as `clean` suggestions nor applied. Other suggestion behavior is
  unchanged.
- [x] Existing effective `clean` configuration, including a repo `clean: []`,
  is not overwritten. Explicitly opting in to an unset suggestion writes a valid list,
  preserves other configuration, and is idempotent.
- [x] Cached candidates are revalidated before display or apply; removing or
  changing their supporting evidence prevents stale candidates from being
  applied.
- [x] Suggesting and applying never execute cleanup. Output warns users to
  review the entrypoint and says applying configuration does not run it.
- [x] Help and README describe the supported discovery and safety boundary;
  REQ-020 names `clean`, and REQ-029 and FEAT-088 execution semantics remain
  intact.
- [x] Focused tests cover positive and negative evidence, agent output,
  configured and disabled keys, stale cache, warnings, and the absence of
  cleanup execution during suggest and apply.
