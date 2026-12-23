---
created: 2026-12-23
id: FEAT-123
promoted_from: IDEA-029
status: draft
title: Block-style YAML lists for all config list keys
type: feature
---

# Block-style YAML lists for all config list keys

## Summary

Most config list keys currently require flow form (`[a, b]`). A block-style list can look valid but be silently ignored—for example, `audit:` followed by `- spec drift` leaves audit empty. `verify:` is an exception: its dedicated parser scans continuation lines and also supports structured `command:`/`paths:` entries.

The goal is to make ordinary block-style lists work consistently across config list keys, including command lists, skills, statuses, and agent environment settings, while preserving existing flow-form behavior. Unsupported or malformed list syntax should not silently disable configuration.

Questions to settle:

- Should lists inside the structured `agents:` block be included too?
- Should unsupported block lists produce a warning or an error, and what should `spec config` show?
- How should comments, quoting, indentation, empty lists, and malformed entries behave? Verify’s structured entries should remain verify-only unless deliberately extended.

## Motivation

TODO

## Requirements

Addresses: TODO (list REQ-xxx ids this feature implements)

## Design

TODO

## Acceptance Criteria

- [ ] TODO
