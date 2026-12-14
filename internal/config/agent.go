package config

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type AgentClass string

const (
	BaseAgent           AgentClass = ""
	DesignAgent         AgentClass = "design"
	ImplementationAgent AgentClass = "implementation"
	ReviewAgent         AgentClass = "review"
	DefaultAgentTimeout            = 3600
)

type AgentConfigFile struct {
	Path    string
	Raw     map[string]string
	Aliases map[string]string
	Lines   map[string]int
}

type AgentSetting struct {
	Path, Key, Value string
	Line             int
}

func (s AgentSetting) Source() string {
	if s.Key == "" {
		return "built-in default"
	}
	path := s.Path
	if s.Line > 0 && strings.HasPrefix(s.Key, "agents.") {
		path = fmt.Sprintf("%s:%d", path, s.Line)
	}
	return path + " (" + s.Key + ")"
}

func (s AgentSetting) IsNull() bool {
	return s.Value == "null" || s.Value == "~"
}

func (f AgentConfigFile) setting(key string) AgentSetting {
	if value, ok := f.Raw[key]; ok {
		display := key
		if alias := f.Aliases[key]; alias != "" {
			display = alias
		}
		return AgentSetting{Path: f.Path, Key: display, Value: value, Line: f.Lines[key]}
	}
	return AgentSetting{}
}

func (c Config) AgentSetting(key string) AgentSetting {
	for _, f := range c.AgentFiles {
		if s := f.setting(key); s.Key != "" {
			return s
		}
	}
	return AgentSetting{}
}

type AgentSettings struct {
	Name, Command                     string
	Grants                            []string
	Minimal                           bool
	Timeout                           int
	Model, Effort                     string
	ModelSetting, EffortSetting       AgentSetting
	Launch, Environment, Limit, Reset AgentSetting
}

func (s AgentSetting) ValidateLaunch() error {
	if s.Key != "" && !s.IsNull() && strings.TrimSpace(unquote(s.Value)) == "" {
		return fmt.Errorf("%s: expected a non-empty launch string", s.Source())
	}
	return nil
}

// LaunchPair checks both siblings before choosing a command, an adapter, or a reset.
func LaunchPair(command, adapter AgentSetting) (AgentSetting, error) {
	for _, s := range []AgentSetting{command, adapter} {
		if err := s.ValidateLaunch(); err != nil {
			return AgentSetting{}, err
		}
	}
	for _, s := range []AgentSetting{command, adapter} {
		if s.Key != "" && !s.IsNull() {
			return s, nil
		}
	}
	for _, s := range []AgentSetting{command, adapter} {
		if s.IsNull() {
			return s, nil
		}
	}
	return AgentSetting{}, nil
}

func (s *AgentSettings) SelectLaunch(launch AgentSetting) {
	s.Launch = launch
	s.Name, s.Command = "none", ""
	if launch.Key == "" || launch.IsNull() {
		return
	}
	if strings.HasSuffix(launch.Key, "_cmd") || strings.HasSuffix(launch.Key, ".cmd") {
		s.Command = unquote(launch.Value)
	} else {
		s.Name = unquote(launch.Value)
	}
}

func StructuredClassName(class AgentClass) string {
	if class == BaseAgent {
		return "base"
	}
	return string(class)
}

func (c Config) StructuredAgentOption(class AgentClass, field string) AgentSetting {
	key := "agents." + StructuredClassName(class) + "." + field
	if class != BaseAgent {
		if s := c.AgentSetting(key); s.Key != "" {
			return s
		}
		key = "agents.base." + field
	}
	return c.AgentSetting(key)
}

func StructuredOptionValue(setting AgentSetting, label string) (string, error) {
	if setting.Key == "" || setting.IsNull() {
		return "", nil
	}
	value := strings.TrimSpace(unquote(setting.Value))
	if value == "" {
		return "", fmt.Errorf("%s: expected a non-empty %s", setting.Source(), label)
	}
	return value, nil
}

func (c Config) resolveStructuredAgentOptions(class AgentClass, s *AgentSettings) error {
	var err error
	s.ModelSetting = c.StructuredAgentOption(class, "model")
	s.Model, err = StructuredOptionValue(s.ModelSetting, "model")
	if err != nil {
		return err
	}
	s.EffortSetting = c.StructuredAgentOption(class, "effort")
	s.Effort, err = StructuredOptionValue(s.EffortSetting, "effort")
	if err != nil {
		return err
	}
	if s.Command == "" && (s.Name == "" || s.Name == "none") {
		if s.Model != "" {
			return fmt.Errorf("%s: model requires a named harness", s.ModelSetting.Source())
		}
		if s.Effort != "" {
			return fmt.Errorf("%s: effort requires a named harness", s.EffortSetting.Source())
		}
	}
	if s.Command != "" {
		if s.Model != "" {
			return fmt.Errorf("%s: model cannot be injected into a custom command; add the harness flag to the command or reset the inherited value with null", s.ModelSetting.Source())
		}
		if s.Effort != "" {
			return fmt.Errorf("%s: effort cannot be injected into a custom command; add the harness flag to the command or reset the inherited value with null", s.EffortSetting.Source())
		}
	}
	return nil
}

func (c Config) AgentSettings(class AgentClass) (AgentSettings, error) {
	if err := c.ConfigError(); err != nil {
		return AgentSettings{}, err
	}
	s := AgentSettings{
		Name: c.Agent, Command: c.AgentCmd,
		Grants: c.AgentEnv, Minimal: len(c.AgentEnv) != 0, Environment: c.AgentSetting("agent_env"),
		Timeout: c.AgentTimeout, Limit: c.AgentSetting("agent_timeout"),
	}
	var launch, env, limit AgentSetting
	if class != BaseAgent {
		prefix := string(class) + "_agent"
		for _, f := range c.AgentFiles {
			var err error
			launch, err = LaunchPair(f.setting(prefix+"_cmd"), f.setting(prefix))
			if err != nil {
				return s, err
			}
			if launch.Key != "" {
				break
			}
		}
		if launch.IsNull() {
			s.Reset = launch
			launch = AgentSetting{}
		} else {
			env, limit = c.AgentSetting(prefix+"_env"), c.AgentSetting(prefix+"_timeout")
		}
	}
	switch {
	case launch.Key != "":
		s.SelectLaunch(launch)
		s.Grants, s.Minimal, s.Environment = nil, true, AgentSetting{}
	case env.Key != "" || limit.Key != "":
		s.SelectLaunch(AgentSetting{})
		for _, f := range c.AgentFiles {
			base, err := LaunchPair(f.setting("agent_cmd"), f.setting("agent"))
			if err != nil {
				return s, err
			}
			if base.Key != "" && !base.IsNull() {
				s.SelectLaunch(base)
				break
			}
		}
	default:
		// Base invocations and inherited classes retain the legacy per-key
		// merge, where the effective command wins over the effective adapter.
		command, adapter := c.AgentSetting("agent_cmd"), c.AgentSetting("agent")
		base, err := LaunchPair(command, adapter)
		if err != nil {
			return s, err
		}
		if base.Key != "" {
			s.SelectLaunch(base)
		}
	}
	if s.Environment.IsNull() {
		s.Grants, s.Minimal = nil, false
	}
	if env.Key != "" {
		s.Minimal, s.Environment, s.Grants = true, env, nil
		if !env.IsNull() {
			if !strings.HasPrefix(env.Value, "[") || !strings.HasSuffix(env.Value, "]") {
				return s, fmt.Errorf("%s: expected an environment grant list", env.Source())
			}
			s.Grants = parseList(env.Value)
		}
	}
	if limit.Key != "" {
		s.Limit = limit
		s.Timeout = DefaultAgentTimeout
		if !limit.IsNull() {
			n, err := strconv.Atoi(limit.Value)
			if err != nil || n <= 0 {
				return s, fmt.Errorf("%s: expected a positive timeout in seconds", limit.Source())
			}
			s.Timeout = n
		}
	} else if s.Limit.Key != "" && !s.Limit.IsNull() {
		if strings.TrimSpace(unquote(s.Limit.Value)) == "" {
			return s, fmt.Errorf("%s: expected a non-empty timeout", s.Limit.Source())
		}
		if n, err := strconv.Atoi(s.Limit.Value); err != nil || n <= 0 {
			s.Limit = AgentSetting{} // preserve the legacy fallback for invalid base timeouts
		}
	}
	if err := c.resolveStructuredAgentOptions(class, &s); err != nil {
		return s, err
	}
	return s, nil
}

func describeStructuredAgentOption(value string, setting AgentSetting) string {
	if setting.Key == "" {
		return "none (built-in default)"
	}
	if setting.IsNull() {
		return "none (reset by null at " + setting.Source() + ")"
	}
	return value + " (" + setting.Source() + ")"
}

func (c Config) describeAgentSettings(class AgentClass) (string, error) {
	s, err := c.AgentSettings(class)
	if err != nil {
		return "", err
	}
	prefix := "agents." + StructuredClassName(class)
	name, command := s.Name, "none"
	if s.Launch.IsNull() {
		name += " (reset by null)"
	}
	if s.Command != "" {
		name, command = "custom command", "configured ("+s.Launch.Source()+")"
	}
	env := "inherit all"
	if s.Minimal {
		var names []string
		for _, grant := range s.Grants {
			name, _, _ := strings.Cut(unquote(grant), "=")
			if !envNamePattern.MatchString(name) {
				return "", fmt.Errorf("%s: expected NAME or NAME=secret_key", s.Environment.Source())
			}
			names = append(names, name)
		}
		env = "minimal"
		if len(names) != 0 {
			env += " + [" + strings.Join(names, ", ") + "]"
		}
	}
	if s.Environment.IsNull() {
		env += " (reset by null)"
	}
	timeout := s.Limit.Source()
	if s.Limit.IsNull() {
		timeout = "built-in default; reset by null at " + timeout
	}
	reset := ""
	if s.Reset.Key != "" {
		reset = fmt.Sprintf("%s: class settings reset by null\n", s.Reset.Source())
	}
	return fmt.Sprintf("%s%s.harness: %s (%s)\n%s.cmd: %s\n%s.env: %s (%s)\n%s.timeout: %ds (%s)\n%s.model: %s\n%s.effort: %s\n",
		reset, prefix, name, s.Launch.Source(), prefix, command, prefix, env, s.Environment.Source(), prefix, s.Timeout, timeout,
		prefix, describeStructuredAgentOption(s.Model, s.ModelSetting), prefix, describeStructuredAgentOption(s.Effort, s.EffortSetting)), nil
}
