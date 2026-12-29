---
acceptance: satisfied
acceptance_agent: freehand
acceptance_at: 2026-12-23T19:57:02Z
covers: [internal/config/config.go, internal/config/list.go, internal/config/list_test.go, internal/config/preset.go, internal/config/verify.go, internal/config/verify_test.go, internal/config/agent.go, internal/cmdconfig/configcmd.go, internal/cmdconfig/agentconfig_test.go, internal/maintenance/pipelines.go, config_lists_test.go, README.md, internal/cmdreport/advise.go, internal/cmdspec/flow.go, internal/maintenance/verify.go, internal/cmdskill/skillownership.go, internal/cmdreport/ps.go, internal/cmdspec/inbox_triage.go, internal/cmdconfig/preset.go, internal/cmdreview/specdiff.go, internal/cmdspec/done.go]
created: 2026-12-23
id: FEAT-123
promoted_from: IDEA-029
status: implemented
title: Block-style YAML lists for all config list keys
type: feature
verified: 5ce04bee46dd0fe4516be633ff961923ff406352
---

# Block-style YAML lists for all config list keys

## Summary

Config list keys should accept block-style lists as well as their existing
flow form. Today a block-style list can look valid but be silently ignored:
for example, `audit:` followed by `- spec drift` can leave audit empty.
`verify:` already has a dedicated parser for block lists and structured
`command:`/`paths:` entries. The interactive dashboard key `tui:` is a
single command string, not a list key (FEAT-124).

Support scalar block-list entries consistently, including inside the
structured `agents:` block. Reject malformed or unsupported list syntax with
an actionable error rather than silently disabling configuration.

## Motivation

Users should not need to know which list keys have dedicated parsers to write
working configuration. Silent omissions are especially consequential for
checks and agent environment settings: a configuration can appear to enable
a check or restrict an environment while doing neither.

## Requirements

- Accept equivalent flow and block forms for every supported config list key,
  in both global and repository configuration.
- Preserve existing per-key merge, replacement, default, empty-list, and
  null semantics; changing list presentation must not change effective values.
- Preserve `verify:` support for both command strings and structured
  `command:`/`paths:` entries. Structured entries remain verify-only.
- Diagnose malformed or unsupported list syntax without applying a partial
  list or silently falling back to an empty configuration.

## Design

Parse block lists at the same configuration boundary as flow lists so all
consumers, including `spec config`, receive the same effective values and
source information. Include command lists, skill lists and targets, statuses,
aliases, lint ignores, flat agent environment keys, and `env` under each
supported `agents:` group. Keep the existing `verify:` structured-entry
behavior, including its `paths:` lists.

For scalar block lists:

- Require each `-` item to be indented beneath its key and sibling items to
  use consistent indentation. Use spaces, not tabs, for indentation.
- Accept plain, single-quoted, and double-quoted strings, including commands
  containing spaces or punctuation. Honor quoting when recognizing comments;
  blank lines and comment-only lines may appear between items.
- Treat `[]` as the explicit empty-list form. Preserve existing handling of
  a missing key, a bare key with no items, and `null`; do not conflate them
  with an explicit empty list.
- Reject empty items, nested lists or mappings outside the existing structured
  `verify:` syntax, inconsistent indentation, unterminated quotes, and other
  malformed or unsupported list entries. Do not interpret mapping-looking
  entries as structured objects outside `verify:`.

Report errors with the config file, line, and key, without exposing secret
values. Commands that load an invalid list must fail with a nonzero status
before using that list; `spec config` must report the error instead of
displaying a misleading effective value. Existing valid flow-form
configurations and their output remain compatible.

## Acceptance Criteria

- [x] For each supported scalar list key, tests show equivalent effective
      values for flow and block forms in global and repository configuration,
      including the existing per-key precedence and merge behavior.
- [x] Block lists work for flat agent environment keys and for `env` in each
      structured agent group; their effective settings and source attribution
      match equivalent flow lists.
- [x] `spec audit` receives and runs a block-configured `audit:` command;
      `spec config` displays the effective list for valid block configuration.
- [x] Existing scalar and structured `verify:` forms, including structured
      `paths:`, continue to work; structured entries under other list keys
      fail with a diagnostic.
- [x] Tests cover quoted strings, embedded punctuation and comment markers,
      inline comments, blank and comment-only lines, indentation, `[]`, bare
      keys, and `null`, preserving each key’s existing empty and reset behavior.
- [x] Malformed entries and indentation produce a file-, line-, and key-specific
      error, cause a nonzero exit before the list is used, and do not expose
      secret values or silently apply a partial list.
- [x] Existing valid flow-form configuration remains compatible, and config
      help or documentation illustrates block lists and their supported limits.
