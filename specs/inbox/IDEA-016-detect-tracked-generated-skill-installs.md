---
created: 2026-12-07
id: IDEA-016
status: new
title: Detect tracked generated skill installs
type: idea
---

# Detect tracked generated skill installs

## Notes

Generated skill targets (`.devin/skills/`, `.claude/skills/`,
`.agents/skills/`, or configured `skill_targets:`) are install output and
should stay untracked. Repos initialized before the gitignore migration may
still have copied installs in git. Because `.gitignore` does not untrack
existing files, those copies can continue to be committed even after current
`spec sync` starts using symlinks.

Possible direction:

- `spec check` detects tracked files under resolved generated skill targets
  and fails or warns with the exact remediation.
- `spec sync` reports the same condition when encountered, but does not run
  `git rm --cached` itself because mutating the index during sync could
  interfere with staged user work.
- Remediation is manual and explicit: inspect with `spec skill diff <name>`
  when needed, run `spec sync --force` for generated stale copies, then
  untrack any remaining generated paths with `git rm -r --cached` and commit
  the deletions plus `.gitignore` update.
- Documentation or `spec help skills` should explain that `.spec/skills/` is
  repo-owned source and must remain committed, unlike generated target dirs.

Open questions:

- Should tracked generated installs be a hard `spec check` failure or a
  warning, given that copy fallback installs are valid on some platforms?
- Should custom `skill_targets:` outside the repo be excluded from git
  tracking checks?
- Is a dedicated migration command worthwhile, or is printed guidance enough?
