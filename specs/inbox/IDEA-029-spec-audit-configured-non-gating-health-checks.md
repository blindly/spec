---
created: 2026-12-15
id: IDEA-029
status: new
title: spec audit — configured non-gating health checks
type: idea
---

# spec audit — configured non-gating health checks

## Notes

Add an `audit:` config key and `spec audit` command, following the same
pattern as `build:`/`verify:`/`clean:`/`pre_commit:` — a repo-configured
list of commands run by the matching subcommand.

The semantic distinction from `verify` is the point: `verify` is a gate
(failures block apply/commit/done), `audit` produces *findings* — checks
too noisy for a gate but worth seeing: `govulncheck`, outdated-dep
reports, `spec drift`, docs staleness. Precedent: `npm audit`, `cargo
audit` — report, never block.

Open questions before promotion:

- Exit-code policy: always 0, or non-zero on findings without ever being
  wired into gates?
- Output format: per-check pass/warn/fail rendering like `spec check`?
- Should `spec status` surface an audit summary line?

Naming decided: `audit` over `health` (health implies binary up/down)
and `doctor` (implies setup diagnostics, which `spec check`/`status`
already own). The trio reads: `check` = spec metadata valid, `verify` =
code passes the gate, `audit` = findings you should know about.
