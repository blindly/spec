---
name: patterns
description: Consult and maintain reusable project implementation patterns stored in .spec/patterns/. Use when implementing or reviewing code that may touch established project conventions or recurring design problems, when the user asks to remember an approach, or when you solve the same problem twice.
---

# Patterns

Repositories keep reusable implementation patterns in `.spec/patterns/`, one
markdown file per pattern, indexed by `.spec/patterns/README.md`. Specs
describe *what* behavior is required; patterns describe *how* the project
solves recurring design problems.

## Consulting patterns

Before implementing or reviewing a nontrivial change:

1. Check whether `.spec/patterns/README.md` exists in the current repository.
2. If it exists, scan its index for topics relevant to the task.
3. Read only the relevant pattern files before designing or editing.
4. Treat patterns as conventions, not requirements. Follow them unless the
   task has a reason not to; make deliberate deviations visible to the user.

The repository index is the dynamic retrieval mechanism. This skill's
frontmatter description intentionally stays broad and must not be edited to
add keywords for individual patterns.

## Recording a pattern

When the user asks you to remember an approach, or you solve the same problem
twice:

1. Add or update `.spec/patterns/<name>.md` with concise sections:
   - **Problem** — the recurring situation and constraints.
   - **Pattern** — numbered implementation steps or rules.
   - **Examples** — pointers to representative code in this repository.
   - **Caveats** — when not to use it and common failure modes.
2. Register it in `.spec/patterns/README.md`, creating that index if needed.
   Use an entry that names the file and when to consult it, with enough
   project-specific topic words for future retrieval, for example:

   ```markdown
   # Patterns

   - [PWA installability](pwa-installability.md) — use for web app manifests,
     iOS Add to Home Screen behavior, `start_url`, and app shortcuts.
   ```

3. Do not edit the managed `patterns` skill or its frontmatter description.
   The repository owns pattern topics; the skill owns only the workflow.

`.spec/patterns/` is plain markdown. No spec CLI validation or schema applies
to it.
