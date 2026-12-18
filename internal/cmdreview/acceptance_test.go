package cmdreview

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
)

// fakeAcceptanceAgent installs a review_agent_cmd that saves its prompt and
// emits output. Returns the prompt file path.
func fakeAcceptanceAgent(t *testing.T, st spec.Store, output string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	dir := t.TempDir()
	outFile, promptFile := filepath.Join(dir, "out.txt"), filepath.Join(dir, "prompt.txt")
	if err := os.WriteFile(outFile, []byte(output), 0o644); err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(dir, "agent.sh")
	script := "#!/bin/sh\ncat > '" + promptFile + "'\ncat '" + outFile + "'\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, st, ".spec/config.yml", "review_agent_cmd: sh "+fake+"\n")
	return promptFile
}

func acceptanceRepo(t *testing.T, verdict string) (spec.Store, spec.Spec, string) {
	t.Helper()
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s := testutil.LiveFeature(t, st, "greeting", "app.go")
	prompt := fakeAcceptanceAgent(t, st, verdict)
	testutil.WriteFile(t, st, "app.go", "package app // v1\n")
	commit("init")
	testutil.WriteFile(t, st, "app.go", "package app // v2\n")
	return st, s, prompt
}

func TestParseAcceptanceVerdict(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"blah\nacceptance: satisfied\n", "satisfied", true},
		{"acceptance: unsatisfiable\nmore\nACCEPTANCE: satisfied", "satisfied", true},
		{"no verdict here", "", false},
		{"acceptance: failed\nacceptance: satisfied", "satisfied", true},
	}
	for _, tc := range cases {
		got, ok := parseAcceptanceVerdict(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseAcceptanceVerdict(%q) = %q,%v want %q,%v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestAcceptanceCommandRecordsAndJSON(t *testing.T) {
	st, s, promptFile := acceptanceRepo(t, "criterion 1 met\nacceptance: satisfied\n")
	var out bytes.Buffer
	if err := CmdAcceptance(nil, &out, io.Discard, []string{s.ID()}); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	got := st.Get(s.ID())
	if spec.MetaGet(got.Meta, metaAcceptance, "") != "satisfied" || spec.MetaGet(got.Meta, metaAcceptanceAt, "") == "" {
		t.Fatalf("verdict not recorded: %+v", got.Meta)
	}
	if report := spec.MetaGet(got.Meta, metaAcceptanceAgent, ""); report == "" {
		t.Fatal("agent not recorded")
	}
	data, err := os.ReadFile(promptFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), s.ID()) || !strings.Contains(string(data), "acceptance: satisfied") {
		t.Fatalf("prompt missing spec/contract:\n%s", data)
	}
	// Evidence file exists.
	report := filepath.Join(st.Root, repo.ConfigDir, "tmp", "acceptance", s.ID()+".md")
	if _, err := os.Stat(report); err != nil {
		t.Fatalf("evidence report missing: %v", err)
	}

	// JSON form is valid and carries the verdict.
	var jb bytes.Buffer
	if err := CmdAcceptance(nil, &jb, io.Discard, []string{"--json", s.ID()}); err != nil {
		t.Fatalf("%v", err)
	}
	var obj struct {
		Base    string `json:"base"`
		Source  string `json:"source"`
		Results []struct {
			ID      string `json:"id"`
			Verdict string `json:"verdict"`
		} `json:"results"`
	}
	if err := json.Unmarshal(jb.Bytes(), &obj); err != nil {
		t.Fatalf("bad JSON: %v\n%s", err, jb.String())
	}
	if len(obj.Results) != 1 || obj.Results[0].Verdict != "satisfied" {
		t.Fatalf("bad JSON results: %+v", obj.Results)
	}
}

func TestAcceptanceCommandNonSatisfiedExitsNonzero(t *testing.T) {
	st, s, _ := acceptanceRepo(t, "acceptance: unsatisfiable\n")
	var out bytes.Buffer
	err := CmdAcceptance(nil, &out, io.Discard, []string{s.ID()})
	if err == nil {
		t.Fatal("expected nonzero exit for unsatisfiable")
	}
	if code := reviewExitCode(t, err); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if spec.MetaGet(st.Get(s.ID()).Meta, metaAcceptance, "") != "unsatisfiable" {
		t.Fatal("verdict should still be recorded")
	}
}

func TestAcceptanceMissingVerdictRecordedFailed(t *testing.T) {
	st, s, _ := acceptanceRepo(t, "I could not decide.\n")
	var out bytes.Buffer
	err := CmdAcceptance(nil, &out, io.Discard, []string{s.ID()})
	if reviewExitCode(t, err) != 1 {
		t.Fatalf("missing verdict should exit 1, got %v", err)
	}
	if spec.MetaGet(st.Get(s.ID()).Meta, metaAcceptance, "") != acceptanceFailed {
		t.Fatal("missing verdict should record failed")
	}
}

func TestAcceptanceRefusesNonImplemented(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	draft, err := st.Create("feature", "draft feature", "# d\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = draft
	fakeAcceptanceAgent(t, st, "acceptance: satisfied\n")
	commit("init")
	if err := CmdAcceptance(nil, io.Discard, io.Discard, []string{draft.ID()}); err == nil {
		t.Fatal("draft spec should be refused")
	}
}

func TestAcceptanceReviewPolicy(t *testing.T) {
	const nonInteractiveNote = "acceptance review skipped: not interactive (set acceptance_review: auto)\n"
	cases := []struct {
		name, policy   string
		opts           AcceptanceOptions
		tty            bool
		input          string
		wantPrompt     bool
		wantReview     bool
		wantDiagnostic string
	}{
		{name: "ask with --yes non-interactive", policy: "ask", opts: AcceptanceOptions{Yes: true}, wantReview: true},
		{name: "ask with --yes interactive", policy: "ask", opts: AcceptanceOptions{Yes: true}, tty: true, wantReview: true},
		{name: "ask non-interactive", policy: "ask", wantDiagnostic: nonInteractiveNote},
		{name: "ask confirmed", policy: "ask", tty: true, input: "y\n", wantPrompt: true, wantReview: true},
		{name: "ask declined", policy: "ask", tty: true, input: "n\n", wantPrompt: true},
		{name: "off with --yes", policy: "off", opts: AcceptanceOptions{Yes: true}},
		{name: "--no-review with --yes", policy: "ask", opts: AcceptanceOptions{Yes: true, NoReview: true}},
		{name: "auto", policy: "auto", wantReview: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, s, promptFile := acceptanceRepo(t, "acceptance: satisfied\n")
			testutil.WriteFile(t, st, ".spec/config.yml", "acceptance_review: "+tc.policy+"\n"+testutil.ReadConfig(t, st))
			testutil.SetTerminal(t, tc.tty)
			var out, errOut bytes.Buffer
			res := MaybeAcceptanceReview(strings.NewReader(tc.input), &out, &errOut, st, config.LoadConfig(st.Root), []spec.Spec{s}, func(string) []string {
				return []string{"app.go"}
			}, "verification passed", tc.opts)

			if got := strings.Contains(out.String(), "[y/N]"); got != tc.wantPrompt {
				t.Errorf("confirmation prompt shown = %v, want %v; stdout: %q", got, tc.wantPrompt, out.String())
			}
			if got := errOut.String(); got != tc.wantDiagnostic {
				t.Errorf("stderr = %q, want %q", got, tc.wantDiagnostic)
			}
			if tc.wantReview {
				if len(res) != 1 || res[0].Verdict != acceptanceSatisfied {
					t.Fatalf("expected a satisfied review, got %+v; stdout: %q", res, out.String())
				}
			} else {
				if len(res) != 0 {
					t.Errorf("expected no review, got %+v", res)
				}
				if _, err := os.Stat(promptFile); !os.IsNotExist(err) {
					t.Errorf("expected no review agent prompt file, stat error = %v", err)
				}
			}
		})
	}
}
