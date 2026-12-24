package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/testutil"
)

func TestTuiDocumentation(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"tui", "--help"}, {"help", "tui"}} {
		var out bytes.Buffer
		if code := run(args, &out, io.Discard); code != 0 {
			t.Fatalf("%v exited %d", args, code)
		}
		for _, want := range []string{"spec tui", "tui:", "one command string", "interactively", "no timeout", "does not fall back to spec web"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%v missing %q", args, want)
			}
		}
	}
	for _, shell := range []string{"bash", "zsh", "fish"} {
		var out bytes.Buffer
		if code := run([]string{"completion", shell}, &out, io.Discard); code != 0 || !strings.Contains(out.String(), " tui ") {
			t.Errorf("%s completion missing tui (exit %d)", shell, code)
		}
	}
	for _, tmpl := range []string{config.GlobalConfigTemplate, config.RepoConfigTemplate} {
		if !strings.Contains(tmpl, "# tui: make dashboard") || strings.Contains(tmpl, "\ntui:") {
			t.Error("config template should document tui without enabling it")
		}
	}
	var out bytes.Buffer
	if code := run([]string{"config", "keys"}, &out, io.Discard); code != 0 || !strings.Contains(out.String(), "global+repo single interactive dashboard command") {
		t.Fatalf("config keys exited %d or missing tui scope and description", code)
	}
}

func TestTuiEffectiveConfig(t *testing.T) {
	for _, tc := range []struct {
		name, global, repo, want, diagnostic string
	}{
		{name: "unset"},
		{name: "inherits global", global: "tui: make global\n", want: "make global"},
		{name: "repo wins", global: "tui: make global\n", repo: "tui: make local\n", want: "make local"},
		{name: "repo replaces invalid global", global: "tui: [one, two]\n", repo: `tui: "make 'local # dashboard'" # comment`, want: "make 'local # dashboard'"},
		{name: "repo empty does not inherit", global: "tui: make global\n", repo: `tui: ""`, diagnostic: "set a non-empty command"},
		{name: "quoted blank", repo: `tui: '  '`, diagnostic: "set a non-empty command"},
		{name: "bare key", repo: "tui: # comment", diagnostic: "set a non-empty command"},
		{name: "null", global: "tui: null", diagnostic: "set a non-empty command"},
		{name: "flow list", repo: "tui: [one, two]", diagnostic: "expected a single command string"},
		{name: "empty list", repo: "tui: []", diagnostic: "expected a single command string"},
		{name: "block list", repo: "tui:\n  - one\n  - two", diagnostic: "expected a single command string"},
		{name: "explicit mapping", repo: "tui: ? dash", diagnostic: "expected a single command string"},
		{name: "flow mapping", repo: "tui: {command: dash}", diagnostic: "expected a single command string"},
		{name: "block mapping", repo: "tui:\n  command: dash", diagnostic: "expected a single command string"},
		{name: "malformed list", global: "tui: [one", diagnostic: "expected a single command string"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			testutil.WriteFile(t, st, ".xdg/spec/config.yml", tc.global)
			testutil.WriteFile(t, st, ".spec/config.yml", tc.repo)
			if tc.diagnostic == "" {
				var out, errs bytes.Buffer
				if code := run([]string{"config"}, &out, &errs); code != 0 || !strings.Contains(out.String(), "\nprobes: []\ntui: "+tc.want+"\n") {
					t.Fatalf("config exited %d; wanted effective tui %q:\n%s\n%s", code, tc.want, &out, &errs)
				}
				if tc.name == "unset" {
					assertTuiFailure(t, []string{"tui"}, "set tui: make dashboard in .spec/config.yml")
				}
				return
			}
			source := config.RepoConfigPath(st.Root)
			if tc.repo == "" {
				source = config.GlobalConfigPath()
			}
			for _, command := range []string{"config", "tui"} {
				assertTuiFailure(t, []string{command}, source+":1:", "tui:", tc.diagnostic)
			}
		})
	}
}

func TestTuiLaunchErrors(t *testing.T) {
	for _, tc := range []struct{ name, command, want string }{
		{"malformed quoting", "dash 'unfinished", "unterminated single quote"},
		{"empty argv", `"  "`, "set a non-empty command"},
		{"empty executable", `'' argument`, "expected a non-empty executable name"},
		{"NUL in argument", "dash argument\x00", "command contains a NUL byte"},
		{"start failure", "./dashboard-does-not-exist", `could not start "./dashboard-does-not-exist"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			testutil.WriteFile(t, st, ".spec/config.yml", "tui: "+tc.command+"\n")
			assertTuiFailure(t, []string{"tui"}, "tui:", tc.want)
		})
	}
	assertTuiFailure(t, []string{"tui", "unexpected"}, "usage: spec tui (no arguments)")
}

func TestTuiInvalidConfigDoesNotGateOtherCommands(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".spec/config.yml", "tui:\n  agent_timeout: 99\nverify: []\n")
	cfg := config.LoadConfig(st.Root)
	if cfg.AgentTimeout != config.DefaultConfig().AgentTimeout || cfg.TuiErr == nil {
		t.Fatal("invalid tui mapping should be diagnosed without applying nested settings")
	}
	for _, name := range []string{"probe", "status", "build", "verify", "validate"} {
		var out, errs bytes.Buffer
		if code := run([]string{name}, &out, &errs); code != 0 {
			t.Errorf("%s exited %d:\n%s\n%s", name, code, &out, &errs)
		}
	}
}

func assertTuiFailure(t *testing.T, args []string, fragments ...string) {
	t.Helper()
	var out, errs bytes.Buffer
	if code := run(args, &out, &errs); code != 1 || out.Len() != 0 {
		t.Fatalf("%v exited %d, stdout %q, stderr %q", args, code, &out, &errs)
	}
	for _, fragment := range fragments {
		if !strings.Contains(errs.String(), fragment) {
			t.Errorf("%v: stderr %q missing %q", args, &errs, fragment)
		}
	}
}
