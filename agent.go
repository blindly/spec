package main

import (
	"context"
	"fmt"
	agentpkg "github.com/blindly/spec/internal/agent"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type agent = agentpkg.Agent
type agentTimeoutError = agentpkg.TimeoutError

func adapterArgvWithStructuredOptions(s agentSettings, argv []string) ([]string, error) {
	return agentpkg.AdapterArgvWithStructuredOptions(s, argv)
}

var knownAdapters = agentpkg.KnownAdapters

func agentConfigured(cfg Config) bool { return agentpkg.Configured(cfg) }

func resolveAgent(cfg Config) (*agent, error) { return agentpkg.Resolve(cfg) }

func resolveAgentFor(cfg Config, class agentClass) (*agent, error) {
	return agentpkg.ResolveFor(cfg, class)
}

func discoverAdapterModels(name string) ([]string, error) {
	catalog, ok := adapterModelCatalogs[name]
	if !ok {
		return nil, nil
	}
	const timeout = 5 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, catalog.args...)
	// Bound the wait for output even if a child inherits the output pipes.
	cmd.WaitDelay = 100 * time.Millisecond
	data, err := cmd.Output()
	if ctx.Err() == context.DeadlineExceeded {
		return nil, fmt.Errorf("timed out after %s", timeout)
	}
	if err != nil {
		return nil, err
	}
	models := parseAdapterModels(name, string(data))
	if name == "devin" && len(models) == 0 {
		return nil, fmt.Errorf("no model UIDs in catalog output")
	}
	return models, nil
}

// Devin's rows are indented and start with a UID column followed by a display
// name. Headers and the footer are unindented; `aliases:` is not a UID.
var devinModelRow = regexp.MustCompile(`^[ \t]+([A-Za-z0-9][A-Za-z0-9._/-]*)[ \t]+[^ \t\r]`)

func parseAdapterModels(name, data string) []string {
	var models []string
	seen := map[string]bool{}
	for _, line := range strings.Split(data, "\n") {
		var model string
		if name == "devin" {
			if match := devinModelRow.FindStringSubmatch(line); match != nil {
				model = match[1]
			}
		} else if fields := strings.Fields(line); len(fields) > 0 {
			model = fields[0]
		}
		if model != "" && !seen[model] {
			seen[model] = true
			models = append(models, model)
		}
	}
	return models
}

type adapterStructuredOptions struct {
	modelFlag  string
	effortFlag string
}

// adapterStructuredOptionFlags lists only flags verified against each CLI.
// Unsupported adapters reject structured settings rather than guessing.
var adapterStructuredOptionFlags = map[string]adapterStructuredOptions{
	"claude":   {modelFlag: "--model", effortFlag: "--effort"},
	"freehand": {modelFlag: "--model", effortFlag: "--effort"},
	"codex":    {modelFlag: "--model"},
	"devin":    {modelFlag: "--model"},
}

type adapterModelCatalog struct {
	args  []string
	local bool // safe to query during spec check
}

var adapterModelCatalogs = map[string]adapterModelCatalog{
	"freehand": {args: []string{"models"}, local: true},
	// The account catalog is suggest-only. Don't start or contact a daemon.
	"devin": {args: []string{"models", "--process-model", "in-process"}},
}

func agentEnvironment(root string, grants []string) ([]string, error) {
	return agentpkg.Environment(root, grants, factsMap(loadSecretFacts(root)), unquote)
}

// wireAgentSecrets supplies secret facts to the packaged executor without
// making it depend on the repo's fact files.
func init() {
	agentpkg.SecretLoader = func(root string) map[string]string {
		return factsMap(loadSecretFacts(root))
	}
}

// dumpAgentOutput writes captured agent output to w for diagnosing failures,
// truncated so a pathological response can't flood the terminal.
func dumpAgentOutput(w io.Writer, s string) {
	agentpkg.DumpOutput(w, s)
}

// bodyFromAgentOutput extracts a markdown body from agent output: strips any
// leading frontmatter block and surrounding code fences.
func bodyFromAgentOutput(out string) string {
	return agentpkg.Body(out)
}

// skillDocFromAgentOutput extracts a SKILL.md document — frontmatter block
// included — from agent output: drops narration before the opening --- and
// unwraps an outer code fence. Unlike bodyFromAgentOutput the frontmatter
// stays: a SKILL.md is the whole file, not just a body.
func skillDocFromAgentOutput(out string) string {
	return agentpkg.SkillDoc(out)
}

// extractTypeSuggestion strips the refine agent's SPEC-TYPE-SUGGESTION line
// from its output and returns the suggested type and reason. The suggestion
// is dropped when it names an unknown type or the spec's current type.
func extractTypeSuggestion(output, current string) (rest, suggested, reason string) {
	return agentpkg.ExtractTypeSuggestion(output, current, specTypes)
}

// readmeExcerpt returns the first ~maxBytes of the repo README, if any.
func readmeExcerpt(root string, maxBytes int) string {
	return agentpkg.ReadmeExcerpt(root, maxBytes)
}

// agentsExcerpt returns the repo's agent-instructions doc (AGENTS.md preferred,
// else CLAUDE.md) and the filename it came from.
func agentsExcerpt(root string) (string, string) {
	return agentpkg.AgentsExcerpt(root)
}

// findDoc returns the content and actual filename of the first non-empty file
// in root matching one of names, compared case-insensitively (README.MD,
// readme.md, … all match README.md). Earlier names take precedence.
func findDoc(root string, names ...string) (string, string) {
	return agentpkg.FindDoc(root, names...)
}

// repoContext summarizes the repository for prompt grounding. At most
// maxEntries objects are listed (<=0 means all); the rest collapse into a
// count so huge repos can't build an unbounded prompt.
func repoContext(st Store, maxEntries int) string {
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
	if facts := loadFacts(st.Root); len(facts) > 0 {
		b.WriteString("\nProject facts (definite values — use these, do not invent):\n")
		for _, f := range facts {
			fmt.Fprintf(&b, "- %s: %s\n", f.Key, f.Value)
		}
	}
	if secrets := loadSecretFacts(st.Root); len(secrets) > 0 {
		b.WriteString("\nSecret facts (values withheld — fetch with `spec fact get <key>` when needed):\n")
		seen := map[string]bool{}
		for _, f := range secrets {
			if !seen[f.Key] {
				fmt.Fprintf(&b, "- %s\n", f.Key)
				seen[f.Key] = true
			}
		}
	}
	if r := readmeExcerpt(st.Root, 2048); r != "" {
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
	if due := dueReminders(st.Root); len(due) > 0 {
		b.WriteString("\nRecurring tasks due:\n")
		for _, r := range due {
			fmt.Fprintf(&b, "- %s (%s", r.Title, r.ID)
			if r.Spec != "" {
				fmt.Fprintf(&b, ", see %s", r.Spec)
			}
			b.WriteString(")\n")
		}
	}
	if role, _ := roleFor(st, loadConfig(st.Root)); role != "" {
		b.WriteString("\nDevelopment role (follow this persona and these conventions):\n")
		b.WriteString(role)
		b.WriteByte('\n')
	}
	return b.String()
}

const draftPromptFmt = `You are writing a feature specification for a spec-managed repository.

Write a feature spec titled %q using EXACTLY this structure (markdown body only, no frontmatter):

%s

Rules:
- Fill in every section with concrete content; no TODO placeholders.
- In "Requirements" reference only REQ-xxx ids listed below under "Addresses:".
- Write Acceptance Criteria as concrete, testable checks — each should be
  provable by a unit test or a command, not a judgment call.
- Output ONLY the markdown body.

%s`

const bootstrapPromptFmt = `You are writing a project specification for an existing repository.

Write a project spec titled %q using EXACTLY this structure (markdown body only, no frontmatter):

%s

Rules:
- Fill every section with content inferred from the repository context below.
- Define requirements as "- REQ-001: ..." lines under "## Requirements".
- Output ONLY the markdown body.

Repository context:
%s`

func applyPrompt(st Store, s Spec, verifyNote string) string {
	format := applyPromptFmt
	if s.Type() == "task" {
		format = taskApplyPromptFmt
	}
	return fmt.Sprintf(format, s.ID(), s.Title(), s.Body, verifyNote, repoContext(st, 50))
}

const taskApplyPromptFmt = `You are executing a task in this repository.

Task %s (%s):

%s

Rules:
- Implement the task's Acceptance Criteria with focused changes and tests where applicable.
- Treat ## Spec Impact as the binding, reviewed statement of the intended spec impact.
- For spec-neutral work, avoid creating or updating behavior specs merely to satisfy coverage.
- If the work changes behavior, create or update the appropriate PROJ/FEAT spec in the same change.
- Keep existing living specs accurate and leave archived records alone.
- Set the task's frontmatter status to "implemented" only when the work is complete.
  Leave the task status unchanged if you cannot complete the work.
- In your final message, list any living specs you updated and why.%s

%s`

const applyPromptFmt = `You are implementing a feature specification in this repository.

Spec %s (%s):

%s

Rules:
- Modify the codebase so the spec's Acceptance Criteria are met.
- Write unit tests covering the Acceptance Criteria — tests are the proof of done.
- Keep changes focused on this spec; do not rewrite unrelated code.
- Keep the other specs accurate. Implemented specs are the living
  documentation of this system: if your change alters behavior that another
  spec under specs/ describes, update that spec's text in the same change so
  it matches what the system now does. Do not change other specs' status,
  id, or type, and leave specs/archive/ alone (it is history). For accepted
  ADRs, don't edit the original sections: add a dated entry under a
  "## Corrections" section at the end instead.
- When you are done, set this spec's frontmatter status to "implemented".
  spec checks that status to decide whether the work is finished, so leave
  it unchanged if you could not complete the spec.
- In your final message, list any other specs you updated and why.%s

%s`

const ideaRefinePromptFmt = `You are refining an untyped idea (id %s, title %q) from a spec inbox.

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

const refinePromptFmt = `You are improving an existing %s specification (id %s, title %q).

Current body:

%s

Rules:
- Improve clarity and completeness; keep every existing "## Section" heading.
- Do not invent new REQ ids; only reference existing ones.
- Output the improved markdown body, no frontmatter or commentary; only the
  machine lines described below may follow the body.
- For a task, clarify the plan, acceptance criteria, and intended Spec Impact.
- Keep it a %s object. If the content clearly belongs to a different type
  (project: whole system + REQ ids; feature: behavior to build with checkable
  acceptance criteria; task: executable work with explicit spec impact; adr: a decision with rejected alternatives), add one
  line after the body:
  SPEC-TYPE-SUGGESTION: <project|feature|task|adr>: <one-sentence reason>
  Omit that line when the type fits.%s

%s`
