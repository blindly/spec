package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// agent is a resolved LLM CLI invocation: argv may contain {prompt} (replaced
// by the prompt) or {prompt-file} (replaced by the path of a temp file
// holding the prompt); otherwise the prompt is written to stdin.
type agent struct {
	name       string
	argv       []string
	env        []string
	minimalEnv bool
	envRoot    string // repository against which class grants are resolved
	timeout    int
}

// knownAdapters maps a name to argv; {prompt} and {prompt-file} are the
// prompt placeholders. Adapters whose non-interactive mode can't read the
// prompt from stdin use {prompt-file} (devin, aider, vibe); gemini keeps
// the flag fused to {prompt} so an oversized prompt drops the whole
// argument and stdin becomes the prompt — bare `gemini` reads stdin.
var knownAdapters = map[string][]string{
	"claude":   {"claude", "-p", "{prompt}"},
	"devin":    {"devin", "--print", "--permission-mode", "smart", "--prompt-file", "{prompt-file}"},
	"gemini":   {"gemini", "--prompt={prompt}"},
	"codex":    {"codex", "exec", "--skip-git-repo-check", "--dangerously-bypass-approvals-and-sandbox", "{prompt}"},
	"aider":    {"aider", "--message-file", "{prompt-file}"},
	"opencode": {"opencode", "run", "{prompt}"},
	"amp":      {"amp", "-x", "{prompt}"},
	"cline":    {"cline", "{prompt}"},
	"vibe":     {"vibe", "--auto-approve", "--prompt-file", "{prompt-file}"},
	"freehand": {"freehand", "-p", "-"},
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

// discoverAdapterModels runs a verified read-only listing. It does not sync
// catalogs or inspect credentials; Devin's CLI queries its own account API.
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

// resolveAgent picks an agent per config. Returns (nil, nil) when no agent is
// configured, and (nil, err) when one is configured but unusable — callers can
// then warn or fail rather than silently degrading.
// agentConfigured reports whether an agent is configured — agent_cmd or
// a named agent. Used where the agent is a default (commit messages),
// distinct from an explicit request which errors via resolveAgent.
func agentConfigured(cfg Config) bool {
	s, err := cfg.agentSettings(baseAgent)
	return err != nil || s.command != "" || (s.name != "" && s.name != "none")
}

func resolveAgent(cfg Config) (*agent, error) {
	return resolveAgentFor(cfg, baseAgent)
}

func injectAdapterOption(argv []string, flag, value string) []string {
	at := len(argv)
	for i, arg := range argv {
		if strings.Contains(arg, "{prompt}") || strings.Contains(arg, "{prompt-file}") {
			at = i
			// Insert before the flag/value pair, not between --prompt-file
			// (or another adapter's prompt-file flag) and its argument.
			if arg == "{prompt-file}" && i > 1 && strings.HasPrefix(argv[i-1], "-") {
				at--
			}
			break
		}
	}
	out := append(make([]string, 0, len(argv)+2), argv[:at]...)
	out = append(out, flag, value)
	return append(out, argv[at:]...)
}

func adapterArgvWithStructuredOptions(s agentSettings, argv []string) ([]string, error) {
	if s.model == "" && s.effort == "" {
		return argv, nil
	}
	flags := adapterStructuredOptionFlags[s.name]
	out := append([]string{}, argv...)
	if s.model != "" {
		if flags.modelFlag == "" {
			return nil, fmt.Errorf("%s: agent %q does not support structured model settings", s.modelSetting.source(), s.name)
		}
		out = injectAdapterOption(out, flags.modelFlag, s.model)
	}
	if s.effort != "" {
		if flags.effortFlag == "" {
			return nil, fmt.Errorf("%s: agent %q does not support structured effort settings", s.effortSetting.source(), s.name)
		}
		out = injectAdapterOption(out, flags.effortFlag, s.effort)
	}
	return out, nil
}

func resolveAgentFor(cfg Config, class agentClass) (*agent, error) {
	s, err := cfg.agentSettings(class)
	if err != nil {
		return nil, err
	}
	a := &agent{name: s.name, env: s.grants, minimalEnv: s.minimal}
	if class != baseAgent {
		a.timeout = s.timeout
		if (s.environment.key == string(class)+"_agent_env" || s.environment.key == "agents."+string(class)+".env") && cfg.agentFiles[0].path != "" {
			a.envRoot = filepath.Dir(filepath.Dir(cfg.agentFiles[0].path))
		}
	}
	if s.command != "" {
		argv, err := splitArgs(s.command)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.launch.source(), err)
		}
		if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" {
			return nil, fmt.Errorf("%s: expected a non-empty executable", s.launch.source())
		}
		a.name, a.argv = "custom", argv
		return a, nil
	}
	if s.name == "" || s.name == "none" {
		return nil, nil
	}
	argv, ok := knownAdapters[s.name]
	if !ok {
		return nil, fmt.Errorf("%s: unknown agent %q (want one of: claude, devin, gemini, codex, aider, opencode, amp, cline, vibe, freehand)", s.launch.source(), s.name)
	}
	if _, err := exec.LookPath(argv[0]); err != nil {
		return nil, fmt.Errorf("%s: agent %q configured but %q not found on PATH", s.launch.source(), s.name, argv[0])
	}
	argv, err = adapterArgvWithStructuredOptions(s, argv)
	if err != nil {
		return nil, err
	}
	a.argv = argv
	return a, nil
}

// agentTimeoutError is returned when the agent is killed by agent_timeout;
// apply checks for it because a timed-out agent may still have finished.
type agentTimeoutError struct {
	name string
	secs int
}

func (e *agentTimeoutError) Error() string {
	return fmt.Sprintf("agent %s timed out after %ds", e.name, e.secs)
}

// run sends prompt to the agent and returns its stdout. dir is the cwd.
func (a *agent) run(prompt, dir string, timeoutSecs int) (string, error) {
	return a.runLive(prompt, dir, timeoutSecs, nil)
}

// maxArgBytes is the largest prompt passed as one argv entry; a bigger
// prompt drops the {prompt} placeholder and is written to the agent's
// stdin — the same delivery used when {prompt} is absent. Linux caps a
// single argv entry at MAX_ARG_STRLEN (128 KiB → E2BIG); Windows
// CreateProcess caps the entire command line at 32767 UTF-16 chars ("The
// filename or extension is too long"), so the limit is lower there. len
// in bytes is a conservative proxy for the char count — every UTF-8 char
// takes ≥1 byte.
var maxArgBytes = 120 * 1024

func init() {
	if runtime.GOOS == "windows" {
		maxArgBytes = 30 * 1024
	}
}

var envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func agentEnvironment(root string, grants []string) ([]string, error) {
	if grants == nil {
		return nil, nil
	}
	env := []string{}
	inherit := func(name string) {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	for _, name := range []string{"PATH", "HOME", "TMPDIR"} {
		inherit(name)
	}
	if runtime.GOOS == "windows" {
		for _, name := range []string{"USERPROFILE", "TEMP", "TMP", "SYSTEMROOT", "COMSPEC", "PATHEXT"} {
			inherit(name)
		}
	}
	if len(grants) == 0 {
		return env, nil
	}
	secrets := factsMap(loadSecretFacts(root))
	for _, grant := range grants {
		name, key, inject := strings.Cut(unquote(grant), "=")
		if !envNamePattern.MatchString(name) {
			return nil, fmt.Errorf("agent_env: expected NAME or NAME=secret_key")
		}
		if !inject {
			inherit(name)
			continue
		}
		value, ok := secrets[key]
		if !ok {
			return nil, fmt.Errorf("agent_env: %s refers to undefined secret fact %q", name, key)
		}
		if strings.ContainsRune(value, 0) {
			return nil, fmt.Errorf("agent_env: secret fact %q contains a NUL byte", key)
		}
		env = append(env, name+"="+value)
	}
	return env, nil
}

// runLive is run plus optional live streaming: when live is non-nil the
// agent's stdout is tee'd to it while also being captured for the caller.
func (a *agent) runLive(prompt, dir string, timeoutSecs int, live io.Writer) (string, error) {
	grants := a.env
	if a.minimalEnv && grants == nil {
		grants = []string{}
	}
	envRoot := dir
	if a.envRoot != "" {
		envRoot = a.envRoot
	}
	env, err := agentEnvironment(envRoot, grants)
	if err != nil {
		return "", err
	}
	var argv []string
	usesPlaceholder := false
	var promptFile string
	defer func() {
		if promptFile != "" {
			os.Remove(promptFile)
		}
	}()
	for _, arg := range a.argv {
		switch {
		case strings.Contains(arg, "{prompt}"):
			if sub := strings.ReplaceAll(arg, "{prompt}", prompt); len(sub) <= maxArgBytes {
				usesPlaceholder = true
				argv = append(argv, sub)
			}
		case strings.Contains(arg, "{prompt-file}"):
			if promptFile == "" {
				f, err := os.CreateTemp("", "spec-prompt-*")
				if err != nil {
					return "", fmt.Errorf("prompt file: %w", err)
				}
				if _, err := f.WriteString(prompt); err != nil {
					f.Close()
					return "", fmt.Errorf("prompt file: %w", err)
				}
				if err := f.Close(); err != nil {
					return "", fmt.Errorf("prompt file: %w", err)
				}
				promptFile = f.Name()
			}
			usesPlaceholder = true
			argv = append(argv, strings.ReplaceAll(arg, "{prompt-file}", promptFile))
		default:
			argv = append(argv, arg)
		}
	}
	if len(argv) == 0 {
		return "", fmt.Errorf("agent %s has no executable in argv", a.name)
	}
	if a.timeout > 0 {
		timeoutSecs = a.timeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSecs)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = env
	if !usesPlaceholder {
		cmd.Stdin = strings.NewReader(prompt)
	}
	var out, errOut bytes.Buffer
	if live != nil {
		cmd.Stdout = io.MultiWriter(&out, live)
	} else {
		cmd.Stdout = &out
	}
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", &agentTimeoutError{name: a.name, secs: timeoutSecs}
		}
		return "", fmt.Errorf("agent %s failed: %v: %s", a.name, err, strings.TrimSpace(errOut.String()))
	}
	return out.String(), nil
}

// dumpAgentOutput writes captured agent output to w for diagnosing failures,
// truncated so a pathological response can't flood the terminal.
func dumpAgentOutput(w io.Writer, s string) {
	const max = 4096
	s = strings.TrimSpace(s)
	if len(s) > max {
		s = s[:max] + "\n… (truncated)"
	}
	fmt.Fprintf(w, "── agent output ──\n%s\n──\n", s)
}

// bodyFromAgentOutput extracts a markdown body from agent output: strips any
// leading frontmatter block and surrounding code fences.
func bodyFromAgentOutput(out string) string {
	s := strings.TrimSpace(out)
	if strings.HasPrefix(s, "---") {
		if _, body := parseFrontmatter(s); body != "" {
			s = strings.TrimSpace(body)
		}
	}
	// unwrap a single outer ``` fence
	if strings.HasPrefix(s, "```") {
		if i := strings.Index(s, "\n"); i >= 0 {
			s = s[i+1:]
		}
		if j := strings.LastIndex(s, "```"); j >= 0 {
			s = s[:j]
		}
	}
	// drop leading prose before the first markdown heading — agents often
	// narrate ("I'll explore the repository…") before emitting the doc
	if i := strings.Index(s, "\n#"); i >= 0 || strings.HasPrefix(s, "#") {
		lines := strings.Split(s, "\n")
		for j, line := range lines {
			if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "#") {
				s = strings.Join(lines[j:], "\n")
				break
			}
		}
	}
	// some agents glue the narration straight onto the heading with no
	// newline ("…context first.# Title"); cut at the heading anyway
	if !strings.HasPrefix(s, "#") {
		if m := gluedHeading.FindStringIndex(s); m != nil {
			s = s[m[0]+1:]
		}
	}
	return strings.TrimSpace(s) + "\n"
}

// skillDocFromAgentOutput extracts a SKILL.md document — frontmatter block
// included — from agent output: drops narration before the opening --- and
// unwraps an outer code fence. Unlike bodyFromAgentOutput the frontmatter
// stays: a SKILL.md is the whole file, not just a body.
func skillDocFromAgentOutput(out string) string {
	s := strings.TrimSpace(out)
	// cut prose (and an opening ``` fence) before the frontmatter block
	if !strings.HasPrefix(s, "---") {
		if i := strings.Index(s, "\n---"); i >= 0 {
			s = strings.TrimSpace(s[i+1:])
		}
	}
	// an odd ``` count means a fence wrapped the reply — drop the last one;
	// even counts are the document's own fenced blocks and stay
	fences := 0
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fences++
		}
	}
	if fences%2 == 1 {
		if i := strings.LastIndex(s, "```"); i >= 0 {
			s = strings.TrimSpace(s[:i])
		}
	}
	return s
}

var typeSuggestionPattern = regexp.MustCompile(`(?m)^\s*SPEC-TYPE-SUGGESTION:\s*(\w+)\s*:?\s*(.*)$`)

// gluedHeading matches a markdown heading fused onto narration-ending
// punctuation without a newline, e.g. "…explore first.# Title".
var gluedHeading = regexp.MustCompile(`[.!?]# `)

// extractTypeSuggestion strips the refine agent's SPEC-TYPE-SUGGESTION line
// from its output and returns the suggested type and reason. The suggestion
// is dropped when it names an unknown type or the spec's current type.
func extractTypeSuggestion(output, current string) (rest, suggested, reason string) {
	m := typeSuggestionPattern.FindStringSubmatch(output)
	rest = typeSuggestionPattern.ReplaceAllString(output, "")
	if m == nil {
		return rest, "", ""
	}
	t := strings.ToLower(m[1])
	if !specTypes[t] || t == current {
		return rest, "", ""
	}
	return rest, t, strings.TrimSpace(m[2])
}

// readmeExcerpt returns the first ~maxBytes of the repo README, if any.
func readmeExcerpt(root string, maxBytes int) string {
	s, _ := findDoc(root, "README.md", "README.markdown", "README", "README.txt")
	if maxBytes > 0 && len(s) > maxBytes {
		s = strings.TrimSpace(s[:maxBytes]) + "\n…"
	}
	return s
}

// agentsExcerpt returns the repo's agent-instructions doc (AGENTS.md preferred,
// else CLAUDE.md) and the filename it came from.
func agentsExcerpt(root string) (string, string) {
	return findDoc(root, "AGENTS.md", "CLAUDE.md")
}

// findDoc returns the content and actual filename of the first non-empty file
// in root matching one of names, compared case-insensitively (README.MD,
// readme.md, … all match README.md). Earlier names take precedence.
func findDoc(root string, names ...string) (string, string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", ""
	}
	for _, want := range names {
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(e.Name(), want) {
				continue
			}
			data, err := os.ReadFile(filepath.Join(root, e.Name()))
			if err == nil && len(data) > 0 {
				return strings.TrimSpace(toUTF8(data)), e.Name()
			}
		}
	}
	return "", ""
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
