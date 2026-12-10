---
created: 2026-12-07
id: IDEA-016
status: refined
suggested_reason: This adds durable, checkable detection and guidance behavior to skill management.
suggested_type: feature
title: Detect tracked generated skill installs
type: idea
---

# Detect tracked generated skill installs

## Notes

Generated skill targets such as `.devin/skills/`, `.claude/skills/`, `.agents/skills/`, and configured `skill_targets:` are install output; `.spec/skills/` is repo-owned source and should stay committed. Older repos may still track copied installs because adding a `.gitignore` rule does not remove files from Git’s index. Those copies can keep appearing in commits even though newer installs may use symlinks.

Help users find and migrate tracked generated installs without silently changing their staged work:

- Have `spec check` detect tracked paths under generated targets and give actionable, target-specific guidance. Have `spec sync` report the same condition without changing the Git index.
- Explain how to inspect local changes with `spec skill diff <name>` where applicable, then use `spec sync --force` for stale generated copies **only after reviewing changes it may overwrite**. Untrack the generated paths explicitly with `git rm -r --cached`, and commit the removals along with any needed `.gitignore` update. Keep `.spec/skills/` tracked.
- Document the source-versus-install distinction in the skills help or documentation.

Questions to settle:

- Should tracked installs fail `spec check` or only warn? Copy fallback can be a valid installation method, even if the generated copy should remain untracked.
- How should checks handle custom targets outside the repository, nested repositories, and targets that overlap repo-owned source?
- Is printed migration guidance enough, or would a dedicated migration command be worthwhile? What should happen when Git is unavailable or the directory is not a Git repository?
