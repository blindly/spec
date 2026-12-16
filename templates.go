package main

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const projectTemplate = `# %s

## Overview

TODO: Describe the project.

## Goals

- TODO

## Non-Goals

- TODO

## Requirements

- REQ-001: TODO

## Architecture

TODO
`

const featureTemplate = `# %s

## Summary

TODO: One-paragraph summary.

## Motivation

TODO

## Requirements

Addresses: TODO (list REQ-xxx ids this feature implements)

## Design

TODO

## Acceptance Criteria

- [ ] TODO
`

const taskTemplate = `# %s

## Problem

TODO: what needs doing and why.

## Plan

1. TODO

## Spec Impact

TODO: state whether this is spec-neutral, or name the PROJ/FEAT specs
that must be created or updated when behavior changes.

## Acceptance Criteria

- [ ] TODO

## Outcome

TODO: record what changed when the task is done.
`

const adrTemplate = `# %s

## Context

TODO: What is the issue that we're seeing that is motivating this decision?

## Decision

TODO: What is the change that we're proposing and/or doing?

## Consequences

TODO: What becomes easier or more difficult because of this change?
`

const ideaTemplate = `# %s

## Notes

TODO: what's the idea?
`

func templateFor(specType, title string) string {
	switch specType {
	case "project":
		return fmt.Sprintf(projectTemplate, title)
	case "task":
		return fmt.Sprintf(taskTemplate, title)
	case "adr":
		return fmt.Sprintf(adrTemplate, title)
	case "idea":
		return fmt.Sprintf(ideaTemplate, title)
	default:
		return fmt.Sprintf(featureTemplate, title)
	}
}

// specTemplate returns the rendered body and whether it came from the repository.
func specTemplate(root, specType, title string) (string, bool, error) {
	if !specTypes[specType] {
		return templateFor(specType, title), false, nil
	}

	path := filepath.Join(root, ".spec", "templates", specType+".md")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return templateFor(specType, title), false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read spec template %s: %w", path, err)
	}
	body := strings.TrimPrefix(string(data), "\uFEFF")
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return "", false, fmt.Errorf("spec template %s is empty", path)
	}
	firstLine, _, _ := strings.Cut(trimmed, "\n")
	if strings.TrimSpace(firstLine) == "---" {
		return "", false, fmt.Errorf("spec template %s must contain only the Markdown body", path)
	}
	return strings.ReplaceAll(body, "{{.Title}}", title), true, nil
}

const specGuideStart = "<!-- spec:creation-guide -->"
const specGuideEnd = "<!-- /spec:creation-guide -->"
const specGuideBlock = specGuideStart + `
- Start with spec search <topic> to find related specs or tasks. To create
  an entry, run the matching command directly, then fill in the generated file:
  - New behavior: spec new feature "<title>"
  - Bug fix: spec new task --kind bug "<title>"
  - Chore: spec new task --kind chore "<title>"
  - Design decision: spec new adr "<title>"
  - Unformed idea: spec idea "<title>"
  Leave .spec/templates/ alone unless asked to customize the repo's format.
  Run spec help new for more examples and spec validate after editing.
` + specGuideEnd + "\n"

const agentsTemplate = `# Agent instructions

This repository uses spec for spec-driven development.

` + specGuideBlock + `
- Specs live in specs/ (project/, features/, tasks/, adr/, imported/); untyped
  ideas live in specs/inbox/ until promoted (spec promote).
- Each spec is markdown with YAML frontmatter (type, status, depends_on).
- Valid statuses are configured in .spec/config.yml (statuses:).
- .spec/facts.yml holds definite project facts, referenced as {fact:key}.
- Run spec check to validate specs and spec verify to run configured checks.
- When implementing a spec, update its frontmatter status to implemented.
- Use tasks (TASK-xxx) for fixes, investigations, refactors, migrations, and
  chores; classify them with kind: bug|refactor|migration|investigation|chore.
  Record the intended Spec Impact before execution. Behavior-changing tasks
  require a PROJ/FEAT update in the same change. Use spec done for work
  completed outside spec apply; completed tasks are execution history.
  Keep living specs accurate as behavior changes.
- Run spec drift to find specs whose covered code changed since they were
  last updated; fix them, or spec verified <id> if still accurate. Never
  remove covers: entries to silence a drift flag — covers list what the
  spec describes; an accurate spec gets verified, not decoupled.
- A spec-managed pre-push hook blocks pushes that change files outside
  specs/ without a spec update; the commit-msg hook checks spec coverage at
  commit time, and a pre-commit hook runs the repo's configured
  pre_commit checks (spec precheck tests them). spec push runs the
  same gate in-process before pushing. Commit through spec commit with conventional-commit
  subjects: a non-feat: prefix (fix:, docs:, chore:, ...) or a
  'Spec-Exempt: <reason>' trailer (--exempt) attests spec-neutral work;
  --agent asks the configured agent to write the message and pick the
  attestation (a configured agent is the default;
  commit_agent: false or --no-agent overrides); SPEC_SKIP=1 git push bypasses
  the hook, and spec push --force is the one-shot spec push bypass.
- Repo-owned git hooks live in .spec/hooks/<name>: a same-named file
  replaces spec's default hook wholesale (invoke spec hook pre-push or
  spec precheck in the replacement if that behavior should stay), and other
  valid hook names add repo hooks. spec sync copies them into git's hooks
  dir as snapshots; it does not execute them live from the working tree.
- Run spec sync to regenerate spec-managed skill installs and git hooks
  when status/check report them stale or missing (spec skill sync remains
  the compatibility spelling).
- A VERSION file opts the repo into release versioning: spec commit
  refreshes the <major>.<yy>.<mm>-build-<ddhhmm> stamp, and spec release
  stamps a VERSION-only commit, pushes, and tags v<stamp> — only where
  repo config sets release: true.
- A development role may be defined in .spec/role.md or selected via
  persona: in .spec/config.yml (shared library ~/.config/spec/personas/) —
  when set, adopt that persona and its conventions for all work here.
`

const claudeTemplate = `@AGENTS.md
`

// embeddedSkillFS carries complete managed operational skill directories,
// including helper files such as pre-apply hooks. These payloads are the
// bootstrap/update sources for managed global library copies.
//
//go:embed skills/spec skills/spec-ready skills/patterns
var embeddedSkillFS embed.FS

func specSkillPayload() string {
	data, err := embeddedSkillFS.ReadFile("skills/spec/SKILL.md")
	if err != nil {
		return ""
	}
	return string(data)
}

var requiredSections = map[string][]string{
	"project": {"Overview", "Requirements"},
	"feature": {"Summary", "Design", "Acceptance Criteria"},
	"task":    {"Problem", "Plan", "Spec Impact", "Acceptance Criteria", "Outcome"},
	"adr":     {"Context", "Decision", "Consequences"},
}

// requiredSectionsFor returns the level-two headings a spec of the given
// type must contain. A committed override (.spec/templates/<type>.md)
// defines the repo's required sections — validation enforces the repo's
// format, not the built-in one. Headings carrying {{.Title}} are dynamic
// and can't be required. Missing or unreadable overrides keep the
// built-in set; types outside the template surface have no required
// sections.
func requiredSectionsFor(root, specType string) []string {
	if !specTypes[specType] {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(root, configDir, "templates", specType+".md"))
	if err != nil {
		return requiredSections[specType]
	}
	var out []string
	for _, h := range (Spec{Body: string(data)}).Sections() {
		if strings.Contains(h, "{{.Title}}") {
			continue
		}
		out = append(out, h)
	}
	return out
}
