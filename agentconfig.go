package main

import (
	"fmt"
	"strconv"
	"strings"
)

type agentClass string

const (
	baseAgent           agentClass = ""
	designAgent         agentClass = "design"
	implementationAgent agentClass = "implementation"
	defaultAgentTimeout            = 3600
)

type agentConfigFile struct {
	path string
	raw  map[string]string
}

type agentSetting struct {
	path, key, value string
}

func (s agentSetting) source() string {
	if s.key == "" {
		return "built-in default"
	}
	return s.path + " (" + s.key + ")"
}

func (s agentSetting) isNull() bool {
	return s.value == "null" || s.value == "~"
}

func (f agentConfigFile) setting(key string) agentSetting {
	if value, ok := f.raw[key]; ok {
		return agentSetting{f.path, key, value}
	}
	return agentSetting{}
}

func (c Config) agentSetting(key string) agentSetting {
	for _, f := range c.agentFiles {
		if s := f.setting(key); s.key != "" {
			return s
		}
	}
	return agentSetting{}
}

type agentSettings struct {
	name, command                     string
	grants                            []string
	minimal                           bool
	timeout                           int
	launch, environment, limit, reset agentSetting
}

func (s agentSetting) validateLaunch() error {
	if s.key != "" && !s.isNull() && strings.TrimSpace(unquote(s.value)) == "" {
		return fmt.Errorf("%s: expected a non-empty launch string", s.source())
	}
	return nil
}

// launchPair checks both siblings before choosing a command, an adapter, or a reset.
func launchPair(command, adapter agentSetting) (agentSetting, error) {
	for _, s := range []agentSetting{command, adapter} {
		if err := s.validateLaunch(); err != nil {
			return agentSetting{}, err
		}
	}
	for _, s := range []agentSetting{command, adapter} {
		if s.key != "" && !s.isNull() {
			return s, nil
		}
	}
	for _, s := range []agentSetting{command, adapter} {
		if s.isNull() {
			return s, nil
		}
	}
	return agentSetting{}, nil
}

func (s *agentSettings) selectLaunch(launch agentSetting) {
	s.launch = launch
	s.name, s.command = "none", ""
	if launch.key == "" || launch.isNull() {
		return
	}
	if strings.HasSuffix(launch.key, "_cmd") {
		s.command = unquote(launch.value)
	} else {
		s.name = unquote(launch.value)
	}
}

func (c Config) agentSettings(class agentClass) (agentSettings, error) {
	s := agentSettings{
		name: c.Agent, command: c.AgentCmd,
		grants: c.AgentEnv, minimal: len(c.AgentEnv) != 0, environment: c.agentSetting("agent_env"),
		timeout: c.AgentTimeout, limit: c.agentSetting("agent_timeout"),
	}
	var launch, env, limit agentSetting
	if class != baseAgent {
		prefix := string(class) + "_agent"
		for _, f := range c.agentFiles {
			var err error
			launch, err = launchPair(f.setting(prefix+"_cmd"), f.setting(prefix))
			if err != nil {
				return s, err
			}
			if launch.key != "" {
				break
			}
		}
		if launch.isNull() {
			s.reset = launch
			launch = agentSetting{}
		} else {
			env, limit = c.agentSetting(prefix+"_env"), c.agentSetting(prefix+"_timeout")
		}
	}
	switch {
	case launch.key != "":
		s.selectLaunch(launch)
		s.grants, s.minimal, s.environment = nil, true, agentSetting{}
	case env.key != "" || limit.key != "":
		s.selectLaunch(agentSetting{})
		for _, f := range c.agentFiles {
			base, err := launchPair(f.setting("agent_cmd"), f.setting("agent"))
			if err != nil {
				return s, err
			}
			if base.key != "" && !base.isNull() {
				s.selectLaunch(base)
				break
			}
		}
	default:
		// Base invocations and inherited classes retain the legacy per-key
		// merge, where the effective command wins over the effective adapter.
		command, adapter := c.agentSetting("agent_cmd"), c.agentSetting("agent")
		base, err := launchPair(command, adapter)
		if err != nil {
			return s, err
		}
		if base.key != "" {
			s.selectLaunch(base)
		}
	}
	if s.environment.isNull() {
		s.grants, s.minimal = nil, false
	}
	if env.key != "" {
		s.minimal, s.environment, s.grants = true, env, nil
		if !env.isNull() {
			if !strings.HasPrefix(env.value, "[") || !strings.HasSuffix(env.value, "]") {
				return s, fmt.Errorf("%s: expected an environment grant list", env.source())
			}
			s.grants = parseList(env.value)
		}
	}
	if limit.key != "" {
		s.limit = limit
		s.timeout = defaultAgentTimeout
		if !limit.isNull() {
			n, err := strconv.Atoi(limit.value)
			if err != nil || n <= 0 {
				return s, fmt.Errorf("%s: expected a positive timeout in seconds", limit.source())
			}
			s.timeout = n
		}
	} else if s.limit.key != "" && !s.limit.isNull() {
		if strings.TrimSpace(unquote(s.limit.value)) == "" {
			return s, fmt.Errorf("%s: expected a non-empty timeout", s.limit.source())
		}
		if n, err := strconv.Atoi(s.limit.value); err != nil || n <= 0 {
			s.limit = agentSetting{} // preserve the legacy fallback for invalid base timeouts
		}
	}
	return s, nil
}

func (c Config) describeAgentSettings(class agentClass) (string, error) {
	s, err := c.agentSettings(class)
	if err != nil {
		return "", err
	}
	prefix := "agent"
	if class != baseAgent {
		prefix = string(class) + "_agent"
	}
	name, command := s.name, "none"
	if s.launch.isNull() {
		name += " (reset by null)"
	}
	if s.command != "" {
		name, command = "custom command", "configured ("+s.launch.source()+")"
	}
	env := "inherit all"
	if s.minimal {
		var names []string
		for _, grant := range s.grants {
			name, _, _ := strings.Cut(unquote(grant), "=")
			if !envNamePattern.MatchString(name) {
				return "", fmt.Errorf("%s: expected NAME or NAME=secret_key", s.environment.source())
			}
			names = append(names, name)
		}
		env = "minimal"
		if len(names) != 0 {
			env += " + [" + strings.Join(names, ", ") + "]"
		}
	}
	if s.environment.isNull() {
		env += " (reset by null)"
	}
	timeout := s.limit.source()
	if s.limit.isNull() {
		timeout = "built-in default; reset by null at " + timeout
	}
	reset := ""
	if s.reset.key != "" {
		reset = fmt.Sprintf("%s: class settings reset by null\n", s.reset.source())
	}
	return fmt.Sprintf("%s%s: %s (%s)\n%s_cmd: %s\n%s_env: %s (%s)\n%s_timeout: %ds (%s)\n",
		reset, prefix, name, s.launch.source(), prefix, command, prefix, env, s.environment.source(), prefix, s.timeout, timeout), nil
}
