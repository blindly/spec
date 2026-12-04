---
created: 2026-12-03
id: IDEA-006
status: new
title: Add subcommand-specific help
type: idea
---

# Add subcommand-specific help

## Notes

Subcommand-level help was originally out of scope, so commands such as
`spec skill use --help` print the whole parent command block. As the CLI
surface grows, add targeted help for complex subcommands. This is useful but
lower priority than authentication and queue hygiene.
