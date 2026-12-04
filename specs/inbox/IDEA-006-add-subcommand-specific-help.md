---
created: 2026-12-03
id: IDEA-006
status: refined
suggested_reason: This extends existing CLI help with observable behavior that can be checked for each supported subcommand.
suggested_type: feature
title: Add subcommand-specific help
type: idea
---

# Add subcommand-specific help

## Notes

`spec skill use --help` shows the entire `spec skill` help block, so users have to scan unrelated subcommands to find the arguments and flags for `use`. Extend the existing per-command help (FEAT-028) so complex subcommands can show their own usage, arguments, and options. Keep parent help as the overview for discovering subcommands.

Which subcommands need dedicated help first? Should `spec help skill use` work alongside `spec skill use --help`? What should users see when a valid subcommand has no dedicated help yet?

Lower priority than authentication and queue hygiene.
