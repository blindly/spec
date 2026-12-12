package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeAcceptanceAgent installs a review_agent_cmd that saves its prompt and
// emits output. Returns the prompt file path.
func fakeAcceptanceAgent(t *testing.T, st Store, output string) string {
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
	writeFile(t, st, ".spec/config.yml", "review_agent_cmd: sh "+fake+"\n")
	return promptFile
}

func readConfig(t *testing.T, st Store) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(st.Root, configDir, "config.yml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func acceptanceRepo(t *testing.T, verdict string) (Store, Spec, string) {
	t.Helper()
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "greeting", "app.go")
	prompt := fakeAcceptanceAgent(t, st, verdict)
	writeFile(t, st, "app.go", "package app // v1\n")
	commit("init")
	writeFile(t, st, "app.go", "package app // v2\n")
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
	if err := cmdAcceptance(nil, &out, io.Discard, []string{s.ID()}); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	got := st.Get(s.ID())
	if metaGet(got.Meta, metaAcceptance, "") != "satisfied" || metaGet(got.Meta, metaAcceptanceAt, "") == "" {
		t.Fatalf("verdict not recorded: %+v", got.Meta)
	}
	if report := metaGet(got.Meta, metaAcceptanceAgent, ""); report == "" {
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
	report := filepath.Join(st.Root, configDir, "tmp", "acceptance", s.ID()+".md")
	if _, err := os.Stat(report); err != nil {
		t.Fatalf("evidence report missing: %v", err)
	}

	// JSON form is valid and carries the verdict.
	var jb bytes.Buffer
	if err := cmdAcceptance(nil, &jb, io.Discard, []string{"--json", s.ID()}); err != nil {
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
	err := cmdAcceptance(nil, &out, io.Discard, []string{s.ID()})
	if err == nil {
		t.Fatal("expected nonzero exit for unsatisfiable")
	}
	if code := reviewExitCode(t, err); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if metaGet(st.Get(s.ID()).Meta, metaAcceptance, "") != "unsatisfiable" {
		t.Fatal("verdict should still be recorded")
	}
}

func TestAcceptanceMissingVerdictRecordedFailed(t *testing.T) {
	st, s, _ := acceptanceRepo(t, "I could not decide.\n")
	var out bytes.Buffer
	err := cmdAcceptance(nil, &out, io.Discard, []string{s.ID()})
	if reviewExitCode(t, err) != 1 {
		t.Fatalf("missing verdict should exit 1, got %v", err)
	}
	if metaGet(st.Get(s.ID()).Meta, metaAcceptance, "") != acceptanceFailed {
		t.Fatal("missing verdict should record failed")
	}
}

func TestAcceptanceRefusesNonImplemented(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	draft, err := st.Create("feature", "draft feature", "# d\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = draft
	fakeAcceptanceAgent(t, st, "acceptance: satisfied\n")
	commit("init")
	if err := cmdAcceptance(nil, io.Discard, io.Discard, []string{draft.ID()}); err == nil {
		t.Fatal("draft spec should be refused")
	}
}

func TestAcceptanceReviewPolicyOffSkips(t *testing.T) {
	st := setupRepo(t)
	s := liveFeature(t, st, "thing", "a.go")
	_ = s
	writeFile(t, st, ".spec/config.yml", "acceptance_review: off\n")
	cfg := loadConfig(st.Root)
	if cfg.AcceptanceReview != "off" {
		t.Fatalf("policy = %q", cfg.AcceptanceReview)
	}
	res := maybeAcceptanceReview(nil, io.Discard, io.Discard, st, cfg, []Spec{*st.Get(s.ID())}, func(string) []string { return nil }, "ok", applyOpts{})
	if res != nil {
		t.Fatal("off policy should skip")
	}
}

func TestAcceptanceReviewAutoRuns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "thing", "a.go")
	fakeAcceptanceAgent(t, st, "acceptance: satisfied\n")
	writeFile(t, st, ".spec/config.yml", "acceptance_review: auto\n"+readConfig(t, st))
	writeFile(t, st, "a.go", "package a\n")
	commit("init")
	cfg := loadConfig(st.Root)
	res := maybeAcceptanceReview(nil, io.Discard, io.Discard, st, cfg, []Spec{*st.Get(s.ID())}, func(string) []string { return []string{"a.go"} }, "verification passed", applyOpts{})
	if len(res) != 1 || res[0].Verdict != acceptanceSatisfied {
		t.Fatalf("auto review should run: %+v", res)
	}
}
