---
created: 2026-12-09
id: IDEA-018
status: new
title: Gap-aware config suggestions
type: idea
---

# Gap-aware config suggestions

## Notes

`spec config suggest` currently treats each key as all-or-nothing: if
`verify:` has any configured value, every suggestion for `verify` is
reported as already configured. That hides useful gaps, such as a repo
verify list that runs tests but omits `spec validate` or `spec check`.

Possible shape: compare detected command entries against the configured
list and report missing additions separately:

```text
verify: add [spec validate, spec check]    # .spec/
```

Applying additions is the hard part. Appending a second `verify:` key may
not be valid or may shadow the first, so apply probably needs a narrow
line-aware merge that preserves comments and ordering. A safer first step
could print suggested additions without `--apply` support.

Questions to settle:

- What counts as the same command — exact string, normalized argv, or
  semantic equivalence?
- Should suggestions merge into the existing line, print a replacement,
  or stay advisory?
- How should repo config be merged when the effective value came from
  global config?
- How are duplicate evidence sources represented?
