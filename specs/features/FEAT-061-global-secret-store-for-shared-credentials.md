---
covers: [internal/repo/facts.go, internal/repo/globalsecrets.go, internal/repo/globalsecrets_test.go, internal/repo/factcheck.go, internal/repo/factdiscover.go, internal/agent/catalog.go, internal/agent/output.go, internal/agent/run.go, internal/repo/agent.go]
created: 2026-12-03
id: FEAT-061
promoted_from: IDEA-001
status: implemented
title: Global secret store for shared credentials
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Global secret store for shared credentials

## Summary

Add a user-level secret store managed through `spec fact`. Repositories can opt in to individual global keys so a shared credential can be rotated once and used on subsequent lookups by every linked repository. Keep secret values masked in listings and out of generated specs and agent prompts.

## Motivation

Repositories that share a credential currently keep separate copies in `.spec/secrets.yml`. Rotation requires updating every copy, and a missed update can leave a repository using an expired credential. A shared store centralizes rotation while letting each repository choose which keys it can use.

## Requirements

Addresses: REQ-009.

- Support creating and rotating user-level secrets through `spec fact`.
- Require explicit per-key repository opt-in before a global secret is available through secret placeholder resolution, `spec fact get`, or `agent_env` mappings.
- Preserve existing repository-local secret behavior and allow only one effective secret per key in each repository.
- Mask secret values in listings, distinguish repository-local and linked global keys, and keep secret values out of generated specs and agent prompts.

## Design

Follow the per-repository selection model used for shared personas. A repository records the global keys it links to. Each link stores only the key, and subsequent lookups read the current value from the user-level store. Repositories without a link continue to resolve their local secrets as before.

Reject a link if the repository already has a local secret with that key. Reject creation of a local secret if the repository already links the same key globally. In either case, identify the conflicting key without exposing a value and leave the existing configuration and secret values intact.

Apply the same repository-scoped lookup rules to secret placeholders, `spec fact get`, and `agent_env`. Preserve the existing safeguards for secret placeholders in generated content. Pass a linked value to an agent process through its configured `agent_env` mapping without including it in prompt text.

- Create or rotate with `spec fact set --secret --global <key> <value>`, including outside a repository. Values live in `secrets.yml` beside the user config file, with mode `0600`.
- Run `spec fact link <key>` in each repository that needs a key. The repository records a YAML key with a null value for that key in `.spec/secret-links.yml`. Use `spec fact unlink <key>` to remove access without changing the global value.
- `spec fact list` labels masked values as `repository-local` or `linked global`. `spec fact list --global` inventories the user store with values masked.

## Acceptance Criteria

- [x] After a global secret is created through `spec fact`, a repository with neither a link nor a local secret for that key cannot resolve it through secret placeholders, `spec fact get`, or `agent_env`.
- [x] After a repository links a global key, all three lookup paths recognize it under their existing secret-handling rules. Other repositories still need their own links.
- [x] Two repositories linked to the same key use the rotated value on subsequent lookups without changes to either repository.
- [x] Linking a global key that already exists locally fails, and creating a local secret for an already-linked key fails. Both failures preserve the previous state.
- [x] Listings distinguish repository-local and linked global keys while masking their values. Generated specs and agent prompts contain no secret values.
