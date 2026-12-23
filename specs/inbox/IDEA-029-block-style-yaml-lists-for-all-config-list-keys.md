---
created: 2026-12-23
id: IDEA-029
status: new
title: Block-style YAML lists for all config list keys
type: idea
---

# Block-style YAML lists for all config list keys

## Notes

Only `verify:` accepts block-style YAML lists today — it has a dedicated
parser (`ReadVerifyConfig`, internal/config/verify.go) that scans
continuation lines for `- item` entries. Every other list key (`audit:`,
`pre_commit:`, `build:`, `clean:`, `deploy:`, `skills:`, `statuses:`,
`agent_env:`, …) goes through the flat parser, which reads only the value
on the same line and requires `[a, b]` flow form. So:

    audit:
      - spec drift        # silently dropped — audit parses as empty

Two ways to fix, not mutually exclusive:

1. Warn when a `- item` line follows a key that parsed to an empty list —
   silent misconfiguration is the worst outcome.
2. Generalize block-list parsing to all command-list keys (reuse the
   continuation-scan from ReadVerifyConfig, minus the per-entry
   command:/paths: objects which stay verify-only).

Open question: whether block lists inside the structured `agents:` block
should also be supported, and what error text `spec config` should show
when it encounters them today.
