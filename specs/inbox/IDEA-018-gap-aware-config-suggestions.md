---
created: 2026-12-09
id: IDEA-018
status: refined
suggested_reason: This changes durable user-facing suggestion behavior with outcomes that can be checked.
suggested_type: feature
title: Gap-aware config suggestions
type: idea
---

# Gap-aware config suggestions

## Notes

`spec config suggest` treats a key as all-or-nothing: once `verify` has any configured value, it reports every suggestion for that key as already configured. A repo that runs tests but omits `spec validate` or `spec check` can therefore miss useful guidance.

The goal is to compare detected commands with the configured list and show only the missing additions, while retaining their evidence. For example:

```text
verify: add [spec validate, spec check]    # .spec/
```

A safe first step could make additions advisory only. Applying them needs care: adding a second `verify:` key could be invalid or shadow the first, while editing the existing list should preserve comments and ordering.

Still to settle:

- What makes two commands the same: exact strings, normalized arguments, or something more semantic?
- Should additions remain advisory, be shown as a replacement, or be merged by `--apply`? How should unsupported config layouts be handled?
- If the effective list comes from global config, should a repo-local suggestion extend it or replace it?
- How should multiple evidence sources for the same command be displayed?
