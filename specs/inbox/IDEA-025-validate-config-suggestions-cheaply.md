---
created: 2026-12-09
id: IDEA-025
status: new
title: Validate config suggestions cheaply
type: idea
---

# Validate config suggestions cheaply

## Notes

`spec config suggest` can emit commands that are plausible from file
evidence but still fail immediately: a package script may have been
removed, a Makefile target may not exist, or the tool binary may not be
on PATH. Executing suggested commands to test them would be slow or
unsafe, but static validation can catch obvious misses.

Possible shape: perform non-executing validation before printing a
suggestion. Check referenced scripts and targets against their source
files, check the first argv word against PATH or known tool-manager
shims, and validate `sh -c` quoting. Missing evidence could downgrade a
suggestion to a warning rather than making it applyable.

Questions to settle:

- Should validation results be hidden, shown as warnings, or encoded in
  the reason field?
- How reliable is PATH when tools are provided by `mise`, `direnv`, or
  project-local shims?
- Should `spec config suggest --apply` refuse statically invalid entries?
- How much of this belongs in `spec check` after the config is written?
