package agent

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/blindly/spec/internal/spec"
)

// Fact is a definite project value used to ground prompts.
type Fact struct {
	Key   string
	Value string
}

// Reminder is a recurring obligation surfaced to prompts when due.
type Reminder struct {
	ID    string
	Title string
	Spec  string
}

// The repo wires these hooks in init() so prompt building can describe the
// repository without importing the root's fact/reminder/role loaders.
var (
	// PublicFacts returns non-secret project facts for the repo at root.
	PublicFacts func(root string) []Fact
	// SecretFactNames returns secret fact keys, values withheld.
	SecretFactNames func(root string) []string
	// DueReminders returns recurring tasks whose cadence is due.
	DueReminders func(root string) []Reminder
	// Role resolves the repo's effective development persona, if any.
	Role func(st spec.Store) string
)

// reqPattern matches requirement ids referenced in project specs.
var reqPattern = regexp.MustCompile(`REQ-\d+`)

// RepoContext summarizes the repository for prompt grounding. At most
// maxEntries objects are listed (<=0 means all); the rest collapse into a
// count so huge repos can't build an unbounded prompt.
func RepoContext(st spec.Store, maxEntries int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Repository root: %s\n\nExisting spec-managed objects (implemented project/feature specs describe the current system; tasks are work items):\n", st.Root)
	specs := st.Specs()
	more := 0
	if maxEntries > 0 && len(specs) > maxEntries {
		more = len(specs) - maxEntries
		specs = specs[:maxEntries]
	}
	for _, s := range specs {
		note := ""
		if s.Archived {
			note = ", archived — history, may be outdated"
		}
		fmt.Fprintf(&b, "- %s (%s, %s%s): %s\n", s.ID(), s.Type(), s.Status(), note, s.Title())
	}
	if more > 0 {
		fmt.Fprintf(&b, "- … and %d more objects\n", more)
	}
	if PublicFacts != nil {
		if facts := PublicFacts(st.Root); len(facts) > 0 {
			b.WriteString("\nProject facts (definite values — use these, do not invent):\n")
			for _, f := range facts {
				fmt.Fprintf(&b, "- %s: %s\n", f.Key, f.Value)
			}
		}
	}
	if SecretFactNames != nil {
		if secrets := SecretFactNames(st.Root); len(secrets) > 0 {
			b.WriteString("\nSecret facts (values withheld — fetch with `spec fact get <key>` when needed):\n")
			seen := map[string]bool{}
			for _, k := range secrets {
				if !seen[k] {
					fmt.Fprintf(&b, "- %s\n", k)
					seen[k] = true
				}
			}
		}
	}
	if r := ReadmeExcerpt(st.Root, 2048); r != "" {
		b.WriteString("\nREADME excerpt:\n")
		b.WriteString(r)
		b.WriteString("\n")
	}
	b.WriteString("\nProject requirements:\n")
	for _, s := range st.Specs() {
		if s.Type() != "project" {
			continue
		}
		for _, line := range strings.Split(s.Body, "\n") {
			if reqPattern.FindString(line) != "" {
				fmt.Fprintf(&b, "- %s\n", strings.TrimSpace(line))
			}
		}
	}
	if DueReminders != nil {
		if due := DueReminders(st.Root); len(due) > 0 {
			b.WriteString("\nRecurring tasks due:\n")
			for _, r := range due {
				fmt.Fprintf(&b, "- %s (%s", r.Title, r.ID)
				if r.Spec != "" {
					fmt.Fprintf(&b, ", see %s", r.Spec)
				}
				b.WriteString(")\n")
			}
		}
	}
	if Role != nil {
		if role := Role(st); role != "" {
			b.WriteString("\nDevelopment role (follow this persona and these conventions):\n")
			b.WriteString(role)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// DraftPromptFmt is the feature-drafting prompt; %s are title and template.
const DraftPromptFmt = `You are writing a feature specification for a spec-managed repository.

Write a feature spec titled %q using EXACTLY this structure (markdown body only, no frontmatter):

%s

Rules:
- Use exactly the template's section headings — do not add, drop, or rename
  them to canonical spec sections.
- Fill in every section with concrete content; no TODO placeholders.
- Reference only REQ-xxx ids listed below under "Addresses:"; invent none.
- Where the template asks for acceptance criteria or equivalent checks, write
  them as concrete, testable checks provable by a unit test or a command.
- Output ONLY the markdown body.

%s`

// BootstrapPromptFmt is the project-bootstrap prompt; %s are title,
// template, and repository context.
const BootstrapPromptFmt = `You are writing a project specification for an existing repository.

Write a project spec titled %q using EXACTLY this structure (markdown body only, no frontmatter):

%s

Rules:
- Fill every section with content inferred from the repository context below.
- Define requirements as "- REQ-001: ..." lines in the template's
  requirements section; use exactly the template's headings.
- Output ONLY the markdown body.

Repository context:
%s`

// ApplyPrompt builds the prompt used to implement a feature or task spec.
// The default completion rule asks the agent to mark the spec implemented.
// An orchestrator can supply a different rule if it owns that transition.
func ApplyPrompt(st spec.Store, s spec.Spec, verifyNote, completion string) string {
	format := ApplyPromptFmt
	if s.Type() == "task" {
		format = TaskApplyPromptFmt
		if completion == "" {
			completion = `- Set the task's frontmatter status to "implemented" only when the work is complete.
  Leave the task status unchanged if you cannot complete the work.`
		}
	} else if completion == "" {
		completion = `- When you are done, set this spec's frontmatter status to "implemented".
  spec checks that status to decide whether the work is finished, so leave
  it unchanged if you could not complete the spec.`
	}
	return fmt.Sprintf(format, s.ID(), s.Title(), s.Body, completion, verifyNote, RepoContext(st, 50))
}

// TaskApplyPromptFmt is the task-execution prompt.
const TaskApplyPromptFmt = `You are executing a task in this repository.

Task %s (%s):

%s

Rules:
- Implement the task's acceptance criteria with focused changes and tests where applicable.
- Treat the task's spec-impact statement as the binding, reviewed statement of the intended spec impact.
- For spec-neutral work, avoid creating or updating behavior specs merely to satisfy coverage.
- If the work changes behavior, create or update the appropriate PROJ/FEAT spec in the same change.
- Keep existing living specs accurate and leave archived records alone.
%s
- In your final message, list any living specs you updated and why.%s

%s`

// ApplyPromptFmt is the feature-implementation prompt.
const ApplyPromptFmt = `You are implementing a feature specification in this repository.

Spec %s (%s):

%s

Rules:
- Modify the codebase so the spec's acceptance criteria are met.
- Write unit tests covering those criteria — tests are the proof of done.
- Keep changes focused on this spec; do not rewrite unrelated code.
- Keep the other specs accurate. Implemented specs are the living
  documentation of this system: if your change alters behavior that another
  spec under specs/ describes, update that spec's text in the same change so
  it matches what the system now does. Do not change other specs' status,
  id, or type, and leave specs/archive/ alone (it is history). For accepted
  ADRs, don't edit the original sections: add a dated entry under a
  "## Corrections" section at the end instead.
%s
- In your final message, list any other specs you updated and why.%s

%s`

// IdeaRefinePromptFmt is the idea-refinement prompt.
const IdeaRefinePromptFmt = `You are refining an untyped idea (id %s, title %q) from a spec inbox.

Current notes:

%s

Rules:
- Flesh out the notes: clarify the problem, the goal, and open questions. Keep
  it short and informal — this is not a spec yet, so don't add spec sections.
- Keep the "# <title>" heading and a "## Notes" section; output ONLY the
  markdown body, no frontmatter.
- Then decide which spec type this idea should become:
  - project: describes a whole system and its requirements (usually one per repo)
  - feature: behavior to build or change, with outcomes you could check off
  - task: a bug fix, investigation, refactor, migration, or chore with a plan and spec impact
  - adr: a decision between alternatives, worth recording why
- End your output with exactly one final line, after the body:
  SPEC-TYPE-SUGGESTION: <project|feature|task|adr>: <one-sentence reason>

%s`

// RefinePromptFmt is the existing-spec refinement prompt; %s are type, id,
// title, body, type again, required-section list, coverage rules, and repo
// context.
const RefinePromptFmt = `You are improving an existing %s specification (id %s, title %q).

Current body:

%s

Rules:
- Improve clarity and completeness; keep every existing "## Section" heading —
  same names, same order. Never rename headings to canonical spec sections.
- The spec's required sections are: %s — each must be present as a "## "
  heading; add a missing one rather than renaming another heading.
- Do not invent new REQ ids; only reference existing ones.
- Output the improved markdown body, no frontmatter or commentary; only the
  machine lines described below may follow the body.
- For a task, clarify the plan, the checkable outcomes, and the intended
  spec impact described in its sections.
- Keep it a %s object. If the content clearly belongs to a different type
  (project: whole system + REQ ids; feature: behavior to build with checkable
  acceptance criteria; task: executable work with explicit spec impact; adr: a decision with rejected alternatives), add one
  line after the body:
  SPEC-TYPE-SUGGESTION: <project|feature|task|adr>: <one-sentence reason>
  Omit that line when the type fits.%s

%s`
