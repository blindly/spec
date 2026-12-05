---
created: 2026-12-05
id: FEAT-067
promoted_from: IDEA-006
status: draft
title: Add subcommand-specific help
type: feature
---

# Add subcommand-specific help

## Summary

`spec skill use --help` shows the entire `spec skill` help block, so users have to scan unrelated subcommands to find the arguments and flags for `use`. Extend the existing per-command help (FEAT-028) so complex subcommands can show their own usage, arguments, and options. Keep parent help as the overview for discovering subcommands.

Which subcommands need dedicated help first? Should `spec help skill use` work alongside `spec skill use --help`? What should users see when a valid subcommand has no dedicated help yet?

Lower priority than authentication and queue hygiene.

## Motivation

TODO

## Requirements

Addresses: TODO (list REQ-xxx ids this feature implements)

## Design

TODO

## Acceptance Criteria

- [ ] TODO
