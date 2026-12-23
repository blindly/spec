package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestProbeCommandDocumentation(t *testing.T) {
	for _, args := range [][]string{{"probe", "--help"}, {"help", "probe"}} {
		var out bytes.Buffer
		if code := run(args, &out, io.Discard); code != 0 {
			t.Fatalf("%v exited %d", args, code)
		}
		for _, want := range []string{"spec probe", "probes:", "no implicit shell", "agent_timeout", "spec audit", "do not fail", "Start errors"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%v missing %q:\n%s", args, want, &out)
			}
		}
	}
	for _, shell := range []string{"bash", "zsh", "fish"} {
		var out bytes.Buffer
		if code := run([]string{"completion", shell}, &out, io.Discard); code != 0 || !strings.Contains(out.String(), " probe ") {
			t.Errorf("%s completion missing probe (exit %d)", shell, code)
		}
	}
	for _, tmpl := range []string{config.GlobalConfigTemplate, config.RepoConfigTemplate} {
		if !strings.Contains(tmpl, "# probes: [") || strings.Contains(tmpl, "\nprobes:") {
			t.Error("config template should document probes without enabling them")
		}
	}
	var out bytes.Buffer
	if code := run([]string{"config", "keys"}, &out, io.Discard); code != 0 || !strings.Contains(out.String(), "probes") {
		t.Fatalf("config keys exited %d: %s", code, &out)
	}
}

func TestProbeRunsOnlyOnExplicitInvocation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX shell fixtures")
	}
	st := repofixture.Setup(t)
	testutil.WriteFile(t, st, ".spec/config.yml", "probes: [sh -c 'touch ran; exit 7']\naudit: [sh -c 'echo audit-output']\nverify: [sh -c 'echo verify-output']\n")
	marker := filepath.Join(st.Root, "ran")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"audit"}, "PASS  sh -c 'echo audit-output'"},
		{[]string{"verify"}, "PASS  sh -c 'echo verify-output'"},
		{[]string{"check", "--repo"}, ""},
		{[]string{"status"}, ""},
		{[]string{"ps"}, ""},
		{[]string{"config"}, "probes: [sh -c 'touch ran; exit 7']"},
	} {
		var out, errs bytes.Buffer
		if code := run(tc.args, &out, &errs); code != 0 || !strings.Contains(out.String(), tc.want) {
			t.Fatalf("%v exited %d:\n%s\n%s", tc.args, code, &out, &errs)
		}
	}
	if code := run([]string{"probe", "--json"}, io.Discard, io.Discard); code == 0 {
		t.Fatal("unsupported probe flags must be rejected")
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("probe ran without an explicit invocation: stat = %v", err)
	}
	var out, errs bytes.Buffer
	if code := run([]string{"probe"}, &out, &errs); code != 0 || !strings.Contains(errs.String(), "exit status 7") {
		t.Fatalf("probe exited %d:\n%s\n%s", code, &out, &errs)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("probe did not run: %v", err)
	}
}
