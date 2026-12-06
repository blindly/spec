---
created: 2026-12-05
id: IDEA-005
status: new
title: Cross-repo spec references
type: idea
---

# Cross-repo spec references

## Notes

Allow specs to reference work in other local spec-managed repositories. The immediate use case is coordinated systems such as Trust and ts-engine, where a consumer feature may depend on an upstream API feature without either repo becoming a networked service.

Possible shape: named external references such as `trust:FEAT-020`, resolved through the spec repository registry or explicit local repo aliases. Roadmap, validation, and advise could distinguish external blockers from local dependencies while remaining offline.

Open questions: reference syntax, repo identity/aliasing, behavior when the external repo or id is missing, whether external state is cached, and how much cross-repo detail belongs in roadmap output.

