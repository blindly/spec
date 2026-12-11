---
created: 2026-12-11
id: ADR-006
status: accepted
title: Machine-readable JSON output contract for read commands
type: adr
---

# Machine-readable JSON output contract for read commands

## Context

Agents and shell scripts increasingly need repository state from read-only
commands (`status`, `inbox`, `ls`, `drift`, `roadmap`, and now `graph`).
Today they must scrape aligned, human-formatted tables whose columns and
wording are tuned for people and may change for readability. That makes
automation brittle and pushes agents toward fragile parsing.

JSON output is already appearing organically. `spec diff --json` (FEAT-096)
and `spec graph --format json` (FEAT-099) each define their own shape. There
is no shared statement of what a machine-readable contract guarantees:
field naming, ordering, how warnings and errors surface, how empty results
look, path form, or what counts as a breaking change. Without that, every
command invents its own conventions and "stable" means something different
each time.

`spec export` emits full metadata, but it is a bulk dump, not the filtered
per-command views automation actually queries. We need per-command `--json`
without turning each into a second, unversioned API.

Alternatives considered:

- **Reuse `spec export` for everything.** One schema is simple, but it is a
  full snapshot, not the scoped results of a specific query, and it grows
  unrelated fields. Automation wants "what `spec inbox` shows" in JSON, not
  the whole repository.
- **Stable text output (fixed columns).** Locking human output into a parse
  format wedges readability; people and scripts have different needs.
- **Per-command versioned schemas from day one.** Real versioning overhead
  for a young CLI; additive stability is enough while the tool is pre-2.0.
- **Emit JSON always.** Human-readable output stays the default; JSON is
  opt-in per invocation.

## Decision

Read-only commands expose an opt-in machine-readable form, and that form
follows one shared contract:

- **Flag:** `--json` (an alias for `--format json` where a command already
  has a format selector, such as `graph`). Human output remains the default.
- **Shape:** each successful invocation emits exactly one JSON value — an
  object, including for an empty result. Array-valued fields are always
  arrays (never `null`), so consumers can iterate unconditionally.
- **Naming:** `snake_case` keys. Field names and their meanings are the
  contract.
- **Ordering:** arrays and IDs are deterministically ordered (by id, path,
  or the command's documented sort) so output is diffable and testable.
- **Paths:** repository-relative and slash-separated (`a/b/c.go`), matching
  `covers:` and git output. Absolute paths are never emitted.
- **Provenance of the request:** echo the effective selection in the output
  where the command has filters or modes (e.g. `source`, `base`, `all`,
  filters), so a result is self-describing.
- **Failures:** diagnostics go to stderr and the process exits nonzero; a
  failed invocation does not emit a partial JSON success object on stdout.
  Warnings that accompany a successful result may live on stderr so stdout
  stays valid JSON.
- **Compatibility:** schemas are additive. Once shipped, existing field
  names and meanings do not change and fields are not removed within the
  current major line; new fields may appear. A consumer must ignore unknown
  fields. This is the "stable" guarantee `--json` makes.
- **Scope:** this applies to read-only, query-style commands. Mutating
  commands and agent commands are out of scope unless a separate decision
  brings them in.

## Consequences

- Scripts and agents can rely on one predictable contract across commands
  instead of scraping tables or learning a new shape per command.
- `spec diff --json` and `spec graph --format json` are retrofitted onto a
  shared decision rather than each being a one-off; future `--json` flags
  have a checklist to follow.
- Additive-only compatibility is cheap now but constrains later
  cleanups: removing or renaming a JSON field requires a breaking-change
  decision rather than a quiet refactor.
- Keeping human output and JSON separate means two rendering paths per
  command and tests for each, but neither audience is compromised.
- We deliberately defer formal schema versioning. If consumers need to pin
  a shape later, the additive rule gives room to add an explicit version
  field without breaking existing readers.
