---
created: 2026-12-10
id: IDEA-027
status: new
title: Detect non-GitHub CI (gitea/gitlab) workflows for config suggest
type: idea
---

# Detect non-GitHub CI (gitea/gitlab) workflows for config suggest

## Notes

`ciSuggest` mines only `.github/workflows/*.yml`. Repos hosted elsewhere use the same yaml shapes in `.gitea/workflows/` (Gitea/Forgejo Actions) or `.gitlab-ci.yml` (different structure: job-level `script:` lines instead of `run:`). In a gitea-hosted repo detection sees no CI at all, so manifest defaults fill every bucket even though the workflow files express the real build/test/deploy commands.

Gitea/Forgejo workflows are close enough to GitHub Actions that the existing `run:` mining could scan both directories. GitLab CI needs a different extractor (`script:` entries per job), and CircleCI/woodpecker exist too — scope is open.
