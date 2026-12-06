package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func writeAgentConfigs(t *testing.T, st Store, repo, global string) {
	t.Helper()
	writeFile(t, st, ".spec/config.yml", repo)
	if err := os.MkdirAll(filepath.Dir(globalConfigPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(globalConfigPath(), []byte(global), 0o644); err != nil {
		t.Fatal(err)
	}
}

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
		{"empty grants and timeout reset", "design_agent_env: []\ndesign_agent_timeout: null\n", base + design, "none", "global-design", nil, true, defaultAgentTimeout},
		{"null grants", "design_agent_env: null\n", base + design, "none", "global-design", nil, true, 17},
		{"class launch without grants", "design_agent: codex\n", base, "codex", "", nil, true, 42},
		{"field overrides with base pair", "agent: codex\ndesign_agent_env: [REPO]\n", base, "codex", "", []string{"REPO"}, true, 42},
		{"class launcher default", "design_agent: codex\n", "", "codex", "", nil, true, defaultAgentTimeout},
		{"legacy empty grants", "", "agent_cmd: base-command\nagent_env: []\n", "none", "base-command", nil, false, defaultAgentTimeout},
	}
	for _, tc := range tests {
		t.Run(tc.label, func(t *testing.T) {
			st := setupRepo(t)
			writeAgentConfigs(t, st, tc.repo, tc.global)
			cfg := loadConfig(st.Root)
			s, err := cfg.agentSettings(designAgent)
			if err != nil {
				t.Fatal(err)
			}
			if s.name != tc.name || s.command != tc.cmd || !reflect.DeepEqual(s.grants, tc.grants) || s.minimal != tc.minimal || s.timeout != tc.timeout {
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
			st := setupRepo(t)
			writeAgentConfigs(t, st, "", tc.key+": "+tc.value+"\n")
			err := cmdConfig(io.Discard, io.Discard, nil)
			if err == nil || !strings.Contains(err.Error(), globalConfigPath()) || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("missing file and key in error: %v", err)
			}
		})
	}
}

func TestAgentClassConfigReporting(t *testing.T) {
	st := setupRepo(t)
	writeAgentConfigs(t, st, "design_agent: null\nimplementation_agent_env: [TOKEN=hidden_secret_key]\nimplementation_agent_timeout: null\n",
		"agent_cmd: base_command_contents\nagent_env: [PUBLIC]\nagent_timeout: 23\ndesign_agent_cmd: design_command_contents\nimplementation_agent_cmd: implementation_command_contents\n")
	t.Setenv("TOKEN", "hidden_token_value")
	var out bytes.Buffer
	if err := cmdConfig(&out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"agent_env: minimal + [PUBLIC] (" + globalConfigPath() + " (agent_env))",
		"design_agent_timeout: 23s (" + globalConfigPath() + " (agent_timeout))",
		repoConfigPath(st.Root) + " (design_agent): class settings reset by null",
		"implementation_agent: custom command (" + globalConfigPath() + " (implementation_agent_cmd))",
		"implementation_agent_env: minimal + [TOKEN] (" + repoConfigPath(st.Root) + " (implementation_agent_env))",
		"implementation_agent_timeout: 3600s (built-in default; reset by null at " + repoConfigPath(st.Root) + " (implementation_agent_timeout))",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in config output:\n%s", want, &out)
		}
	}
	for _, secret := range []string{"base_command_contents", "design_command_contents", "implementation_command_contents", "hidden_token_value", "hidden_secret_key"} {
		if strings.Contains(out.String(), secret) {
			t.Errorf("config printed %q", secret)
		}
	}
}

func TestAgentClassHarnesses(t *testing.T) {
	for _, worktree := range []bool{false, true} {
		t.Run(fmt.Sprintf("worktree=%t", worktree), func(t *testing.T) {
			st := setupRepo(t)
			commit := gitInit(t, st)
			target := featureWithStatus(t, st, "Implement", "accepted")
			covered := featureWithStatus(t, st, "Existing behavior", "implemented")
			spec := st.Get(covered)
			if err := setSpecMeta(spec, map[string][]string{"covers": {"code.go"}}); err != nil {
				t.Fatal(err)
			}
			writeFile(t, st, "code.go", "original\n")
			fakeApplyAgent(t, st, "")
			t.Setenv("FAKE_IMPLEMENT", target)
			t.Setenv("FAKE_WRITE", "code.go")
			t.Setenv("EXTRA", "must not leak into class launches")
			t.Setenv("BASE_ONLY", "base")
			log := filepath.Join(t.TempDir(), "harness.log")
			t.Setenv("PATH", st.Root+string(os.PathListSeparator)+os.Getenv("PATH"))
			writeFile(t, st, "claude", fmt.Sprintf(`#!/bin/sh
test "$1" = '-p' && test -n "$2" && test ! -t 0 && test -z "${EXTRA+x}" || exit 1
printf 'design\n' >> '%s'
printf '# Design output\n'
`, log))
			if err := os.Chmod(filepath.Join(st.Root, "claude"), 0o755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, st, "implement.sh", fmt.Sprintf(`test ! -t 0 && test -z "${EXTRA+x}" && test -z "${BASE_ONLY+x}" && test "$TOKEN" = fixture-value || exit 1
printf 'implementation\n' >> '%s'
exec sh ./fakeagent.sh
`, log))
			writeFile(t, st, "base.sh", fmt.Sprintf(`test ! -t 0 && test "$BASE_ONLY" = base && test -z "${FAKE_IMPLEMENT+x}" || exit 1
cat >/dev/null
printf 'base\n' >> '%s'
printf 'VERDICT: accurate\nREASON: existing behavior still holds\n'
`, log))
			writeAgentConfigs(t, st, `design_agent: claude
design_agent_env: []
design_agent_timeout: 5
implementation_agent_cmd: sh ./implement.sh
implementation_agent_env: [FAKE_IMPLEMENT, FAKE_WRITE, TOKEN=class_token]
implementation_agent_timeout: 6
agent_cmd: sh ./base.sh
agent_env: [BASE_ONLY]
agent_timeout: 7
`, "design_agent_cmd: sh wrong.sh\n")
			if err := cmdDraftFeature(io.Discard, io.Discard, "Draft via design"); err != nil {
				t.Fatal(err)
			}
			commit("fixture")
			if err := setFactIn(secretsPath(st.Root), 0o600, "class_token", "fixture-value"); err != nil {
				t.Fatal(err)
			}
			out, err := runApply([]string{target}, applyOpts{Worktree: worktree}, "")
			if err != nil || !strings.Contains(out, "ACCURATE") {
				t.Fatalf("apply and drift review: %v\n%s", err, out)
			}
			got, err := os.ReadFile(log)
			if err != nil || string(got) != "design\nimplementation\nbase\n" {
				t.Fatalf("observed launches: %q, %v", got, err)
			}
			var report bytes.Buffer
			if err := cmdConfig(&report, io.Discard, nil); err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"design_agent: claude", "design_agent_env: minimal", "design_agent_timeout: 5s",
				"implementation_agent: custom command", "implementation_agent_env: minimal + [FAKE_IMPLEMENT, FAKE_WRITE, TOKEN]", "implementation_agent_timeout: 6s",
				"agent_env: minimal + [BASE_ONLY]", "agent_timeout: 7s"} {
				if !strings.Contains(report.String(), want) {
					t.Errorf("missing %q in report", want)
				}
			}
		})
	}
}

func TestAgentClassTimeoutEnforced(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell harness")
	}
	st := setupRepo(t)
	writeAgentConfigs(t, st, "design_agent_cmd: sh -c 'exec sleep 10'\ndesign_agent_timeout: 1\nagent_timeout: 42\n", "")
	cfg := loadConfig(st.Root)
	ag, err := resolveAgentFor(cfg, designAgent)
	if err != nil || ag == nil {
		t.Fatalf("resolve agent: %v", err)
	}
	_, err = ag.run("prompt", st.Root, cfg.AgentTimeout)
	var timeout *agentTimeoutError
	if !errors.As(err, &timeout) || timeout.secs != 1 {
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
			st := setupRepo(t)
			writeAgentConfigs(t, st, tc.repo, "agent_cmd: sh ./probe.sh\n"+tc.global)
			t.Setenv("EXTRA", "ambient")
			t.Setenv("GRANT", "granted")
			writeFile(t, st, "probe.sh", `test -n "$PATH" && test -n "$HOME" || exit 1
printf '%s %s' "$EXTRA" "$GRANT"
`)
			cfg := loadConfig(st.Root)
			ag, err := resolveAgentFor(cfg, designAgent)
			if err != nil || ag == nil {
				t.Fatalf("resolve agent: %v", err)
			}
			if got, err := ag.run("prompt", st.Root, cfg.AgentTimeout); err != nil || got != tc.want {
				t.Fatalf("harness environment = %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestStructuredAgentOverlayResolution(t *testing.T) {
	st := setupRepo(t)
	writeAgentConfigs(t, st, `agents:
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
	cfg := loadConfig(st.Root)
	imp, err := cfg.agentSettings(implementationAgent)
	if err != nil {
		t.Fatal(err)
	}
	if imp.name != "codex" || imp.model != "repo-model" || imp.effort != "base-effort" {
		t.Fatalf("implementation settings: %+v", imp)
	}
	if imp.launch.key != "agents.implementation.harness" || imp.modelSetting.key != "agents.implementation.model" || imp.effortSetting.key != "agents.base.effort" {
		t.Fatalf("structured sources: launch=%q model=%q effort=%q", imp.launch.key, imp.modelSetting.key, imp.effortSetting.key)
	}
	report, err := cfg.describeAgentSettings(implementationAgent)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(report, "agents.implementation.model: repo-model (") || !strings.Contains(report, "(agents.implementation.model))") {
		t.Fatalf("config report omits structured model source:\n%s", report)
	}
	design, err := cfg.agentSettings(designAgent)
	if err != nil {
		t.Fatal(err)
	}
	if design.name != "codex" || design.model != "design-model" || design.effort != "base-effort" {
		t.Fatalf("design settings: %+v", design)
	}
}

func TestStructuredAgentOverlayNullAndCustomCommand(t *testing.T) {
	st := setupRepo(t)
	writeAgentConfigs(t, st, `implementation_agent_cmd: sh implement
agents:
  implementation:
    model: null
`, `agent_cmd: sh base
agents:
  base:
    model: base-model
`)
	cfg := loadConfig(st.Root)
	s, err := cfg.agentSettings(implementationAgent)
	if err != nil {
		t.Fatal(err)
	}
	if s.model != "" || !s.modelSetting.isNull() {
		t.Fatalf("null model reset: %+v", s)
	}
	writeAgentConfigs(t, st, `implementation_agent_cmd: sh implement
agents:
  implementation:
    model: explicit-model
`, "")
	cfg = loadConfig(st.Root)
	if _, err := cfg.agentSettings(implementationAgent); err == nil || !strings.Contains(err.Error(), "custom command") {
		t.Fatalf("custom command should reject model: %v", err)
	}
}

func TestStructuredAgentOverlayConfigErrors(t *testing.T) {
	for _, tc := range []struct{ label, config, want string }{
		{"unknown group", "agents:\n  review:\n    model: x\n", "unknown agents group"},
		{"unknown field", "agents:\n  design:\n    colour: x\n", "unknown agents.design field"},
		{"duplicate field", "agents:\n  design:\n    model: x\n    model: y\n", "duplicate agents.design field"},
		{"flat conflict", "design_agent: codex\nagents:\n  design:\n    harness: freehand\n", "conflicts with flat key"},
		{"malformed", "agents:\n  design\n    model: x\n", "malformed agents entry"},
		{"unindented group", "agents:\ndesign:\n    model: x\n", "must be indented inside the agents block"},
		{"tab", "agents:\n  design:\n\tmodel: x\n", "spaces, not tabs"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			st := setupRepo(t)
			writeAgentConfigs(t, st, tc.config, "")
			cfg := loadConfig(st.Root)
			if _, err := cfg.agentSettings(designAgent); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err, tc.want)
			}
		})
	}
}

func TestStructuredAgentCommandAndDuplicateOverlay(t *testing.T) {
	st := setupRepo(t)
	writeAgentConfigs(t, st, `agents:
  implementation:
    cmd: sh implement
`, "")
	cfg := loadConfig(st.Root)
	s, err := cfg.agentSettings(implementationAgent)
	if err != nil {
		t.Fatal(err)
	}
	if s.command != "sh implement" || s.name != "none" {
		t.Fatalf("structured cmd resolution: %+v", s)
	}

	writeAgentConfigs(t, st, `agents:
  design:
    model: one
agents:
  design:
    model: two
`, "")
	cfg = loadConfig(st.Root)
	if _, err := cfg.agentSettings(designAgent); err == nil || !strings.Contains(err.Error(), "duplicate top-level agents block") {
		t.Fatalf("duplicate agents block accepted: %v", err)
	}
}

func TestStructuredAdapterOptionInjection(t *testing.T) {
	setting := agentSetting{path: "cfg", key: "agents.implementation.model", value: "m"}
	effort := agentSetting{path: "cfg", key: "agents.implementation.effort", value: "high"}
	argv, err := adapterArgvWithStructuredOptions(agentSettings{name: "freehand", model: "m", effort: "high", modelSetting: setting, effortSetting: effort}, knownAdapters["freehand"])
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"freehand", "-p", "-", "--model", "m", "--effort", "high"}
	if !reflect.DeepEqual(argv, want) {
		t.Fatalf("freehand argv %v want %v", argv, want)
	}
	argv, err = adapterArgvWithStructuredOptions(agentSettings{name: "codex", model: "m", modelSetting: setting}, knownAdapters["codex"])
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
	if _, err := adapterArgvWithStructuredOptions(agentSettings{name: "codex", effort: "high", effortSetting: effort}, knownAdapters["codex"]); err == nil || !strings.Contains(err.Error(), "does not support structured effort") {
		t.Fatalf("codex effort should be unsupported: %v", err)
	}
	if _, err := adapterArgvWithStructuredOptions(agentSettings{name: "claude", model: "m", modelSetting: setting}, knownAdapters["claude"]); err == nil || !strings.Contains(err.Error(), "does not support structured model") {
		t.Fatalf("claude model should be unsupported: %v", err)
	}
}

func TestCheckReportsStructuredConfigErrors(t *testing.T) {
	st := setupRepo(t)
	writeFile(t, st, ".spec/config.yml", `agents:
  review:
    model: bad
`)
	var out bytes.Buffer
	err := cmdCheckScoped(&out, io.Discard, checkRepo)
	if err == nil {
		t.Fatalf("check accepted malformed structured config:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "FAIL") || !strings.Contains(out.String(), "unknown agents group") || !strings.Contains(out.String(), "config.yml:2") {
		t.Fatalf("check output lacks file/line structured error: %v\n%s", err, out.String())
	}
}

func TestStructuredAgentOptionRequiresHarness(t *testing.T) {
	st := setupRepo(t)
	writeAgentConfigs(t, st, `agents:
  base:
    model: orphan-model
`, "")
	cfg := loadConfig(st.Root)
	if _, err := cfg.agentSettings(baseAgent); err == nil || !strings.Contains(err.Error(), "requires a named harness") {
		t.Fatalf("model without harness accepted: %v", err)
	}
}
