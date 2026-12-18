package cmdconfig

import (
	"bytes"
	_ "embed"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

// Excerpt of `devin models --process-model in-process` from Devin 3000.16.16.
//
//go:embed testdata/devin-models.txt
var devinModelCatalogFixture string

func TestParseDevinModels(t *testing.T) {
	want := []string{
		"adaptive", "swe-2-1-medium", "swe-2-1", "swe-2-1-low", "swe-2-1-high", "swe-2-1-xhigh", "swe-2-1-max",
		"swe-2-1-low-lightning", "swe-2-1-medium-lightning", "swe-2-1-lightning", "swe-2-1-high-lightning",
		"swe-2-1-xhigh-lightning", "swe-2-1-max-lightning", "swe-2-high", "swe-2-medium", "swe-2-max",
	}
	input := devinModelCatalogFixture + "\n  [262K context, Free]\n  swe-2-1    SWE-2.1 (duplicate)\n"
	if got := agent.ParseModels("devin", input); !slices.Equal(got, want) {
		t.Fatalf("Devin model UIDs = %q, want %q", got, want)
	}
}

func writeFakeDevin(t *testing.T, bin, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(bin, "devin"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestDevinStructuredModelLaunch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake Devin")
	}
	bin := testutil.QuietPATH(t)
	st := testutil.SetupFiles(t)
	writeFakeDevin(t, bin, `[ "$#" -eq 7 ] && [ "$1 $2 $3 $4 $6" = "--print --permission-mode smart --model --prompt-file" ] || exit 2
printf '%s\n' "$5"
cat "$7"
`)
	const contents = "agent: devin\nagents:\n  implementation:\n    model: "
	for _, model := range []string{"swe-2-1-high", "swe-2-1", "swe"} {
		testutil.WriteFile(t, st, ".spec/config.yml", contents+model+"\n")
		ag, err := agent.ResolveFor(config.LoadConfig(st.Root), config.ImplementationAgent)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ag.Run("test prompt", st.Root, 5)
		if err != nil || strings.TrimSpace(got) != model+"\ntest prompt" {
			t.Fatalf("Devin launch for %q: output = %q, err = %v", model, got, err)
		}
	}
	testutil.WriteFile(t, st, ".spec/config.yml", contents+"swe-2-1-high\n    effort: high\n")
	_, err := agent.ResolveFor(config.LoadConfig(st.Root), config.ImplementationAgent)
	if err == nil || !strings.Contains(err.Error(), `agent "devin" does not support structured effort settings`) ||
		!strings.Contains(err.Error(), "agents.implementation.effort") {
		t.Fatalf("expected source-qualified Devin effort error, got %v", err)
	}
}

func TestSuggestDevinModelsAdvisoryOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake Devin")
	}
	bin := testutil.QuietPATH(t)
	st := testutil.SetupFiles(t)
	writeFakeDevin(t, bin, `if [ "$1" = models ]; then
  [ "$*" = "models --process-model in-process" ] || exit 2
  cat <<'CATALOG'
`+devinModelCatalogFixture+`CATALOG
else
  printf '%s\n' 'verify: [make test]  # Makefile'
fi
`)
	const contents = `agent: devin
agents:
  implementation:
    model: swe-2-1-high
`
	testutil.WriteFile(t, st, ".spec/config.yml", contents)
	testutil.WriteFile(t, st, "Makefile", "test:\n\techo test\n")
	var out, errs bytes.Buffer
	for _, args := range [][]string{nil, {"--apply"}} {
		out.Reset()
		if err := CmdConfigSuggest(&out, &errs, args); err != nil {
			t.Fatal(err)
		}
		text := out.String()
		for _, want := range []string{
			"Agent model guidance (advisory; not applied)", "devin models available to your account: adaptive, swe-2-1-medium, swe-2-1,",
			"swe-2-1-high-lightning", "already configured: agents.implementation.model: swe-2-1-high", "model: <model>", "make test",
		} {
			if !strings.Contains(text, want) {
				t.Fatalf("missing %q in suggest %v output:\n%s\nstderr: %s", want, args, text, errs.String())
			}
		}
		if strings.Contains(text, "effort") {
			t.Fatalf("Devin guidance must not suggest effort:\n%s", text)
		}
	}
	data, err := os.ReadFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), contents+"\n# suggested by spec config suggest\n# Makefile\nverify: [make test]\n"; got != want {
		t.Fatalf("suggest --apply changed more than the flat suggestion:\n%s", got)
	}
}

func TestSuggestDevinModelDiscoveryFailureDegrades(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake Devin")
	}
	for _, tt := range []struct{ name, script, warning string }{
		{"missing", "", "executable file not found"},
		{"nonzero", "exit 42\n", "exit status 42"},
		{"unparseable", "printf 'Available models\\n'\n", "no model UIDs"},
		{"timeout", "exec /bin/sleep 60\n", "timed out after 5s"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			bin := t.TempDir()
			t.Setenv("PATH", bin)
			if tt.script != "" {
				writeFakeDevin(t, bin, tt.script)
			}
			testutil.WriteFile(t, st, ".spec/config.yml", "agents:\n  implementation:\n    harness: devin\n")
			var out, errs bytes.Buffer
			if err := CmdConfigSuggest(&out, &errs, nil); err != nil {
				t.Fatal(err)
			}
			if warning := "warning: devin model discovery unavailable:"; !strings.Contains(errs.String(), warning) ||
				!strings.Contains(errs.String(), tt.warning) {
				t.Fatalf("missing Devin discovery warning: %s", errs.String())
			}
			if text := out.String(); !strings.Contains(text, "spec validate") || strings.Contains(text, "Agent model guidance") {
				t.Fatalf("expected ordinary suggestions only:\n%s", text)
			}
		})
	}
}

func TestCheckDoesNotQueryDevinAccountCatalog(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake Devin")
	}
	bin := testutil.QuietPATH(t)
	repofixture.Setup(t)
	calls := filepath.Join(bin, "calls")
	t.Setenv("DEVIN_CALLS", calls)
	writeFakeDevin(t, bin, `printf '%s\n' "$*" >> "$DEVIN_CALLS"
exit 42
`)
	path := config.GlobalConfigPath()
	config, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	config = append(config, "\nagents:\n  implementation:\n    harness: devin\n    model: typo-model\n"...)
	if err := os.WriteFile(path, config, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []repo.CheckScope{repo.CheckAll, repo.CheckRepo, repo.CheckGlobal} {
		var out bytes.Buffer
		if err := cmdcheck.CmdCheckScoped(&out, io.Discard, scope); err != nil || strings.Contains(out.String(), "model catalog") {
			t.Fatalf("check scope %v should skip Devin model validation: %v\n%s", scope, err, out.String())
		}
	}
	if data, err := os.ReadFile(calls); !os.IsNotExist(err) {
		t.Fatalf("check must not run Devin, calls = %q, read err = %v", data, err)
	}
}
