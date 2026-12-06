package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config is loaded from .spec/config.yml (flat "key: value" lines, "#" comments).
type Config struct {
	Agent          string   // none | adapter name
	AgentCmd       string   // custom command; {prompt} is replaced by the prompt, {prompt-file} by a temp file holding it, else prompt goes to stdin
	AgentEnv       []string // pass-through names and NAME=secret_key grants
	AgentTimeout   int      // seconds
	WebPort        int      // default port for `spec web`
	WebHost        string   // bind address for `spec web` (127.0.0.1 or 0.0.0.0)
	Statuses       []string // valid spec statuses
	DoneStatuses   []string // statuses that count as finished (hidden on the board by default)
	IdeaStatuses   []string // valid statuses for inbox ideas (type idea)
	Viewer         string   // external renderer for spec view; empty uses built-in output
	Editor         string   // editor command for `spec config edit`
	Verify         []string // commands run by spec verify
	PushCommand    string   // custom push command template ({branch}, {ref} placeholders); empty = git push origin <ref>
	PushOnCommit   bool     // spec commit pushes after a successful commit (repo-only — push policy is clone state)
	Build          []string // build commands run by spec build
	Deploy         []string // deploy pipeline run by spec deploy
	PreCommit      []string // cheap checks run by spec commit / spec precheck
	PreApplySkills []string // skills whose pre-invoke.py hooks run before spec apply prompts
	Persona        string   // name of a ~/.config/spec/personas/<name>.md used as the role when .spec/role.md is unset
	VersionStamp   bool     // spec commit refreshes VERSION (opt-in by the file's presence); spec release stamps + tags
	Release        bool     // spec release allowed — VERSION opts into stamping, this opts into tagging
	CommitAgent    bool     // spec commit asks a configured agent for the message by default (--no-agent or commit_agent: false disables)
	Skills         []string // library skills (~/.config/spec/skills/<name>/) enabled for this repo
	SkillTargets   []string // agent skill dirs installed copies are generated into
	SkillAgents    []string // additional agents whose skill dirs join the targets

	agentFiles [2]agentConfigFile // repository first, then global
}

var (
	defaultStatuses = []string{"draft", "proposed", "accepted", "implemented", "deprecated", "rejected"}
	// implemented is deliberately not "done": an implemented spec is the
	// living description of the system (ADR-003)
	defaultDoneStatuses = []string{"deprecated", "rejected"}
	defaultIdeaStatuses = []string{"new", "refined", "discarded"}
)

func defaultConfig() Config {
	return Config{Agent: "none", AgentTimeout: defaultAgentTimeout, WebPort: 8080, WebHost: "127.0.0.1",
		VersionStamp: true, CommitAgent: true,
		Statuses: defaultStatuses, DoneStatuses: defaultDoneStatuses, IdeaStatuses: defaultIdeaStatuses}
}

// statusesFor returns the status list that applies to a spec type: ideas
// have their own lifecycle, everything else uses statuses.
func (c Config) statusesFor(specType string) []string {
	if specType == "idea" {
		return c.IdeaStatuses
	}
	return c.Statuses
}

// validStatusFor reports whether status is valid for a spec of specType.
func (c Config) validStatusFor(specType, status string) bool {
	for _, v := range c.statusesFor(specType) {
		if v == status {
			return true
		}
	}
	return false
}

// isDone reports whether status counts as finished work.
func (c Config) isDone(status string) bool {
	for _, s := range c.DoneStatuses {
		if s == status {
			return true
		}
	}
	return false
}

// globalConfigPath is the user-level config; repo .spec/config.yml overrides it.
func globalConfigPath() string {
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
func parseConfigFile(path string) map[string]string {
	out := map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		// strip inline comments ("key: value  # note")
		if i := strings.Index(v, " #"); i >= 0 {
			v = v[:i]
		}
		out[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return out
}

// unquote strips one matching pair of outer quotes, keeping inner quotes
// (e.g. agent_cmd: "mycli --model 'gpt 5' {prompt}") intact.
func unquote(v string) string {
	if n := len(v); n >= 2 && (v[0] == '"' || v[0] == '\'') && v[n-1] == v[0] {
		return v[1 : n-1]
	}
	return v
}

// parseList parses a "[a, b, c]" config list value; nil when not a list.
// Items may be single- or double-quoted (agents and YAML users write
// ["cmd -flag", …]): commas inside quotes don't split, and one pair of
// matching surrounding quotes is stripped.
func parseList(v string) []string {
	if !strings.HasPrefix(v, "[") || !strings.HasSuffix(v, "]") {
		return nil
	}
	var list []string
	var cur strings.Builder
	var quote rune
	flush := func() {
		if item := unquote(strings.TrimSpace(cur.String())); item != "" {
			list = append(list, item)
		}
		cur.Reset()
	}
	for _, r := range v[1 : len(v)-1] {
		switch {
		case quote != 0:
			cur.WriteRune(r)
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
			cur.WriteRune(r)
		case r == ',':
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return list
}

// loadConfig merges the global config (~/.config/spec/config.yml) with the
// repo's .spec/config.yml; repo keys win — except skills:, which unions
// (a repo's entries extend the global baseline rather than replacing it).
func loadConfig(root string) Config {
	cfg := defaultConfig()
	globalPath := globalConfigPath()
	cfg.agentFiles[1] = agentConfigFile{globalPath, parseConfigFile(globalPath)}
	if root != "" {
		repoPath := repoConfigPath(root)
		cfg.agentFiles[0] = agentConfigFile{repoPath, parseConfigFile(repoPath)}
	}
	repoRaw, globalRaw := cfg.agentFiles[0].raw, cfg.agentFiles[1].raw
	raw := map[string]string{}
	for k, v := range globalRaw {
		raw[k] = v
	}
	for k, v := range repoRaw {
		raw[k] = v
	}
	for _, k := range configKeys {
		if k.set == nil {
			continue // applied elsewhere (agent classes, skills union, skill_global_targets)
		}
		src := raw
		if k.repoOnly {
			src = repoRaw
		}
		if v, ok := src[k.name]; ok {
			k.set(&cfg, v)
		}
	}
	cfg.Skills = unionStrings(parseList(globalRaw["skills"]), parseList(repoRaw["skills"]))
	return cfg
}

// configKey is one supported config.yml key: its merge scope, a one-line
// doc for `spec config keys`, and the setter loadConfig applies when the
// key is present. The registry drives both parsing and documentation so
// a key can't exist in one place without the other (FEAT-043).
type configKey struct {
	name     string
	scope    string // global+repo | repo | global | union — shown by spec config keys
	repoOnly bool   // read only from the repo file — a global value is ignored
	doc      string
	set      func(*Config, string) // nil = documented here, applied elsewhere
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

var configKeys = []configKey{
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
	{"statuses", "global+repo", false, "valid spec statuses",
		listSetter(func(c *Config) *[]string { return &c.Statuses })},
	{"done_statuses", "global+repo", false, "statuses counting as finished (hidden on the web board)",
		listSetter(func(c *Config) *[]string { return &c.DoneStatuses })},
	{"idea_statuses", "global+repo", false, "inbox idea lifecycle statuses",
		listSetter(func(c *Config) *[]string { return &c.IdeaStatuses })},
	{"verify", "global+repo", false, "checks run by spec verify, after spec apply, spec commit --verify",
		listSetter(func(c *Config) *[]string { return &c.Verify })},
	{"pre_commit", "global+repo", false, "fast checks run by spec commit, spec precheck, the pre-commit hook",
		listSetter(func(c *Config) *[]string { return &c.PreCommit })},
	{"pre_apply_skills", "global+repo", false, "skills whose pre-invoke.py hooks run before spec apply prompts",
		listSetter(func(c *Config) *[]string { return &c.PreApplySkills })},
	{"build", "global+repo", false, "build commands run by spec build",
		listSetter(func(c *Config) *[]string { return &c.Build })},
	{"deploy", "global+repo", false, "deploy pipeline run by spec deploy — stops on first failure",
		listSetter(func(c *Config) *[]string { return &c.Deploy })},
	{"skill_targets", "global+repo", false, "extra repo dirs skills install into — the agent's dir and skill_agents dirs are always targets",
		listSetter(func(c *Config) *[]string { return &c.SkillTargets })},
	{"skill_agents", "global+repo", false, "agents whose skill dirs are install targets (claude, devin, codex, ...) — repo list replaces global",
		listSetter(func(c *Config) *[]string { return &c.SkillAgents })},
	{"skills", "union", false, "library skills enabled — global baseline ∪ repo list", nil},
	{"persona", "global+repo", false, "persona from ~/.config/spec/personas/ used as this repo's role",
		func(c *Config, v string) { c.Persona = strings.Trim(v, `"'`) }},
	{"commit_agent", "global+repo", false, "agent writes spec commit messages by default",
		func(c *Config, v string) { c.CommitAgent = notFalsey(v) }},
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
	{"skill_global_targets", "global", false, "user-level skill install dirs for --global (default: agent's dir, else both) — parsed in skill.go", nil},
}

// repoConfigPath is the repo's .spec/config.yml.
func repoConfigPath(root string) string {
	return filepath.Join(root, configDir, "config.yml")
}

// configFileSkills returns the skills: list of one config file.
func configFileSkills(path string) []string {
	return parseList(parseConfigFile(path)["skills"])
}

func unionStrings(a, b []string) []string {
	out := append([]string{}, a...)
	for _, s := range b {
		if !contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func (c Config) String() string {
	report, _ := c.report()
	return report
}

func (c Config) report() (string, error) {
	var agents strings.Builder
	var firstErr error
	for _, class := range []agentClass{baseAgent, designAgent, implementationAgent} {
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
	return agents.String() + fmt.Sprintf("web_host: %s\nweb_port: %d\neditor: %s\nviewer: %s\npersona: %s\nskills: [%s]\nskill_agents: [%s]\nskill_targets: [%s]\nstatuses: [%s]\ndone_statuses: [%s]\nidea_statuses: [%s]\nverify: [%s]\npre_commit: [%s]\npre_apply_skills: [%s]\nbuild: [%s]\ndeploy: [%s]\npush_command: %s\npush_on_commit: %t\nversion_stamp: %t\nrelease: %t\ncommit_agent: %t",
		c.WebHost, c.WebPort, c.editor(), c.Viewer, c.Persona,
		strings.Join(c.Skills, ", "), strings.Join(c.SkillAgents, ", "), strings.Join(c.SkillTargets, ", "),
		strings.Join(c.Statuses, ", "), strings.Join(c.DoneStatuses, ", "),
		strings.Join(c.IdeaStatuses, ", "), strings.Join(c.Verify, ", "), strings.Join(c.PreCommit, ", "), strings.Join(c.PreApplySkills, ", "), strings.Join(c.Build, ", "), strings.Join(c.Deploy, ", "), c.PushCommand, c.PushOnCommit, c.VersionStamp, c.Release, c.CommitAgent), firstErr
}

const globalConfigTemplate = `# Global defaults for all spec-managed repositories.
# Repo-level .spec/config.yml overrides these per-key.

# Base agent (opt-in; none disables the named base adapter)
# agent: claude        # claude | devin | gemini | codex | aider | opencode | amp | cline | vibe | freehand
# agent_cmd: mycli --flag {prompt}   # {prompt} = prompt arg; {prompt-file} = temp file; absent = stdin
# agent_env: [LANG, API_TOKEN=deploy_token]  # empty inherits the environment
# agent_timeout: 3600   # seconds
# commit_agent: false   # opt out of agent-written commit messages (default: on when an agent is configured)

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

# Web
# web_host: 127.0.0.1  # use 0.0.0.0 to expose on all interfaces
# web_port: 8080

# Lifecycle
# statuses: [draft, proposed, accepted, implemented, deprecated, rejected]
# done_statuses: [deprecated, rejected]   # no longer valid: hidden on the board by default
# idea_statuses: [new, refined, discarded]   # lifecycle for inbox ideas

# Verification — run by spec verify and after spec apply (no shell; quotes group args)
# verify: [go test ./..., spec validate, spec check]

# Pre-commit — fast checks run by spec commit and the pre-commit hook
# (keep them cheap; the full suite stays in verify:)
# pre_commit: [ruff check, biome check, tsc --noEmit]

# Pre-apply skill hooks — run <skill>/pre-invoke.py before spec apply prompts
# (spec-ready ships as a managed global skill)
# pre_apply_skills: [spec-ready]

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
# skill_global_targets: [~/.claude/skills, ~/.config/devin/skills]   # extra user-level dirs for --global

# Releases — a VERSION file opts into version stamping: spec commit
# refreshes it and spec release tags v<stamp>; set false to manage it by hand
# version_stamp: true

# Viewer for spec view (default: built-in plain output; no $PAGER)
# viewer: "glow --style dark {file}"   # {file} = path; absent = appended
`

const repoConfigTemplate = `version: 1

# Repo-level overrides. Global defaults live in ~/.config/spec/config.yml —
# any key here wins over the same key there.

# Base agent (opt-in; none disables the named base adapter)
# agent: claude        # claude | devin | gemini | codex | aider | opencode | amp | cline | vibe | freehand
# agent_cmd: mycli --flag {prompt}   # {prompt} = prompt arg; {prompt-file} = temp file; absent = stdin
# agent_env: [LANG, API_TOKEN=deploy_token]  # empty inherits the environment
# agent_timeout: 3600   # seconds
# commit_agent: false   # opt out of agent-written commit messages (default: on when an agent is configured)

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

# Web
# web_host: 127.0.0.1   # use 0.0.0.0 to expose on all interfaces
# web_port: 8080

# Lifecycle
# statuses: [draft, proposed, accepted, implemented, deprecated, rejected]
# done_statuses: [deprecated, rejected]   # no longer valid: hidden on the board by default
# idea_statuses: [new, refined, discarded]   # lifecycle for inbox ideas

# Verification — run by spec verify and after spec apply (no shell; quotes group args)
# verify: [go test ./..., spec validate, spec check]

# Pre-commit — fast checks run by spec commit and the pre-commit hook
# (keep them cheap; the full suite stays in verify:)
# pre_commit: [ruff check, biome check, tsc --noEmit]

# Pre-apply skill hooks — run <skill>/pre-invoke.py before spec apply prompts
# (spec-ready ships as a managed global skill)
# pre_apply_skills: [spec-ready]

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
func initGlobalConfig(force bool) (string, error) {
	path := globalConfigPath()
	if path == "" {
		return "", fmt.Errorf("cannot determine home directory")
	}
	if _, err := os.Stat(path); err == nil && !force {
		return "", fmt.Errorf("%s already exists (use --force to regenerate)", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, []byte(globalConfigTemplate), 0o644)
}

// initRepoConfig writes .spec/config.yml from the annotated template;
// refuses to overwrite unless force is set.
func initRepoConfig(root string, force bool) (string, error) {
	path := filepath.Join(root, configDir, "config.yml")
	if _, err := os.Stat(path); err == nil && !force {
		return "", fmt.Errorf("%s already exists (use --force to regenerate)", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, []byte(repoConfigTemplate), 0o644)
}

// setConfigKey writes key: value into the repo's .spec/config.yml.
func setConfigKey(root, key, value string) error {
	return setConfigKeyIn(repoConfigPath(root), key, value)
}

// setConfigKeyIn writes key: value into the config file at path, replacing
// the existing uncommented line for that key or dropping it when value is
// "". Commented-out lines mentioning the key are untouched.
func setConfigKeyIn(path, key, value string) error {
	data, _ := os.ReadFile(path)
	var lines []string
	replaced := false
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		k, _, found := strings.Cut(line, ":")
		if found && strings.TrimSpace(k) == key && !strings.HasPrefix(strings.TrimSpace(line), "#") {
			if value != "" {
				lines = append(lines, key+": "+value)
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
	return writeFileAtomic(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// editor resolves the configured editor: config key, then $EDITOR, then vi.
func (c Config) editor() string {
	if c.Editor != "" {
		return c.Editor
	}
	if e := os.Getenv("EDITOR"); e != "" {
		return e
	}
	return "vi"
}

// validStatus reports whether s is in the configured status list.
func (c Config) validStatus(s string) bool {
	for _, v := range c.Statuses {
		if v == s {
			return true
		}
	}
	return false
}
