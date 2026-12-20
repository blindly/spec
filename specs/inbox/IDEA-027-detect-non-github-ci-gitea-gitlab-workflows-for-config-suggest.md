---
created: 2026-12-10
id: IDEA-027
status: refined
suggested_reason: This adds observable config-suggestion behavior for repositories using additional CI providers.
suggested_type: feature
title: Detect non-GitHub CI (gitea/gitlab) workflows for config suggest
type: idea
---

# Detect non-GitHub CI (gitea/gitlab) workflows for config suggest

## Notes

`config suggest` currently mines commands from GitHub Actions workflows, so repos using Gitea, Forgejo, or GitLab CI can fall back to manifest defaults even when their CI files describe the actual build, test, and deploy commands.

It would be useful to mine `.gitea/workflows/` alongside `.github/workflows/`, since Gitea and Forgejo Actions use similar `run:` steps. GitLab's `.gitlab-ci.yml` needs different handling for job-level `script:` entries. Suggestions should remain useful when several CI sources exist or when a workflow contains commands that don't fit a suggestion bucket.

Open questions: Should GitLab be included in the first pass, or follow Gitea/Forgejo separately? How should commands from multiple CI providers be combined or prioritized against manifest defaults? Which GitLab script forms and features are worth supporting initially, and should other systems such as CircleCI or Woodpecker be in scope?
