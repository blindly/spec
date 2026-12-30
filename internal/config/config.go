// Package config holds spec's configuration model, agent settings, and
// verify-check parsing/globbing. It depends only on the standard library and
// internal/spec's atomic write helper so the root command package can import
// it freely.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	spec "github.com/blindly/spec/internal/spec"
)

const configDir = ".spec"

type configParseResult struct {
	readErr    error
	raw        map[string]string
	aliases    map[string]string
	lines      map[string]int
	issues     []ConfigIssue
	listIssues []ConfigIssue
	probesErr  *ConfigIssue
	tuiErr     *ConfigIssue
	verify     []VerifyCheck
	verifyErr  *ConfigIssue
}

// Config is loaded from global and repository config.yml files.
type Config struct {
	Agent            string   // none | adapter name
	AgentCmd         string   // custom command; {prompt} is replaced by the prompt, {prompt-file} by a temp file holding it, else prompt goes to stdin
	AgentEnv         []string // pass-through names and NAME=secret_key grants
	AgentTimeout     int      // seconds
	WebPort          int      // default port for `spec web`
	WebHost          string   // bind address for `spec web` (127.0.0.1 or 0.0.0.0)
	Statuses         []string // valid spec statuses
	DoneStatuses     []string // statuses that count as finished (hidden on the board by default)
	IdeaStatuses     []string // valid statuses for inbox ideas (type idea)
	Viewer           string   // external renderer for spec view; empty uses built-in output
	Editor           string   // editor command for `spec config edit`
	PushCommand      string   // custom push command template ({branch}, {ref} placeholders); empty = git push origin <ref>
	PushOnCommit     bool     // spec commit pushes after a successful commit (repo-only — push policy is clone state)
	Build            []string // build commands run by spec build
	Clean            []string // cleanup commands run only by spec clean
	Deploy           []string // deploy pipeline run by spec deploy
	PreCommit        []string // cheap checks run by spec commit / spec precheck
	Audit            []string // non-gating health checks run only by spec audit
	Probes           []string // informational status commands run only by spec probe
	Tui              string   // interactive dashboard command run only by spec tui
	PreApplySkills   []string // skills whose pre-invoke.py hooks run before spec apply prompts
	PreAcceptSkills  []string // skills whose pre-invoke.py hooks run before spec accept validation
	Persona          string   // name of a ~/.config/spec/personas/<name>.md used as the role when .spec/role.md is unset
	VersionStamp     bool     // spec commit refreshes VERSION (opt-in by the file's presence); spec release stamps + tags
	Release          bool     // spec release allowed — VERSION opts into stamping, this opts into tagging
	CommitAgent      bool     // spec commit asks a configured agent for the message by default (--no-agent or commit_agent: false disables)
	DriftReview      string   // drift review policy: ask, auto, or none
	AcceptanceReview string   // acceptance review policy: ask, auto, or off
	Skills           []string // library skills (~/.config/spec/skills/<name>/) enabled for this repo
	SkillTargets     []string // agent skill dirs installed copies are generated into
	SkillAgents      []string // additional agents whose skill dirs join the targets
	LintIgnore       []string // semantic lint rules suppressed (rule names or "all")
	RepoAliases      []string // alias=path pairs resolving cross-repo depends_on refs

	Verify []VerifyCheck // commands and optional path mappings run by spec verify

	AgentFiles   [2]AgentConfigFile // repository first, then global
	ConfigIssues []ConfigIssue
	listIssues   []ConfigIssue
	VerifyErr    *ConfigIssue
	ProbesErr    error // checked only by spec probe; never a gate
	TuiErr       error // checked only by spec tui and spec config; never a gate
}

var (
	defaultStatuses = []string{"draft", "proposed", "accepted", "implemented", "deprecated", "rejected"}
	// implemented is deliberately not "done": an implemented spec is the
	// living description of the system (ADR-003)
	defaultDoneStatuses = []string{"deprecated", "rejected"}
	defaultIdeaStatuses = []string{"new", "refined", "discarded"}
)

func DefaultConfig() Config {
	return Config{Agent: "none", AgentTimeout: DefaultAgentTimeout, WebPort: 8080, WebHost: "127.0.0.1",
		VersionStamp: true, CommitAgent: true, DriftReview: "ask",
		Statuses: defaultStatuses, DoneStatuses: defaultDoneStatuses, IdeaStatuses: defaultIdeaStatuses}
}

// statusesFor returns the status list that applies to a spec type: ideas
// have their own lifecycle, everything else uses statuses.
func (c Config) StatusesFor(specType string) []string {
	if specType == "idea" {
		return c.IdeaStatuses
	}
	return c.Statuses
}

// validStatusFor reports whether status is valid for a spec of specType.
func (c Config) ValidStatusFor(specType, status string) bool {
	for _, v := range c.StatusesFor(specType) {
		if v == status {
			return true
		}
	}
	return false
}

// isDone reports whether status counts as finished work.
func (c Config) IsDone(status string) bool {
	for _, s := range c.DoneStatuses {
		if s == status {
			return true
		}
	}
	return false
}

// globalConfigPath is the user-level config; repo .spec/config.yml overrides it.
func GlobalConfigPath() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "spec", "config.yml")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "spec", "config.yml")
}

// parseConfigFile returns the raw key→value pairs in a config file.
func ParseConfigFile(path string) map[string]string {
	return parseConfigDocument(path).raw
}

func splitConfigLine(line string) (string, string, bool) {
	k, v, found := strings.Cut(line, ":")
	if !found {
		return "", "", false
	}
	// strip inline comments ("key: value  # note")
	if i := strings.Index(v, " #"); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(k), strings.TrimSpace(v), true
}

func configIndent(line string) (int, bool) {
	spaces := 0
	for _, r := range line {
		switch r {
		case ' ':
			spaces++
		case '\t':
			return spaces, true
		default:
			return spaces, false
		}
	}
	return spaces, false
}

var structuredAgentGroups = map[string]bool{
	"base":           true,
	"design":         true,
	"implementation": true,
	"review":         true,
}

var structuredAgentFields = map[string]bool{
	"harness": true,
	"cmd":     true,
	"env":     true,
	"timeout": true,
	"model":   true,
	"effort":  true,
}

func ConfigParseIssue(path string, line int, format string, args ...any) ConfigIssue {
	return ConfigIssue{Path: path, Line: line, Msg: fmt.Sprintf(format, args...)}
}

// parseConfigDocument parses the flat line format and the structured
// agents: and verify: blocks.
func parseConfigDocument(path string) configParseResult {
	res := configParseResult{raw: map[string]string{}, aliases: map[string]string{}, lines: map[string]int{}}
	data, err := os.ReadFile(path)
	if err != nil {
		if path != "" && !os.IsNotExist(err) {
			res.readErr = fmt.Errorf("read spec config: %w", err)
		}
		return res
	}

	inAgents := false
	group := ""
	groupIndent := -1
	leafIndent := -1
	seenGroups := map[string]int{}
	seenLeaves := map[string]int{}
	seenAgents := false

	lines := strings.Split(string(data), "\n")
	for idx := 0; idx < len(lines); idx++ {
		original := lines[idx]
		lineNo := idx + 1
		trimmed := strings.TrimSpace(original)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent, hasTab := configIndent(original)
		if inAgents && indent == 0 && !hasTab {
			inAgents = false
		}

		if !inAgents {
			k, v, found := splitConfigLine(trimmed)
			if !found {
				continue
			}
			if seenAgents && structuredAgentGroups[k] {
				res.issues = append(res.issues, ConfigParseIssue(path, lineNo, "agents group %q must be indented inside the agents block", k))
				continue
			}
			if k == "agents" {
				if seenAgents {
					res.issues = append(res.issues, ConfigParseIssue(path, lineNo, "duplicate top-level agents block"))
					continue
				}
				if v != "" {
					res.issues = append(res.issues, ConfigParseIssue(path, lineNo, "agents: must be a nested mapping; inline values are unsupported"))
					continue
				}
				inAgents = true
				seenAgents = true
				group = ""
				groupIndent = -1
				leafIndent = -1
				seenGroups = map[string]int{}
				seenLeaves = map[string]int{}
				continue
			}
			if scalarListKeys[k] {
				var end int
				v, end = res.readList(path, k, lines, idx, indent)
				idx = end - 1
			} else if k == "tui" {
				var end int
				v, end, res.tuiErr = readTuiValue(path, lines, idx, indent)
				idx = end - 1
			} else if k == "verify" {
				var end int
				res.verify, end, res.verifyErr = ReadVerifyConfig(path, lines, idx)
				idx = end - 1
			}
			res.raw[k] = v
			res.lines[k] = lineNo
			continue
		}

		// Inside the structured agents block the syntax is intentionally strict.
		k, v, found := splitConfigLine(trimmed)
		if !found {
			res.issues = append(res.issues, ConfigParseIssue(path, lineNo, "malformed agents entry: expected key: value"))
			continue
		}
		if hasTab {
			res.issues = append(res.issues, ConfigParseIssue(path, lineNo, "agents block indentation must use spaces, not tabs"))
			continue
		}
		if groupIndent == -1 {
			groupIndent = indent
		}

		if indent == groupIndent {
			if v != "" {
				res.issues = append(res.issues, ConfigParseIssue(path, lineNo, "agents group %q must be a nested mapping; inline values are unsupported", k))
				continue
			}
			if !structuredAgentGroups[k] {
				res.issues = append(res.issues, ConfigParseIssue(path, lineNo, "unknown agents group %q (want base, design, implementation, or review)", k))
				continue
			}
			if first, dup := seenGroups[k]; dup {
				res.issues = append(res.issues, ConfigParseIssue(path, lineNo, "duplicate agents group %q (first defined on line %d)", k, first))
				continue
			}
			seenGroups[k] = lineNo
			group = k
			leafIndent = -1
			continue
		}

		if group == "" {
			res.issues = append(res.issues, ConfigParseIssue(path, lineNo, "expected an agents group (base, design, implementation, or review) before %q", k))
			continue
		}
		if leafIndent == -1 {
			if indent <= groupIndent {
				res.issues = append(res.issues, ConfigParseIssue(path, lineNo, "field %q must be indented below agents group %q", k, group))
				continue
			}
			leafIndent = indent
		}
		if indent != leafIndent {
			res.issues = append(res.issues, ConfigParseIssue(path, lineNo, "unsupported or inconsistent indentation for agents field %q", k))
			continue
		}
		if !structuredAgentFields[k] {
			res.issues = append(res.issues, ConfigParseIssue(path, lineNo, "unknown agents.%s field %q", group, k))
			continue
		}
		leafKey := group + "/" + k
		if first, dup := seenLeaves[leafKey]; dup {
			res.issues = append(res.issues, ConfigParseIssue(path, lineNo, "duplicate agents.%s field %q (first defined on line %d)", group, k, first))
			continue
		}
		seenLeaves[leafKey] = lineNo
		canonical := "agents." + group + "." + k
		if k == "env" {
			var end int
			v, end = res.readList(path, canonical, lines, idx, indent)
			idx = end - 1
		}
		if v == "" {
			v = "null" // YAML treats an empty scalar as null
		}
		res.raw[canonical] = v
		res.lines[canonical] = lineNo
	}

	normalizeStructuredAgentSettings(path, &res)
	return res
}

func (res *configParseResult) readList(path, key string, lines []string, start, indent int) (string, int) {
	value, end, issue := readScalarList(path, key, lines, start, indent)
	if key == "probes" {
		// Probes are opt-in, not a gate for other commands. A repo value
		// (including []) replaces the global value and its diagnostic.
		res.probesErr = issue
	} else if issue != nil {
		res.listIssues = append(res.listIssues, *issue)
		res.issues = append(res.issues, *issue)
	}
	return value, end
}

// AgentAlias maps a structured agents.* key to its legacy flat spelling.
type AgentAlias struct{ Canonical, Legacy string }

var StructuredAgentAliases = []AgentAlias{
	{"agents.base.harness", "agent"},
	{"agents.base.cmd", "agent_cmd"},
	{"agents.base.env", "agent_env"},
	{"agents.base.timeout", "agent_timeout"},
	{"agents.design.harness", "design_agent"},
	{"agents.design.cmd", "design_agent_cmd"},
	{"agents.design.env", "design_agent_env"},
	{"agents.design.timeout", "design_agent_timeout"},
	{"agents.implementation.harness", "implementation_agent"},
	{"agents.implementation.cmd", "implementation_agent_cmd"},
	{"agents.implementation.env", "implementation_agent_env"},
	{"agents.implementation.timeout", "implementation_agent_timeout"},
	{"agents.review.harness", "review_agent"},
	{"agents.review.cmd", "review_agent_cmd"},
	{"agents.review.env", "review_agent_env"},
	{"agents.review.timeout", "review_agent_timeout"},
}

// normalizeStructuredAgentSettings maps structured spellings onto the legacy
// semantic keys used by class resolution. Conflicting duplicate spellings in
// one file are configuration errors; repo/global precedence is unaffected.
func normalizeStructuredAgentSettings(path string, res *configParseResult) {
	for _, alias := range StructuredAgentAliases {
		value, nested := res.raw[alias.Canonical]
		if !nested {
			continue
		}
		if _, flat := res.raw[alias.Legacy]; flat {
			line := res.lines[alias.Canonical]
			res.issues = append(res.issues, ConfigParseIssue(path, line, "%s conflicts with flat key %s in the same file", alias.Canonical, alias.Legacy))
			continue
		}
		res.raw[alias.Legacy] = value
		res.lines[alias.Legacy] = res.lines[alias.Canonical]
		res.aliases[alias.Legacy] = alias.Canonical
	}
}

func parseStructuredSetPath(key string) (string, string, error) {
	parts := strings.Split(key, ".")
	if len(parts) != 3 || parts[0] != "agents" || !structuredAgentGroups[parts[1]] || (parts[2] != "model" && parts[2] != "effort") {
		return "", "", fmt.Errorf("unsupported structured config path %q (want agents.<base|design|implementation|review>.<model|effort>)", key)
	}
	return parts[1], parts[2], nil
}

func validStructuredSetValue(value string) bool {
	if value == "null" || value == "~" {
		return true
	}
	if value == "" {
		return false
	}
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._-/", r) {
			continue
		}
		return false
	}
	return true
}

func leadingWhitespace(line string) string {
	for i, r := range line {
		if r != ' ' && r != '\t' {
			return line[:i]
		}
	}
	return line
}

func insertConfigLines(lines []string, at int, additions ...string) []string {
	out := make([]string, 0, len(lines)+len(additions))
	out = append(out, lines[:at]...)
	out = append(out, additions...)
	out = append(out, lines[at:]...)
	return out
}

// setStructuredAgentConfigValue performs the narrow FEAT-076 structured
// scalar write. It edits lines in place rather than round-tripping YAML.
func SetStructuredAgentConfigValue(path, key, value string) error {
	group, field, err := parseStructuredSetPath(key)
	if err != nil {
		return err
	}
	if !validStructuredSetValue(value) {
		return fmt.Errorf("invalid %s value %q: use a token containing only letters, digits, '.', '_', '-', '/', or null", key, value)
	}
	parsed := parseConfigDocument(path)
	if len(parsed.issues) != 0 {
		return fmt.Errorf("refusing to edit malformed structured config: %w", parsed.issues[0])
	}
	data, _ := os.ReadFile(path)
	text := string(data)
	lines := []string{}
	if text != "" {
		lines = strings.Split(text, "\n")
	}
	insertionEnd := len(lines)
	if insertionEnd > 0 && lines[insertionEnd-1] == "" {
		insertionEnd--
	}

	agentsIdx, end := -1, insertionEnd
	for i := 0; i < insertionEnd; i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent, _ := configIndent(lines[i])
		k, _, ok := splitConfigLine(trimmed)
		if indent == 0 && ok && k == "agents" {
			agentsIdx = i
			break
		}
	}
	if agentsIdx == -1 {
		var additions []string
		if insertionEnd > 0 {
			additions = append(additions, "")
		}
		additions = append(additions, "agents:", "  "+group+":", "    "+field+": "+value)
		lines = insertConfigLines(lines, insertionEnd, additions...)
	} else {
		for j := agentsIdx + 1; j < insertionEnd; j++ {
			trimmed := strings.TrimSpace(lines[j])
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			indent, _ := configIndent(lines[j])
			if indent == 0 {
				end = j
				break
			}
		}
		groupIndent, groupIdx := "", -1
		for i := agentsIdx + 1; i < end; i++ {
			trimmed := strings.TrimSpace(lines[i])
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			k, v, ok := splitConfigLine(trimmed)
			if !ok || v != "" || !structuredAgentGroups[k] {
				continue
			}
			if groupIndent == "" {
				groupIndent = leadingWhitespace(lines[i])
			}
			if k == group {
				groupIdx = i
				break
			}
		}
		if groupIndent == "" {
			groupIndent = "  "
		}
		defaultLeafIndent := groupIndent + "  "
		leafIndent := ""
		if groupIdx == -1 {
			leafIndent = defaultLeafIndent
			lines = insertConfigLines(lines, end, groupIndent+group+":", leafIndent+field+": "+value)
		} else {
			groupEnd, fieldIdx := end, -1
			for i := groupIdx + 1; i < end; i++ {
				trimmed := strings.TrimSpace(lines[i])
				if trimmed == "" || strings.HasPrefix(trimmed, "#") {
					continue
				}
				indent, _ := configIndent(lines[i])
				if indent <= len(groupIndent) {
					groupEnd = i
					break
				}
				if leafIndent == "" {
					leafIndent = leadingWhitespace(lines[i])
				}
				k, _, ok := splitConfigLine(trimmed)
				if ok && k == field {
					fieldIdx = i
					break
				}
			}
			if fieldIdx >= 0 {
				line := lines[fieldIdx]
				colon := strings.Index(line, ":")
				suffix := ""
				if colon >= 0 {
					rest := line[colon+1:]
					if ci := strings.Index(rest, " #"); ci >= 0 {
						suffix = rest[ci:]
					}
				}
				lines[fieldIdx] = leadingWhitespace(line) + field + ": " + value + suffix
			} else {
				if leafIndent == "" {
					leafIndent = defaultLeafIndent
				}
				lines = insertConfigLines(lines, groupEnd, leafIndent+field+": "+value)
			}
		}
	}
	out := strings.Join(lines, "\n")
	if text == "" || strings.HasSuffix(text, "\n") {
		out += "\n"
	}
	return os.WriteFile(path, []byte(out), 0o644)
}

// unquote strips one matching pair of outer quotes, keeping inner quotes
// (e.g. agent_cmd: "mycli --model 'gpt 5' {prompt}") intact.
func unquote(v string) string {
	if n := len(v); n >= 2 && (v[0] == '"' || v[0] == '\'') && v[n-1] == v[0] {
		return v[1 : n-1]
	}
	return v
}

// loadConfig merges the global config (~/.config/spec/config.yml) with the
// repo's .spec/config.yml; repo keys win — except skills:, which unions
// (a repo's entries extend the global baseline rather than replacing it).
func LoadConfig(root string) Config {
	cfg := DefaultConfig()
	globalPath := GlobalConfigPath()
	globalParsed := parseConfigDocument(globalPath)
	cfg.ProbesErr = globalParsed.readErr
	cfg.TuiErr = globalParsed.readErr
	probesErr, tuiErr := globalParsed.probesErr, globalParsed.tuiErr
	cfg.listIssues = append(cfg.listIssues, globalParsed.listIssues...)
	cfg.AgentFiles[1] = AgentConfigFile{globalPath, globalParsed.raw, globalParsed.aliases, globalParsed.lines}
	cfg.ConfigIssues = append(cfg.ConfigIssues, globalParsed.issues...)
	cfg.Verify, cfg.VerifyErr = globalParsed.verify, globalParsed.verifyErr
	if root != "" {
		repoPath := RepoConfigPath(root)
		repoParsed := parseConfigDocument(repoPath)
		if repoParsed.readErr != nil {
			cfg.ProbesErr = repoParsed.readErr
			cfg.TuiErr = repoParsed.readErr
		}
		cfg.AgentFiles[0] = AgentConfigFile{repoPath, repoParsed.raw, repoParsed.aliases, repoParsed.lines}
		cfg.ConfigIssues = append(cfg.ConfigIssues, repoParsed.issues...)
		cfg.listIssues = append(cfg.listIssues, repoParsed.listIssues...)
		if _, ok := repoParsed.raw["probes"]; ok {
			probesErr = repoParsed.probesErr
		}
		if _, ok := repoParsed.raw["tui"]; ok {
			tuiErr = repoParsed.tuiErr
		}
		if _, ok := repoParsed.raw["verify"]; ok {
			cfg.Verify, cfg.VerifyErr = repoParsed.verify, repoParsed.verifyErr
		}
	}
	if probesErr != nil && cfg.ProbesErr == nil {
		cfg.ProbesErr = probesErr
	}
	if tuiErr != nil && cfg.TuiErr == nil {
		cfg.TuiErr = tuiErr
	}
	if cfg.VerifyErr != nil {
		cfg.ConfigIssues = append(cfg.ConfigIssues, *cfg.VerifyErr)
	}
	repoRaw, globalRaw := cfg.AgentFiles[0].Raw, cfg.AgentFiles[1].Raw
	raw := map[string]string{}
	for k, v := range globalRaw {
		raw[k] = v
	}
	for k, v := range repoRaw {
		raw[k] = v
	}
	for _, k := range ConfigKeys {
		if k.Set == nil {
			continue // applied elsewhere (agent classes, skills, verify)
		}
		src := raw
		if k.RepoOnly {
			src = repoRaw
		}
		if v, ok := src[k.Name]; ok {
			k.Set(&cfg, v)
		}
	}
	if !slices.Contains([]string{"ask", "auto", "none"}, cfg.DriftReview) {
		path := globalPath
		if _, ok := repoRaw["drift_review"]; ok {
			path = RepoConfigPath(root)
		}
		cfg.ConfigIssues = append(cfg.ConfigIssues, ConfigIssue{Path: path, Msg: "invalid drift_review: want ask, auto, or none"})
	}
	if cfg.AcceptanceReview == "" {
		cfg.AcceptanceReview = "ask"
	}
	if !slices.Contains([]string{"ask", "auto", "off"}, cfg.AcceptanceReview) {
		path := globalPath
		if _, ok := repoRaw["acceptance_review"]; ok {
			path = RepoConfigPath(root)
		}
		cfg.ConfigIssues = append(cfg.ConfigIssues, ConfigIssue{Path: path, Msg: "invalid acceptance_review: want ask, auto, or off"})
	}
	cfg.Skills = UnionStrings(parseList(globalRaw["skills"]), parseList(repoRaw["skills"]))
	cfg.LintIgnore = UnionStrings(parseList(globalRaw["lint_ignore"]), parseList(repoRaw["lint_ignore"]))
	cfg.RepoAliases = UnionStrings(parseList(globalRaw["repo_aliases"]), parseList(repoRaw["repo_aliases"]))
	return cfg
}

// ListError reports malformed scalar lists, excluding probes which have their
// own non-gating, effective-value diagnostic (like VerifyErr for verify).
func (c Config) ListError() error {
	if len(c.listIssues) != 0 {
		return c.listIssues[0]
	}
	return nil
}

func (c Config) ConfigError() error {
	if len(c.ConfigIssues) != 0 {
		return c.ConfigIssues[0]
	}
	return nil
}

// configKey is one supported config.yml key: its merge scope, a one-line
// doc for `spec config keys`, and the setter loadConfig applies when the
// key is present. The registry drives both parsing and documentation so
// a key can't exist in one place without the other (FEAT-043).
type ConfigKey struct {
	Name     string
	Scope    string // global+repo | repo | global | union — shown by spec config keys
	RepoOnly bool   // read only from the repo file — a global value is ignored
	Doc      string
	Set      func(*Config, string) // nil = documented here, applied elsewhere
}

func (k ConfigKey) Description() string {
	if !strings.HasPrefix(k.Name, "agents.") {
		return k.Doc
	}
	doc := k.Doc + "; report path; write nested " + strings.ReplaceAll(k.Name, ".", " > ")
	for _, alias := range StructuredAgentAliases {
		if alias.Canonical == k.Name {
			return doc + " (legacy flat key: " + alias.Legacy + ")"
		}
	}
	return doc
}

func truthy(v string) bool { return v == "true" || v == "yes" || v == "1" || v == "on" }
func notFalsey(v string) bool {
	return v != "false" && v != "no" && v != "0" && v != "off"
}

func listSetter(get func(*Config) *[]string) func(*Config, string) {
	return func(c *Config, v string) {
		if list := parseList(v); len(list) > 0 {
			*get(c) = list
		}
	}
}

var ConfigKeys = []ConfigKey{
	{"agent", "global+repo", false, "agent adapter — none|claude|devin|gemini|codex|aider|opencode|amp|cline|vibe|freehand",
		func(c *Config, v string) { c.Agent = strings.Trim(v, `"'`) }},
	{"agent_cmd", "global+repo", false, "custom agent argv — {prompt}=arg, {prompt-file}=temp file, absent=stdin",
		func(c *Config, v string) { c.AgentCmd = unquote(v) }},
	{"agent_env", "global+repo", false, "env for the agent — bare NAME passes through, NAME=secret_key grants a secret; empty list inherits all",
		func(c *Config, v string) {
			c.AgentEnv = parseList(v)
			if v != "" && (!strings.HasPrefix(v, "[") || !strings.HasSuffix(v, "]")) {
				c.AgentEnv = []string{""} // reject malformed lists before launching an agent
			}
		}},
	{"agent_timeout", "global+repo", false, "agent subprocess timeout, seconds",
		func(c *Config, v string) {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				c.AgentTimeout = n
			}
		}},
	{"design_agent", "global+repo", false, "design agent adapter; null resets class settings", nil},
	{"design_agent_cmd", "global+repo", false, "design custom agent argv; wins over the adapter in the same file", nil},
	{"design_agent_env", "global+repo", false, "design environment grants; empty or null grants only essentials", nil},
	{"design_agent_timeout", "global+repo", false, "design timeout in seconds; null uses the built-in default", nil},
	{"implementation_agent", "global+repo", false, "implementation agent adapter; null resets class settings", nil},
	{"implementation_agent_cmd", "global+repo", false, "implementation custom agent argv; wins over the adapter in the same file", nil},
	{"implementation_agent_env", "global+repo", false, "implementation environment grants; empty or null grants only essentials", nil},
	{"implementation_agent_timeout", "global+repo", false, "implementation timeout in seconds; null uses the built-in default", nil},
	{"review_agent", "global+repo", false, "review agent adapter; null resets class settings", nil},
	{"review_agent_cmd", "global+repo", false, "review custom agent argv; wins over the adapter in the same file", nil},
	{"review_agent_env", "global+repo", false, "review environment grants; empty or null grants only essentials", nil},
	{"review_agent_timeout", "global+repo", false, "review timeout in seconds; null uses the built-in default", nil},
	{"agents.base.harness", "global+repo", false, "structured base agent harness", nil},
	{"agents.base.cmd", "global+repo", false, "structured base custom agent argv", nil},
	{"agents.base.env", "global+repo", false, "structured base environment grants", nil},
	{"agents.base.timeout", "global+repo", false, "structured base timeout in seconds", nil},
	{"agents.base.model", "global+repo", false, "structured base model for a named harness", nil},
	{"agents.base.effort", "global+repo", false, "structured base effort for a supporting harness", nil},
	{"agents.design.harness", "global+repo", false, "structured design agent harness", nil},
	{"agents.design.cmd", "global+repo", false, "structured design custom agent argv", nil},
	{"agents.design.env", "global+repo", false, "structured design environment grants", nil},
	{"agents.design.timeout", "global+repo", false, "structured design timeout in seconds", nil},
	{"agents.design.model", "global+repo", false, "structured design model for a named harness", nil},
	{"agents.design.effort", "global+repo", false, "structured design effort for a supporting harness", nil},
	{"agents.implementation.harness", "global+repo", false, "structured implementation agent harness", nil},
	{"agents.implementation.cmd", "global+repo", false, "structured implementation custom agent argv", nil},
	{"agents.implementation.env", "global+repo", false, "structured implementation environment grants", nil},
	{"agents.implementation.timeout", "global+repo", false, "structured implementation timeout in seconds", nil},
	{"agents.implementation.model", "global+repo", false, "structured implementation model for a named harness", nil},
	{"agents.implementation.effort", "global+repo", false, "structured implementation effort for a supporting harness", nil},
	{"agents.review.harness", "global+repo", false, "structured review agent harness", nil},
	{"agents.review.cmd", "global+repo", false, "structured review custom agent argv", nil},
	{"agents.review.env", "global+repo", false, "structured review environment grants", nil},
	{"agents.review.timeout", "global+repo", false, "structured review timeout in seconds", nil},
	{"agents.review.model", "global+repo", false, "structured review model for a named harness", nil},
	{"agents.review.effort", "global+repo", false, "structured review effort for a supporting harness", nil},
	{"statuses", "global+repo", false, "valid spec statuses",
		listSetter(func(c *Config) *[]string { return &c.Statuses })},
	{"done_statuses", "global+repo", false, "statuses counting as finished (hidden on the web board)",
		listSetter(func(c *Config) *[]string { return &c.DoneStatuses })},
	{"idea_statuses", "global+repo", false, "inbox idea lifecycle statuses",
		listSetter(func(c *Config) *[]string { return &c.IdeaStatuses })},
	{"verify", "global+repo", false, "checks (command strings or command/paths objects); see spec verify --help", nil},
	{"pre_commit", "global+repo", false, "fast checks run by spec commit, spec precheck, the pre-commit hook",
		listSetter(func(c *Config) *[]string { return &c.PreCommit })},
	{"pre_apply_skills", "global+repo", false, "skills whose pre-invoke.py hooks run before spec apply prompts",
		listSetter(func(c *Config) *[]string { return &c.PreApplySkills })},
	{"pre_accept_skills", "global+repo", false, "skills whose pre-invoke.py hooks run before spec accept validation",
		listSetter(func(c *Config) *[]string { return &c.PreAcceptSkills })},
	{"build", "global+repo", false, "build commands run by spec build",
		listSetter(func(c *Config) *[]string { return &c.Build })},
	{"clean", "global+repo", false, "cleanup commands run only by explicit spec clean",
		listSetter(func(c *Config) *[]string { return &c.Clean })},
	{"deploy", "global+repo", false, "deploy pipeline run by spec deploy — stops on first failure",
		listSetter(func(c *Config) *[]string { return &c.Deploy })},
	{"audit", "global+repo", false, "non-gating health checks run only by spec audit — findings report, never gate",
		listSetter(func(c *Config) *[]string { return &c.Audit })},
	{"probes", "global+repo", false, "informational status commands streamed only by spec probe; no audit verdicts",
		func(c *Config, v string) {
			if inlineList(v) {
				c.Probes = parseList(v)
				return
			}
			if c.ProbesErr == nil {
				file := c.AgentFiles[0]
				if _, ok := file.Raw["probes"]; !ok {
					file = c.AgentFiles[1]
				}
				c.ProbesErr = ConfigParseIssue(file.Path, file.Lines["probes"], "probes: expected an inline list of commands ([...]), or indented '-' items")
			}
		}},
	{"tui", "global+repo", false, "single interactive dashboard command run by spec tui; repo value replaces global",
		func(c *Config, v string) { c.Tui = unquoteTuiValue(v) }},
	{"skill_targets", "global+repo", false, "extra repo dirs skills install into — the agent's dir and skill_agents dirs are always targets",
		listSetter(func(c *Config) *[]string { return &c.SkillTargets })},
	{"skill_agents", "global+repo", false, "agents whose skill dirs are install targets (claude, devin, codex, ...) — repo list replaces global",
		listSetter(func(c *Config) *[]string { return &c.SkillAgents })},
	{"skills", "union", false, "library skills enabled — global baseline ∪ repo list", nil},
	{"lint_ignore", "union", false, "advisory rules to suppress ({empty-section|unchecked-criteria|unsatisfied-dependency|dormant-skill-gate|all})",
		nil},
	{"repo_aliases", "union", false, "local repo aliases for cross-repo depends_on refs — alias=/path/to/repo (unresolved alias basenames fall back to the registry)",
		nil},
	{"persona", "global+repo", false, "persona from ~/.config/spec/personas/ used as this repo's role",
		func(c *Config, v string) { c.Persona = strings.Trim(v, `"'`) }},
	{"commit_agent", "global+repo", false, "agent writes spec commit messages by default",
		func(c *Config, v string) { c.CommitAgent = notFalsey(v) }},
	{"drift_review", "global+repo", false, "drift review policy: ask (default), auto, or none (skip post-apply review)",
		func(c *Config, v string) { c.DriftReview = unquote(v) }},
	{"acceptance_review", "global+repo", false, "acceptance review policy: ask (default), auto, or off (skip post-apply acceptance review)",
		func(c *Config, v string) { c.AcceptanceReview = unquote(v) }},
	{"version_stamp", "global+repo", false, "spec commit refreshes VERSION when the repo has one",
		func(c *Config, v string) { c.VersionStamp = notFalsey(v) }},
	{"web_host", "global+repo", false, "spec web bind address",
		func(c *Config, v string) { c.WebHost = strings.Trim(v, `"'`) }},
	{"web_port", "global+repo", false, "spec web port",
		func(c *Config, v string) {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				c.WebPort = n
			}
		}},
	{"editor", "global+repo", false, "editor for spec edit / spec config edit ($EDITOR fallback)",
		func(c *Config, v string) { c.Editor = strings.Trim(v, `"'`) }},
	{"viewer", "global+repo", false, "spec view renderer — {file} placeholder; built-in plain output default",
		func(c *Config, v string) { c.Viewer = unquote(v) }},
	{"release", "repo", true, "allow spec release to tag+push (repo only — global would tag every repo)",
		func(c *Config, v string) { c.Release = truthy(v) }},
	{"push_command", "repo", true, "push argv template for spec push/spec release — {ref}/{branch} expand (repo only)",
		func(c *Config, v string) { c.PushCommand = unquote(v) }},
	{"push_on_commit", "repo", true, "spec commit pushes (via spec push) after each commit (repo only)",
		func(c *Config, v string) { c.PushOnCommit = truthy(v) }},
	{"skill_global_targets", "global", false, "user-level skill install dirs for --global (default: configured agents' platform dirs, else all known) — parsed in skill.go", nil},
}

// repoConfigPath is the repo's .spec/config.yml.
func RepoConfigPath(root string) string {
	return filepath.Join(root, configDir, "config.yml")
}

// configFileSkills returns the skills: list of one config file.
func ConfigFileSkills(path string) []string {
	return parseList(ParseConfigFile(path)["skills"])
}

// LintIgnored reports whether a rule or all rules are suppressed by a list.
func LintIgnored(list []string, rule string) bool {
	for _, entry := range list {
		entry = strings.TrimSpace(entry)
		if entry == rule || entry == "all" {
			return true
		}
	}
	return false
}

func UnionStrings(a, b []string) []string {
	out := append([]string{}, a...)
	for _, s := range b {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func (c Config) String() string {
	report, _ := c.Report()
	return report
}

func (c Config) Report() (string, error) {
	if err := c.ListError(); err != nil {
		return "", err
	}
	if c.VerifyErr != nil {
		return "", c.VerifyErr
	}
	if c.ProbesErr != nil {
		return "", c.ProbesErr
	}
	if c.TuiErr != nil {
		return "", c.TuiErr
	}
	var agents strings.Builder
	var firstErr error
	for _, class := range []AgentClass{BaseAgent, DesignAgent, ImplementationAgent} {
		report, err := c.describeAgentSettings(class)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			fmt.Fprintln(&agents, err)
		} else {
			agents.WriteString(report)
		}
	}
	return agents.String() + fmt.Sprintf("web_host: %s\nweb_port: %d\neditor: %s\nviewer: %s\npersona: %s\nskills: [%s]\nskill_agents: [%s]\nskill_targets: [%s]\nrepo_aliases: [%s]\nlint_ignore: [%s]\nstatuses: [%s]\ndone_statuses: [%s]\nidea_statuses: [%s]\nverify: %s\npre_commit: [%s]\npre_apply_skills: [%s]\npre_accept_skills: [%s]\nbuild: [%s]\nclean: [%s]\ndeploy: [%s]\naudit: [%s]\nprobes: [%s]\ntui: %s\npush_command: %s\npush_on_commit: %t\nversion_stamp: %t\nrelease: %t\ncommit_agent: %t\ndrift_review: %s\nacceptance_review: %s",
		c.WebHost, c.WebPort, c.EditorCommand(), c.Viewer, c.Persona,
		strings.Join(c.Skills, ", "), strings.Join(c.SkillAgents, ", "), strings.Join(c.SkillTargets, ", "),
		strings.Join(c.RepoAliases, ", "), strings.Join(c.LintIgnore, ", "),
		strings.Join(c.Statuses, ", "), strings.Join(c.DoneStatuses, ", "),
		strings.Join(c.IdeaStatuses, ", "), FormatVerifyChecks(c.Verify), strings.Join(c.PreCommit, ", "), strings.Join(c.PreApplySkills, ", "), strings.Join(c.PreAcceptSkills, ", "), strings.Join(c.Build, ", "), strings.Join(c.Clean, ", "), strings.Join(c.Deploy, ", "), strings.Join(c.Audit, ", "), strings.Join(c.Probes, ", "), c.Tui, c.PushCommand, c.PushOnCommit, c.VersionStamp, c.Release, c.CommitAgent, c.DriftReview, c.AcceptanceReview), firstErr
}

const GlobalConfigTemplate = `# Global defaults for all spec-managed repositories.
# Repo-level .spec/config.yml overrides these per-key.

# Base agent (opt-in; none disables the named base adapter)
# agent: claude        # claude | devin | gemini | codex | aider | opencode | amp | cline | vibe | freehand
# agent_cmd: mycli --flag {prompt}   # {prompt} = prompt arg; {prompt-file} = temp file; absent = stdin
# agent_env: [LANG, API_TOKEN=deploy_token]  # empty inherits the environment
# agent_timeout: 3600   # seconds
# commit_agent: false   # opt out of agent-written commit messages (default: on when an agent is configured)
# drift_review: ask   # ask | auto (apply rewrites) | none (skip post-apply review)
# acceptance_review: ask   # ask | auto (review after apply) | off (skip post-apply acceptance review)

# Optional class overrides. A class launch or explicit class environment starts
# with essentials. Set a class launch key to null to reset the entire class.
# design_agent: claude
# design_agent_cmd: mycli --model model-name {prompt}
# design_agent_env: [LANG, API_TOKEN=design_token]
# design_agent_timeout: 3600
# implementation_agent: codex
# implementation_agent_cmd: mycli --model model-name {prompt}
# implementation_agent_env: []
# implementation_agent_timeout: null

# Optional structured agent overlay. Flat keys above remain valid.
# agents:
#   design:
#     harness: freehand
#     model: gpt-6.1-terra
#     effort: medium
#   implementation:
#     harness: freehand
#     model: gpt-6.2-sol
#     effort: high

# Web
# web_host: 127.0.0.1  # use 0.0.0.0 to expose on all interfaces
# web_port: 8080

# Lifecycle
# statuses: [draft, proposed, accepted, implemented, deprecated, rejected]
# done_statuses: [deprecated, rejected]   # no longer valid: hidden on the board by default
# idea_statuses: [new, refined, discarded]   # lifecycle for inbox ideas

# Full verification — spec verify, post-apply, and spec commit --verify (no shell).
# verify: [go test ./..., spec validate, spec check]
# Optional mappings for spec verify <id> or --changed (see spec verify --help):
# verify:
#   - spec validate
#   - command: go test ./internal/parser/...
#     paths: ["internal/parser/**"]

# Cleanup — runs only on explicit spec clean, without prompting or guessing targets.
# Plain argv (no implicit shell); opt in with sh -c when needed. Repo list replaces global.
# clean: [make clean]

# Pre-commit — fast checks run by spec commit and the pre-commit hook
# (keep them cheap; the full suite stays in verify:)
# pre_commit: [ruff check, biome check, tsc --noEmit]

# Audit — non-gating health checks run on demand by spec audit. A non-zero
# exit reports a finding (WARN), never blocks a gate: vuln scans, drift,
# outdated deps, docs staleness.
# audit: [govulncheck ./..., spec drift]

# Probes — stream status output from the repo root only on explicit spec probe;
# no audit verdicts. Plain argv, no implicit shell; repo list replaces global.
# Nonzero exits and agent_timeout are informational; start errors fail the run.
# probes: [bun run scripts/status.ts, pm2 list]

# Terminal dashboard — a single command, not a list; repo value replaces global.
# spec tui runs it from the repo root on the current terminal with no implicit
# shell or timeout. An unset command fails with guidance; there is no fallback.
# tui: make dashboard

# Pre-apply skill hooks — run <skill>/pre-invoke.py before spec apply prompts
# (spec-ready ships as a managed global skill)
# pre_apply_skills: [spec-ready]

# Pre-accept skill hooks — run <skill>/pre-invoke.py before spec accept validation
# spec-ready checks readiness; red-team reviews feature and ADR designs
# pre_accept_skills: [spec-ready, red-team]

# Editor for spec edit / spec config edit (falls back to $EDITOR, then vi)
# editor: vim

# Persona — a shared development role from ~/.config/spec/personas/<name>.md,
# used in agent prompts when the repo has no .spec/role.md (which always wins)
# persona: senior-go   # see: spec persona

# Skills — a global baseline of library skills (~/.config/spec/skills/<name>/)
# enabled for every repo; repos can replace the list or add repo-owned
# skills under .spec/skills/
# skills: [token-efficiency]   # see: spec skill
# skill_agents: [devin]        # extra agents whose skill dirs are targets (agent: always counts)
# skill_targets: [.other/skills]   # extra install dirs beyond the agents' own
# skill_global_targets: [~/.claude/skills]   # extra user-level dirs for --global

# Releases — a VERSION file opts into version stamping: spec commit
# refreshes it and spec release tags v<stamp>; set false to manage it by hand
# version_stamp: true

# Viewer for spec view (default: built-in plain output; no $PAGER)
# viewer: "glow --style dark {file}"   # {file} = path; absent = appended
`

const RepoConfigTemplate = `version: 1

# Repo-level overrides. Global defaults live in ~/.config/spec/config.yml —
# any key here wins over the same key there.

# Base agent (opt-in; none disables the named base adapter)
# agent: claude        # claude | devin | gemini | codex | aider | opencode | amp | cline | vibe | freehand
# agent_cmd: mycli --flag {prompt}   # {prompt} = prompt arg; {prompt-file} = temp file; absent = stdin
# agent_env: [LANG, API_TOKEN=deploy_token]  # empty inherits the environment
# agent_timeout: 3600   # seconds
# commit_agent: false   # opt out of agent-written commit messages (default: on when an agent is configured)
# drift_review: ask   # ask | auto (apply rewrites) | none (skip post-apply review)
# acceptance_review: ask   # ask | auto (review after apply) | off (skip post-apply acceptance review)

# Optional class overrides. A class launch or explicit class environment starts
# with essentials. Set a class launch key to null to reset the entire class.
# design_agent: claude
# design_agent_cmd: mycli --model model-name {prompt}
# design_agent_env: [LANG, API_TOKEN=design_token]
# design_agent_timeout: 3600
# implementation_agent: codex
# implementation_agent_cmd: mycli --model model-name {prompt}
# implementation_agent_env: []
# implementation_agent_timeout: null

# Optional structured agent overlay. Flat keys above remain valid.
# agents:
#   design:
#     harness: freehand
#     model: gpt-6.1-terra
#     effort: medium
#   implementation:
#     harness: freehand
#     model: gpt-6.2-sol
#     effort: high

# Web
# web_host: 127.0.0.1   # use 0.0.0.0 to expose on all interfaces
# web_port: 8080

# Lifecycle
# statuses: [draft, proposed, accepted, implemented, deprecated, rejected]
# done_statuses: [deprecated, rejected]   # no longer valid: hidden on the board by default
# idea_statuses: [new, refined, discarded]   # lifecycle for inbox ideas

# Full verification — spec verify, post-apply, and spec commit --verify (no shell).
# verify: [go test ./..., spec validate, spec check]
# Optional mappings for spec verify <id> or --changed (see spec verify --help):
# verify:
#   - spec validate
#   - command: go test ./internal/parser/...
#     paths: ["internal/parser/**"]

# Cleanup — runs only on explicit spec clean, without prompting or guessing targets.
# Plain argv (no implicit shell); opt in with sh -c when needed. Repo list replaces global.
# clean: [make clean]

# Pre-commit — fast checks run by spec commit and the pre-commit hook
# (keep them cheap; the full suite stays in verify:)
# pre_commit: [ruff check, biome check, tsc --noEmit]

# Pre-apply skill hooks — run <skill>/pre-invoke.py before spec apply prompts
# (spec-ready ships as a managed global skill)
# pre_apply_skills: [spec-ready]

# Pre-accept skill hooks — run <skill>/pre-invoke.py before spec accept validation
# spec-ready checks readiness; red-team reviews feature and ADR designs
# pre_accept_skills: [spec-ready, red-team]

# Audit — non-gating health checks run on demand by spec audit. A non-zero
# exit reports a finding (WARN), never blocks a gate: vuln scans, drift,
# outdated deps, docs staleness.
# audit: [govulncheck ./..., spec drift]

# Probes — stream status output from the repo root only on explicit spec probe;
# no audit verdicts. Plain argv, no implicit shell; repo list replaces global.
# Nonzero exits and agent_timeout are informational; start errors fail the run.
# probes: [bun run scripts/status.ts, pm2 list]

# Terminal dashboard — a single command, not a list; repo value replaces global.
# spec tui runs it from the repo root on the current terminal with no implicit
# shell or timeout. An unset command fails with guidance; there is no fallback.
# tui: make dashboard

# Push — spec push and spec release run this instead of git push origin
# <ref>; {branch} = current branch, {ref} = the ref being pushed.
# Unparseable commands make the coverage gate check commits not on any remote.
# push_command: git push gitea {branch}
# push_on_commit: true   # spec commit pushes (via spec push) after committing

# Editor for spec edit / spec config edit (falls back to $EDITOR, then vi)
# editor: vim

# Persona — a shared development role from ~/.config/spec/personas/<name>.md,
# used in agent prompts when the repo has no .spec/role.md (which always wins)
# persona: senior-go   # see: spec persona

# Skills — library skills (~/.config/spec/skills/<name>/) enabled for this
# repo; repo-owned skills under .spec/skills/ need no entry here
# skills: [review]             # see: spec skill
# skill_agents: [devin]        # extra agents whose skill dirs are targets (agent: always counts)
# skill_targets: [.other/skills]   # extra install dirs beyond the agents' own

# Releases — a VERSION file opts into version stamping: spec commit
# refreshes it; set false to manage it by hand
# version_stamp: true
# release: false            # spec release requires this — tags v<stamp> on release

# Viewer for spec view (default: built-in plain output; no $PAGER)
# viewer: "glow --style dark {file}"   # {file} = path; absent = appended
`

// initGlobalConfig writes the annotated template; refuses to overwrite
// unless force is set.
func InitGlobalConfig(force bool) (string, error) {
	path := GlobalConfigPath()
	if path == "" {
		return "", fmt.Errorf("cannot determine home directory")
	}
	if _, err := os.Stat(path); err == nil && !force {
		return "", fmt.Errorf("%s already exists (use --force to regenerate)", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, []byte(GlobalConfigTemplate), 0o644)
}

// initRepoConfig writes .spec/config.yml from the annotated template;
// refuses to overwrite unless force is set.
func InitRepoConfig(root string, force bool) (string, error) {
	path := filepath.Join(root, configDir, "config.yml")
	if _, err := os.Stat(path); err == nil && !force {
		return "", fmt.Errorf("%s already exists (use --force to regenerate)", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, []byte(RepoConfigTemplate), 0o644)
}

// setConfigKey writes key: value into the repo's .spec/config.yml.
func SetConfigKey(root, key, value string) error {
	return SetConfigKeyIn(RepoConfigPath(root), key, value)
}

// setConfigKeyIn writes key: value into the config file at path, replacing
// the existing uncommented line for that key or dropping it when value is
// "". Commented-out lines mentioning the key are untouched.
func SetConfigKeyIn(path, key, value string) error {
	data, _ := os.ReadFile(path)
	var lines []string
	replaced := false
	original := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	for i := 0; i < len(original); i++ {
		line := original[i]
		k, _, found := strings.Cut(line, ":")
		indent, _ := configIndent(line)
		if found && strings.TrimSpace(k) == key && !strings.HasPrefix(strings.TrimSpace(line), "#") {
			if value != "" {
				lines = append(lines, line[:indent]+key+": "+value)
			}
			if scalarListKeys[key] || key == "verify" {
				original = dropListBlock(original, i, indent)
			}
			replaced = true
			continue
		}
		if line != "" || len(lines) > 0 {
			lines = append(lines, line)
		}
	}
	if !replaced && value != "" {
		lines = append(lines, key+": "+value)
	}
	return spec.WriteFileAtomic(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// editor resolves the configured editor: config key, then $EDITOR, then vi.
func (c Config) EditorCommand() string {
	if c.Editor != "" {
		return c.Editor
	}
	if e := os.Getenv("EDITOR"); e != "" {
		return e
	}
	return "vi"
}

// validStatus reports whether s is in the configured status list.
func (c Config) ValidStatus(s string) bool {
	for _, v := range c.Statuses {
		if v == s {
			return true
		}
	}
	return false
}

// Unquote strips one matching pair of surrounding quotes.
func Unquote(v string) string { return unquote(v) }

// ParseList parses a "[a, b, c]" config list value; nil when not a list.
func ParseList(v string) []string { return parseList(v) }
