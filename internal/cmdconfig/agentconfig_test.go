package cmdconfig

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/testutil"
)

func TestAgentClassResolution(t *testing.T) {
	const base = "agent_cmd: base-command\nagent_env: [BASE]\nagent_timeout: 42\ncommit_agent: false\n"
	const design = "design_agent_cmd: global-design\ndesign_agent_env: [GLOBAL]\ndesign_agent_timeout: 17\n"
	tests := []struct {
		label, repo, global string
		name, cmd           string
		grants              []string
		minimal             bool
		timeout             int
	}{
		{"legacy base merge", "agent: codex\n", base, "none", "base-command", []string{"BASE"}, true, 42},
		{"omitted class", "", base, "none", "base-command", []string{"BASE"}, true, 42},
		{"inherit global class", "", base + design, "none", "global-design", []string{"GLOBAL"}, true, 17},
		{"repo adapter beats global command; global fields inherit", "design_agent: codex\n", base + design, "codex", "", []string{"GLOBAL"}, true, 17},
		{"command wins within pair", "design_agent: codex\ndesign_agent_cmd: repo-design\n", base + design, "none", "repo-design", []string{"GLOBAL"}, true, 17},
		{"null with live sibling", "design_agent: codex\ndesign_agent_cmd: null\n", base + design, "codex", "", []string{"GLOBAL"}, true, 17},
		{"reset class", "design_agent: null\ndesign_agent_timeout: 3\n", base + design, "none", "base-command", []string{"BASE"}, true, 42},
		{"replace grants and timeout", "design_agent_env: [REPO]\ndesign_agent_timeout: 7\n", base + design, "none", "global-design", []string{"REPO"}, true, 7},
		{"empty grants and timeout reset", "design_agent_env: []\ndesign_agent_timeout: null\n", base + design, "none", "global-design", nil, true, config.DefaultAgentTimeout},
		{"null grants", "design_agent_env: null\n", base + design, "none", "global-design", nil, true, 17},
		{"class launch without grants", "design_agent: codex\n", base, "codex", "", nil, true, 42},
		{"field overrides with base pair", "agent: codex\ndesign_agent_env: [REPO]\n", base, "codex", "", []string{"REPO"}, true, 42},
		{"class launcher default", "design_agent: codex\n", "", "codex", "", nil, true, config.DefaultAgentTimeout},
		{"legacy empty grants", "", "agent_cmd: base-command\nagent_env: []\n", "none", "base-command", nil, false, config.DefaultAgentTimeout},
	}
	for _, tc := range tests {
		t.Run(tc.label, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			testutil.WriteAgentConfigs(t, st, tc.repo, tc.global)
			cfg := config.LoadConfig(st.Root)
			s, err := cfg.AgentSettings(config.DesignAgent)
			if err != nil {
				t.Fatal(err)
			}
			if s.Name != tc.name || s.Command != tc.cmd || !reflect.DeepEqual(s.Grants, tc.grants) || s.Minimal != tc.minimal || s.Timeout != tc.timeout {
				t.Fatalf("unexpected settings: %+v", s)
			}
			if strings.Contains(tc.global, "commit_agent: false") && cfg.CommitAgent {
				t.Fatal("commit_agent false was ignored")
			}
		})
	}
}

func TestAgentClassConfigErrors(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"design_agent", "'  '"}, {"design_agent_cmd", ""},
		{"design_agent_timeout", "\"\""}, {"design_agent_timeout", "-7"},
		{"implementation_agent_cmd", "' '"}, {"implementation_agent_timeout", ""},
		{"agent_cmd", "''"}, {"agent_timeout", ""},
	} {
		t.Run(tc.key+tc.value, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			testutil.WriteAgentConfigs(t, st, "", tc.key+": "+tc.value+"\n")
			err := CmdConfig(io.Discard, io.Discard, nil)
			if err == nil || !strings.Contains(err.Error(), config.GlobalConfigPath()) || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("missing file and key in error: %v", err)
			}
		})
	}
}

func TestAgentClassConfigReporting(t *testing.T) {
	for _, tc := range []struct{ name, repo, global, want string }{
		{
			name: "flat",
			repo: `design_agent: null
implementation_agent_env: [TOKEN=hidden_secret_key]
implementation_agent_timeout: null
`,
			global: `agent_cmd: base_command_contents
agent_env: [PUBLIC]
agent_timeout: 23
design_agent_cmd: design_command_contents
implementation_agent_cmd: implementation_command_contents
`,
			want: `agents.base.harness: custom command ($global (agent_cmd))
agents.base.cmd: configured ($global (agent_cmd))
agents.base.env: minimal + [PUBLIC] ($global (agent_env))
agents.base.timeout: 23s ($global (agent_timeout))
agents.base.model: none (built-in default)
agents.base.effort: none (built-in default)
$repo (design_agent): class settings reset by null
agents.design.harness: custom command ($global (agent_cmd))
agents.design.cmd: configured ($global (agent_cmd))
agents.design.env: minimal + [PUBLIC] ($global (agent_env))
agents.design.timeout: 23s ($global (agent_timeout))
agents.design.model: none (built-in default)
agents.design.effort: none (built-in default)
agents.implementation.harness: custom command ($global (implementation_agent_cmd))
agents.implementation.cmd: configured ($global (implementation_agent_cmd))
agents.implementation.env: minimal + [TOKEN] ($repo (implementation_agent_env))
agents.implementation.timeout: 3600s (built-in default; reset by null at $repo (implementation_agent_timeout))
agents.implementation.model: none (built-in default)
agents.implementation.effort: none (built-in default)`,
		},
		{
			name: "structured",
			repo: `agents:
  design:
    model: design-model
  implementation:
    cmd: structured_command_contents
    env: null
    timeout: 42
    model: null
    effort: null
`,
			global: `agents:
  base:
    harness: freehand
    env: [PUBLIC]
    model: base-model
    effort: high
`,
			want: `agents.base.harness: freehand ($global:3 (agents.base.harness))
agents.base.cmd: none
agents.base.env: minimal + [PUBLIC] ($global:4 (agents.base.env))
agents.base.timeout: 3600s (built-in default)
agents.base.model: base-model ($global:5 (agents.base.model))
agents.base.effort: high ($global:6 (agents.base.effort))
agents.design.harness: freehand ($global:3 (agents.base.harness))
agents.design.cmd: none
agents.design.env: minimal + [PUBLIC] ($global:4 (agents.base.env))
agents.design.timeout: 3600s (built-in default)
agents.design.model: design-model ($repo:3 (agents.design.model))
agents.design.effort: high ($global:6 (agents.base.effort))
agents.implementation.harness: custom command ($repo:5 (agents.implementation.cmd))
agents.implementation.cmd: configured ($repo:5 (agents.implementation.cmd))
agents.implementation.env: minimal (reset by null) ($repo:6 (agents.implementation.env))
agents.implementation.timeout: 42s ($repo:7 (agents.implementation.timeout))
agents.implementation.model: none (reset by null at $repo:8 (agents.implementation.model))
agents.implementation.effort: none (reset by null at $repo:9 (agents.implementation.effort))`,
		},
		{
			name: "mixed",
			repo: `agent_timeout: 48
agents:
  base:
    harness: freehand
  design:
    harness: null
`,
			global: `agent: codex
agents:
  base:
    timeout: 51
    model: shared-model
    effort: medium
  design:
    harness: codex
`,
			want: `agents.base.harness: freehand ($repo:4 (agents.base.harness))
agents.base.cmd: none
agents.base.env: inherit all (built-in default)
agents.base.timeout: 48s ($repo (agent_timeout))
agents.base.model: shared-model ($global:5 (agents.base.model))
agents.base.effort: medium ($global:6 (agents.base.effort))
$repo:6 (agents.design.harness): class settings reset by null
agents.design.harness: freehand ($repo:4 (agents.base.harness))
agents.design.cmd: none
agents.design.env: inherit all (built-in default)
agents.design.timeout: 48s ($repo (agent_timeout))
agents.design.model: shared-model ($global:5 (agents.base.model))
agents.design.effort: medium ($global:6 (agents.base.effort))
agents.implementation.harness: freehand ($repo:4 (agents.base.harness))
agents.implementation.cmd: none
agents.implementation.env: inherit all (built-in default)
agents.implementation.timeout: 48s ($repo (agent_timeout))
agents.implementation.model: shared-model ($global:5 (agents.base.model))
agents.implementation.effort: medium ($global:6 (agents.base.effort))`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			testutil.WriteAgentConfigs(t, st, tc.repo, tc.global)
			t.Setenv("TOKEN", "hidden_token_value")
			var out bytes.Buffer
			if err := CmdConfig(&out, io.Discard, nil); err != nil {
				t.Fatal(err)
			}
			// Compare the entire agent section, including reset notices, to catch
			// extra rows (such as legacy labels) as well as missing or wrong rows.
			_, body, _ := strings.Cut(out.String(), "\n") // skip the global config header
			got, _, found := strings.Cut(body, "\nweb_host:")
			want := strings.NewReplacer("$repo", config.RepoConfigPath(st.Root), "$global", config.GlobalConfigPath()).Replace(tc.want)
			if !found || got != want {
				t.Errorf("agent report:\n%s\n\nwant:\n%s", got, want)
			}
			for _, secret := range []string{"base_command_contents", "design_command_contents", "implementation_command_contents", "structured_command_contents", "hidden_token_value", "hidden_secret_key"} {
				if strings.Contains(out.String(), secret) {
					t.Errorf("config printed %q", secret)
				}
			}
		})
	}
}

func TestAgentClassTimeoutEnforced(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell harness")
	}
	st := testutil.SetupFiles(t)
	testutil.WriteAgentConfigs(t, st, "design_agent_cmd: sh -c 'exec sleep 10'\ndesign_agent_timeout: 1\nagent_timeout: 42\n", "")
	cfg := config.LoadConfig(st.Root)
	ag, err := agent.ResolveFor(cfg, config.DesignAgent)
	if err != nil || ag == nil {
		t.Fatalf("resolve agent: %v", err)
	}
	_, err = ag.Run("prompt", st.Root, cfg.AgentTimeout)
	var timeout *agent.TimeoutError
	if !errors.As(err, &timeout) || timeout.Secs != 1 {
		t.Fatalf("expected class timeout: %v", err)
	}
}

func TestAgentClassEnvironmentEnforced(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell harness")
	}
	for _, tc := range []struct{ label, repo, global, want string }{
		{"base inheritance", "", "", "ambient granted"},
		{"class launch", "design_agent_cmd: sh ./probe.sh\n", "", " "},
		{"empty list", "design_agent_env: []\n", "design_agent_env: [EXTRA]\n", " "},
		{"null reset", "design_agent_env: null\n", "design_agent_env: [EXTRA]\n", " "},
		{"replace", "design_agent_env: [GRANT]\n", "design_agent_env: [EXTRA]\n", " granted"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			testutil.WriteAgentConfigs(t, st, tc.repo, "agent_cmd: sh ./probe.sh\n"+tc.global)
			t.Setenv("EXTRA", "ambient")
			t.Setenv("GRANT", "granted")
			testutil.WriteFile(t, st, "probe.sh", `test -n "$PATH" && test -n "$HOME" || exit 1
printf '%s %s' "$EXTRA" "$GRANT"
`)
			cfg := config.LoadConfig(st.Root)
			ag, err := agent.ResolveFor(cfg, config.DesignAgent)
			if err != nil || ag == nil {
				t.Fatalf("resolve agent: %v", err)
			}
			if got, err := ag.Run("prompt", st.Root, cfg.AgentTimeout); err != nil || got != tc.want {
				t.Fatalf("harness environment = %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestStructuredAgentOverlayResolution(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteAgentConfigs(t, st, `agents:
  implementation:
    harness: codex
    model: repo-model
`, `agent: codex
agents:
  base:
    model: base-model
    effort: base-effort
  design:
    model: design-model
`)
	cfg := config.LoadConfig(st.Root)
	imp, err := cfg.AgentSettings(config.ImplementationAgent)
	if err != nil {
		t.Fatal(err)
	}
	if imp.Name != "codex" || imp.Model != "repo-model" || imp.Effort != "base-effort" {
		t.Fatalf("implementation settings: %+v", imp)
	}
	if imp.Launch.Key != "agents.implementation.harness" || imp.ModelSetting.Key != "agents.implementation.model" || imp.EffortSetting.Key != "agents.base.effort" {
		t.Fatalf("structured sources: launch=%q model=%q effort=%q", imp.Launch.Key, imp.ModelSetting.Key, imp.EffortSetting.Key)
	}
	design, err := cfg.AgentSettings(config.DesignAgent)
	if err != nil {
		t.Fatal(err)
	}
	if design.Name != "codex" || design.Model != "design-model" || design.Effort != "base-effort" {
		t.Fatalf("design settings: %+v", design)
	}
}

func TestStructuredAgentOverlayNullAndCustomCommand(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteAgentConfigs(t, st, `implementation_agent_cmd: sh implement
agents:
  implementation:
    model: null
`, `agent_cmd: sh base
agents:
  base:
    model: base-model
`)
	cfg := config.LoadConfig(st.Root)
	s, err := cfg.AgentSettings(config.ImplementationAgent)
	if err != nil {
		t.Fatal(err)
	}
	if s.Model != "" || !s.ModelSetting.IsNull() {
		t.Fatalf("null model reset: %+v", s)
	}
	testutil.WriteAgentConfigs(t, st, `implementation_agent_cmd: sh implement
agents:
  implementation:
    model: explicit-model
`, "")
	cfg = config.LoadConfig(st.Root)
	if _, err := cfg.AgentSettings(config.ImplementationAgent); err == nil || !strings.Contains(err.Error(), "custom command") {
		t.Fatalf("custom command should reject model: %v", err)
	}
}

func TestStructuredAgentOverlayConfigErrors(t *testing.T) {
	for _, tc := range []struct{ label, config, want string }{
		{"unknown group", "agents:\n  audit:\n    model: x\n", "unknown agents group"},
		{"unknown field", "agents:\n  design:\n    colour: x\n", "unknown agents.design field"},
		{"duplicate field", "agents:\n  design:\n    model: x\n    model: y\n", "duplicate agents.design field"},
		{"flat conflict", "design_agent: codex\nagents:\n  design:\n    harness: freehand\n", "conflicts with flat key"},
		{"malformed", "agents:\n  design\n    model: x\n", "malformed agents entry"},
		{"unindented group", "agents:\ndesign:\n    model: x\n", "must be indented inside the agents block"},
		{"tab", "agents:\n  design:\n\tmodel: x\n", "spaces, not tabs"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			testutil.WriteAgentConfigs(t, st, tc.config, "")
			cfg := config.LoadConfig(st.Root)
			if _, err := cfg.AgentSettings(config.DesignAgent); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err, tc.want)
			}
		})
	}
}

func TestStructuredAgentCommandAndDuplicateOverlay(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteAgentConfigs(t, st, `agents:
  implementation:
    cmd: sh implement
`, "")
	cfg := config.LoadConfig(st.Root)
	s, err := cfg.AgentSettings(config.ImplementationAgent)
	if err != nil {
		t.Fatal(err)
	}
	if s.Command != "sh implement" || s.Name != "none" {
		t.Fatalf("structured cmd resolution: %+v", s)
	}

	testutil.WriteAgentConfigs(t, st, `agents:
  design:
    model: one
agents:
  design:
    model: two
`, "")
	cfg = config.LoadConfig(st.Root)
	if _, err := cfg.AgentSettings(config.DesignAgent); err == nil || !strings.Contains(err.Error(), "duplicate top-level agents block") {
		t.Fatalf("duplicate agents block accepted: %v", err)
	}
}

func TestStructuredAdapterOptionInjection(t *testing.T) {
	setting := config.AgentSetting{Path: "cfg", Key: "agents.implementation.model", Value: "m"}
	effort := config.AgentSetting{Path: "cfg", Key: "agents.implementation.effort", Value: "high"}
	argv, err := agent.AdapterArgvWithStructuredOptions(config.AgentSettings{Name: "freehand", Model: "m", Effort: "high", ModelSetting: setting, EffortSetting: effort}, agent.KnownAdapters["freehand"])
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"freehand", "-p", "-", "--model", "m", "--effort", "high"}
	if !reflect.DeepEqual(argv, want) {
		t.Fatalf("freehand argv %v want %v", argv, want)
	}
	argv, err = agent.AdapterArgvWithStructuredOptions(config.AgentSettings{Name: "codex", Model: "m", ModelSetting: setting}, agent.KnownAdapters["codex"])
	if err != nil {
		t.Fatal(err)
	}
	idx := -1
	for i, arg := range argv {
		if arg == "--model" {
			idx = i
		}
	}
	if idx < 0 || idx+1 >= len(argv) || argv[idx+1] != "m" || strings.Contains(argv[idx+2], "{prompt}") == false {
		t.Fatalf("codex model not immediately before prompt: %v", argv)
	}
	if _, err := agent.AdapterArgvWithStructuredOptions(config.AgentSettings{Name: "codex", Effort: "high", EffortSetting: effort}, agent.KnownAdapters["codex"]); err == nil || !strings.Contains(err.Error(), "does not support structured effort") {
		t.Fatalf("codex effort should be unsupported: %v", err)
	}
	if _, err := agent.AdapterArgvWithStructuredOptions(config.AgentSettings{Name: "gemini", Model: "m", ModelSetting: setting}, agent.KnownAdapters["gemini"]); err == nil || !strings.Contains(err.Error(), "does not support structured model") {
		t.Fatalf("gemini model should be unsupported: %v", err)
	}
}

func TestClaudeStructuredOptionsLaunch(t *testing.T) {
	testutil.WriteFakeClaude(t, `printf '%s\n' "$@"`)
	st := testutil.SetupFiles(t)
	testutil.WriteAgentConfigs(t, st, `agent: claude
agents:
  base:
    model: sonnet
    effort: medium
  design:
    model: claude-fable-5
    effort: high
  implementation:
    model: opus
`, "")
	cfg := config.LoadConfig(st.Root)
	for _, tc := range []struct {
		class         config.AgentClass
		model, effort string
	}{
		{config.BaseAgent, "sonnet", "medium"},
		{config.DesignAgent, "claude-fable-5", "high"},
		{config.ImplementationAgent, "opus", "medium"},
	} {
		t.Run(config.StructuredClassName(tc.class), func(t *testing.T) {
			a, err := agent.ResolveFor(cfg, tc.class)
			if err != nil {
				t.Fatal(err)
			}
			got, err := a.Run("test prompt", st.Root, 5)
			want := "-p\n--model\n" + tc.model + "\n--effort\n" + tc.effort + "\ntest prompt\n"
			if err != nil || got != want {
				t.Fatalf("Claude launch: output = %q, want %q, err = %v", got, want, err)
			}
		})
	}
}

func TestStructuredAgentOptionRequiresHarness(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteAgentConfigs(t, st, `agents:
  base:
    model: orphan-model
`, "")
	cfg := config.LoadConfig(st.Root)
	if _, err := cfg.AgentSettings(config.BaseAgent); err == nil || !strings.Contains(err.Error(), "requires a named harness") {
		t.Fatalf("model without harness accepted: %v", err)
	}
}
