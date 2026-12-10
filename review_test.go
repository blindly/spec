package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeReviewResponse installs an agent_cmd that saves its prompt to a file
// in dir and emits output. Returns the prompt file path.
func fakeReviewResponse(t *testing.T, st Store, output, configKey string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	dir := t.TempDir() // outside the repo so it isn't seen as a change
	outFile, promptFile := filepath.Join(dir, "out.txt"), filepath.Join(dir, "prompt.txt")
	if err := os.WriteFile(outFile, []byte(output), 0o644); err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(dir, "agent.sh")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\ncat > '"+promptFile+"'\ncat '"+outFile+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if configKey != "" {
		writeFile(t, st, ".spec/config.yml", configKey+": sh "+fake+"\n")
	}
	return promptFile
}

// git runs one git command in st.Root, failing the test on error.
func git(t *testing.T, st Store, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", st.Root}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func reviewExitCode(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		return 0
	}
	var ec *exitCodeError
	if errors.As(err, &ec) {
		return ec.code
	}
	t.Fatalf("non-exit-coded error: %v", err)
	return -1
}

// reviewRepo builds a git repo with one committed spec covering app.go, the
// fake agent configuration, and one committed version of app.go — a clean
// tree ready for working-tree changes. Returns the spec, a commit function,
// and the fake agent's prompt file.
func reviewRepo(t *testing.T, output, configKey string) (Store, Spec, func(msg string), string) {
	t.Helper()
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "greeting", "app.go")
	promptFile := fakeReviewResponse(t, st, output, configKey)
	writeFile(t, st, "app.go", "package app // v1\n")
	commit("init")
	return st, s, commit, promptFile
}

func TestReviewEmptyDiffIsOperationalFailure(t *testing.T) {
	_, _, _, _ = reviewRepo(t, "verdict: clean\n", "agent_cmd")
	var out bytes.Buffer
	err := cmdReview(strings.NewReader(""), &out, io.Discard, nil)
	if code := reviewExitCode(t, err); code != 2 {
		t.Fatalf("empty diff exit = %d, want 2", code)
	}
	if !strings.Contains(err.Error(), "no changes to review") {
		t.Fatalf("unexpected message: %v", err)
	}
}

func TestReviewWorkingTreeIncludesAllChangeKinds(t *testing.T) {
	st, _, _, promptFile := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	// unstaged modification, staged new file, untracked file
	writeFile(t, st, "app.go", "package app // v2 unstaged\n")
	writeFile(t, st, "untracked.go", "package untracked\n")
	writeFile(t, st, "staged.go", "package staged\n")
	git(t, st, "add", "staged.go")

	var out bytes.Buffer
	if err := cmdReview(strings.NewReader(""), &out, io.Discard, nil); err != nil {
		t.Fatalf("clean verdict should not error: %v", err)
	}
	prompt := readSkillTestFile(t, promptFile)
	for _, want := range []string{"v2 unstaged", "package untracked", "package staged"} {
		if !strings.Contains(string(prompt), want) {
			t.Fatalf("working-tree prompt missing %q\n%s", want, prompt)
		}
	}
	if !strings.Contains(out.String(), "3 file(s)") {
		t.Fatalf("scope summary miscounts files:\n%s", out.String())
	}
}

func TestReviewStagedExcludesUnstagedAndUntracked(t *testing.T) {
	st, _, _, promptFile := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	writeFile(t, st, "app.go", "package app // v2 staged\n")
	writeFile(t, st, "untracked.go", "package untracked\n")
	git(t, st, "add", "app.go")
	writeFile(t, st, "app.go", "package app // v3 unstaged\n")

	var out bytes.Buffer
	if err := cmdReview(strings.NewReader(""), &out, io.Discard, []string{"--staged"}); err != nil {
		t.Fatalf("clean verdict should not error: %v", err)
	}
	prompt := string(readSkillTestFile(t, promptFile))
	if !strings.Contains(prompt, "v2 staged") {
		t.Fatalf("staged prompt missing the staged content\n%s", prompt)
	}
	for _, unwanted := range []string{"package untracked", "v3 unstaged"} {
		if strings.Contains(prompt, unwanted) {
			t.Fatalf("--staged prompt leaked %q\n%s", unwanted, prompt)
		}
	}
	if !strings.Contains(out.String(), "staged changes") {
		t.Fatalf("source not reported as staged:\n%s", out.String())
	}
}

func TestReviewBaseExcludesUntracked(t *testing.T) {
	st, _, commit, promptFile := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	writeFile(t, st, "app.go", "package app // v2 committed\n")
	commit("v2")
	writeFile(t, st, "untracked.go", "package untracked\n")

	var out bytes.Buffer
	if err := cmdReview(strings.NewReader(""), &out, io.Discard, []string{"--base", "HEAD~1"}); err != nil {
		t.Fatalf("clean verdict should not error: %v", err)
	}
	prompt := string(readSkillTestFile(t, promptFile))
	if !strings.Contains(prompt, "v2 committed") {
		t.Fatalf("--base prompt missing committed change\n%s", prompt)
	}
	if strings.Contains(prompt, "package untracked") {
		t.Fatalf("--base prompt leaked untracked file\n%s", prompt)
	}
	if !strings.Contains(out.String(), "commits since HEAD~1") {
		t.Fatalf("source not reported as base comparison:\n%s", out.String())
	}
}

func TestReviewInferenceSelectsCoveringSpecs(t *testing.T) {
	st, s, _, _ := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	other := liveFeature(t, st, "unrelated", "other.go")
	writeFile(t, st, "app.go", "package app // v2\n")

	var out bytes.Buffer
	if err := cmdReview(strings.NewReader(""), &out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Specs: "+s.ID()+" (inferred from covers:)") {
		t.Fatalf("inference missing in output:\n%s", out.String())
	}
	if strings.Contains(out.String(), other.ID()) {
		t.Fatalf("unrelated spec selected:\n%s", out.String())
	}
}

func TestReviewInferenceIncludesImplementedSpecs(t *testing.T) {
	// liveFeature stamps status implemented: regression review of stable
	// specs is exactly what inference must not skip.
	st, s, _, _ := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	if s.Status() != "implemented" {
		t.Fatalf("test premise broken: status %s", s.Status())
	}
	writeFile(t, st, "app.go", "package app // regression risk\n")
	var out bytes.Buffer
	if err := cmdReview(strings.NewReader(""), &out, io.Discard, nil); err != nil {
		t.Fatalf("implemented spec should participate in inference: %v\n%s", err, out.String())
	}
}

func TestReviewInferenceReportsUncoveredAndDeprecated(t *testing.T) {
	st, _, _, _ := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	old := liveFeature(t, st, "old", "legacy.go")
	if err := setSpecMeta(&old, map[string][]string{"status": {"deprecated"}}); err != nil {
		t.Fatal(err)
	}
	writeFile(t, st, "app.go", "package app // v2\n")
	writeFile(t, st, "legacy.go", "package legacy // changed but deprecated spec\n")
	writeFile(t, st, "loose.go", "package loose\n")
	writeFile(t, st, "specs/features/FEAT-099-process.md", "---\nid: FEAT-099\n---\n# process noise\n")

	var out bytes.Buffer
	if err := cmdReview(strings.NewReader(""), &out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, "Uncovered changes: legacy.go, loose.go") {
		t.Fatalf("uncovered report wrong (deprecated spec must not cover, spec files are noise-filtered):\n%s", text)
	}
	if strings.Contains(text, "FEAT-099") && strings.Contains(text, "Uncovered") && strings.Contains(text, "process") {
		t.Fatalf("spec files should not appear as uncovered:\n%s", text)
	}
}

func TestReviewInferenceSelectsNothingFails(t *testing.T) {
	st, _, _, _ := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	writeFile(t, st, "uncovered-only.go", "package x\n")
	var out bytes.Buffer
	err := cmdReview(strings.NewReader(""), &out, io.Discard, nil)
	if code := reviewExitCode(t, err); code != 2 {
		t.Fatalf("ungrounded review exit = %d, want 2", code)
	}
	if !strings.Contains(err.Error(), "name specs explicitly") {
		t.Fatalf("missing actionable hint: %v", err)
	}
}

func TestReviewExplicitIDsOverrideInference(t *testing.T) {
	st, s, _, promptFile := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	other := liveFeature(t, st, "explicit", "other.go")
	writeFile(t, st, "app.go", "package app // v2\n") // covers: app.go → s, but explicit wins

	var out bytes.Buffer
	if err := cmdReview(strings.NewReader(""), &out, io.Discard, []string{other.ID()}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Specs: "+other.ID()+"\n") || strings.Contains(out.String(), "inferred") {
		t.Fatalf("explicit selection not reported:\n%s", out.String())
	}
	prompt := string(readSkillTestFile(t, promptFile))
	if !strings.Contains(prompt, other.ID()) || strings.Contains(prompt, "Spec "+s.ID()) {
		t.Fatalf("prompt has wrong spec set\n%s", prompt)
	}
}

func TestReviewUnknownIDIsOperationalFailure(t *testing.T) {
	st, _, _, _ := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	writeFile(t, st, "app.go", "package app // v2\n")
	err := cmdReview(strings.NewReader(""), io.Discard, io.Discard, []string{"FEAT-999"})
	if code := reviewExitCode(t, err); code != 2 || !strings.Contains(err.Error(), "unknown spec") {
		t.Fatalf("unknown id: code %d err %v", code, err)
	}
}

func TestReviewPromptContents(t *testing.T) {
	st, s, _, promptFile := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	writeFile(t, st, ".spec/patterns/README.md", "# Patterns\n\n- [Retries](retries.md) — use for outbound calls\n")
	writeFile(t, st, "app.go", "package app // v2\n")

	var out bytes.Buffer
	if err := cmdReview(strings.NewReader(""), &out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	prompt := string(readSkillTestFile(t, promptFile))
	for _, want := range []string{
		"## Diff", "v2", "Spec " + s.ID(), "acceptance criterion",
		".spec/patterns/README.md", "Retries", "verdict: clean", "verdict: findings",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q\n%s", want, prompt)
		}
	}
}

func TestReviewBinaryFileNamedWithoutContent(t *testing.T) {
	st, _, _, promptFile := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	bin := []byte{'P', 'K', 0, 1, 2, 3}
	if err := os.WriteFile(filepath.Join(st.Root, "blob.bin"), bin, 0o644); err != nil {
		t.Fatal(err)
	}
	writeFile(t, st, "app.go", "package app // v2\n")

	var out bytes.Buffer
	if err := cmdReview(strings.NewReader(""), &out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	prompt := string(readSkillTestFile(t, promptFile))
	if !strings.Contains(prompt, "Binary files /dev/null and b/blob.bin differ") {
		t.Fatalf("binary file not named as binary\n%s", prompt)
	}
	if strings.Contains(prompt, "PK\x00\x01\x02\x03") {
		t.Fatalf("binary content leaked into prompt")
	}
}

func TestReviewTruncationDisclosed(t *testing.T) {
	st, _, _, promptFile := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	writeFile(t, st, "app.go", "package app // v2\n")
	var big strings.Builder
	big.WriteString("package big\n")
	for big.Len() < reviewFileBudget+1024 {
		big.WriteString("// padding line padding line padding line padding line\n")
	}
	big.WriteString("// TAIL-MARKER end of file\n")
	writeFile(t, st, "big.go", big.String())

	var out bytes.Buffer
	if err := cmdReview(strings.NewReader(""), &out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	prompt := string(readSkillTestFile(t, promptFile))
	if !strings.Contains(prompt, "file diff truncated") {
		t.Fatalf("truncation marker missing from prompt")
	}
	if !strings.Contains(prompt, "WARNING: the diff sections for these files were truncated") ||
		!strings.Contains(prompt, "big.go") {
		t.Fatalf("truncation not disclosed to reviewer\n%s", prompt[:2000])
	}
	if !strings.Contains(out.String(), "Truncated: big.go") {
		t.Fatalf("truncation not disclosed to user:\n%s", out.String())
	}
	if strings.Contains(prompt, "TAIL-MARKER") {
		t.Fatalf("diff not actually truncated — file tail present in prompt")
	}
}

func TestReviewWritesReportAndKeepsStdoutConcise(t *testing.T) {
	output := "### high — app.go:1 — broken behavior\nreference: AC-1\nit is wrong\n\nverdict: findings\n"
	st, s, _, _ := reviewRepo(t, output, "agent_cmd")
	writeFile(t, st, "app.go", "package app // v2\n")

	var out bytes.Buffer
	err := cmdReview(strings.NewReader(""), &out, io.Discard, nil)
	if code := reviewExitCode(t, err); code != 1 {
		t.Fatalf("findings exit = %d, want 1", code)
	}
	rel := ".spec/tmp/REVIEW_" + s.ID() + ".md"
	if !strings.Contains(out.String(), "Review report: "+rel) {
		t.Fatalf("stdout missing report path %q:\n%s", rel, out.String())
	}
	if !strings.Contains(out.String(), "verdict: findings") {
		t.Fatalf("stdout missing concise verdict:\n%s", out.String())
	}
	if strings.Contains(out.String(), "broken behavior") {
		t.Fatalf("stdout echoed reviewer findings:\n%s", out.String())
	}

	data, err := os.ReadFile(filepath.Join(st.Root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("report not written: %v", err)
	}
	report := string(data)
	for _, want := range []string{"# spec review report", "Source: working tree", "Specs: " + s.ID(), "Files: app.go"} {
		if !strings.Contains(report, want) {
			t.Fatalf("report missing %q:\n%s", want, report)
		}
	}
	parts := strings.SplitN(report, "\n## Reviewer output\n\n", 2)
	if len(parts) != 2 || parts[1] != output {
		t.Fatalf("reviewer output not verbatim after marker:\n%s", report)
	}
}

func TestReviewReportIsGitIgnored(t *testing.T) {
	st, s, _, _ := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	writeFile(t, st, "app.go", "package app // v2\n")
	if err := cmdReview(strings.NewReader(""), io.Discard, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	rel := ".spec/tmp/REVIEW_" + s.ID() + ".md"
	cmd := exec.Command("git", "-C", st.Root, "status", "--porcelain", "--untracked-files=all")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git status: %v\n%s", err, out)
	}
	if strings.Contains(string(out), ".spec/tmp") {
		t.Fatalf("review tmp files dirty the worktree:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(st.Root, ".spec", "tmp", ".gitignore")); err != nil {
		t.Fatalf("self-ignore bookkeeping missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(st.Root, filepath.FromSlash(rel))); err != nil {
		t.Fatalf("report missing: %v", err)
	}
}

func TestReviewReportOverwritesSameScope(t *testing.T) {
	st, s, _, _ := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	writeFile(t, st, "app.go", "package app // v2\n")
	if err := cmdReview(strings.NewReader(""), io.Discard, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(st.Root, ".spec", "tmp", "REVIEW_"+s.ID()+".md")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("STALE-SENTINEL\n")
	f.Close()
	if err := cmdReview(strings.NewReader(""), io.Discard, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "STALE-SENTINEL") {
		t.Fatalf("same-scope report was not overwritten:\n%s", data)
	}
}

func TestReviewReportFilenameSortsExplicitIDs(t *testing.T) {
	st, first, _, _ := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	second := liveFeature(t, st, "second", "other.go")
	writeFile(t, st, "app.go", "package app // v2\n")
	var out bytes.Buffer
	if err := cmdReview(strings.NewReader(""), &out, io.Discard, []string{second.ID(), first.ID()}); err != nil {
		t.Fatal(err)
	}
	want := ".spec/tmp/REVIEW_" + first.ID() + "_" + second.ID() + ".md"
	if !strings.Contains(out.String(), "Review report: "+want) {
		t.Fatalf("explicit scope filename is not sorted as %q:\n%s", want, out.String())
	}
}

func TestReviewReportFilenameCapsLongScopes(t *testing.T) {
	var specs []Spec
	for i := 0; i < 42; i++ {
		id := fmt.Sprintf("FEAT-%03d", i)
		specs = append(specs, Spec{Meta: map[string][]string{"id": {id}}})
	}
	rel := reviewReportRelPath(reviewScope{specs: specs})
	base := filepath.Base(rel)
	if len(base) > reviewReportNameBudget {
		t.Fatalf("long-scope filename length = %d, want <= %d: %s", len(base), reviewReportNameBudget, base)
	}
	if !strings.HasPrefix(base, "REVIEW_FEAT-000_42-specs-") || !strings.HasSuffix(base, ".md") {
		t.Fatalf("long-scope filename is not a bounded digest name: %s", base)
	}
	if strings.Contains(base, "FEAT-001") {
		t.Fatalf("long-scope filename still embeds every id: %s", base)
	}
}

func TestReviewReportWriteFailureIsOperational(t *testing.T) {
	st, _, _, _ := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	writeFile(t, st, "app.go", "package app // v2\n")
	writeFile(t, st, ".spec/tmp", "not a directory\n")
	err := cmdReview(strings.NewReader(""), io.Discard, io.Discard, nil)
	if code := reviewExitCode(t, err); code != 2 || !strings.Contains(err.Error(), "could not write review report") {
		t.Fatalf("report write failure: code %d err %v", code, err)
	}
}

func TestReviewVerdictOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name       string
		output     string
		wantCode   int
		wantWarn   bool
		wantErrMsg bool
	}{
		{"clean", "looks good\nverdict: clean\n", 0, false, false},
		{"findings", "### high — app.go:1 — bug\nverdict: findings\n", 1, false, false},
		{"missing verdict", "some unstructured rambling\n", 1, true, false},
		{"case insensitive", "VERDICT: Clean\n", 0, false, false},
		{"last verdict wins", "verdict: findings\nreconsidering...\nverdict: clean\n", 0, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, _, _, _ := reviewRepo(t, tc.output, "agent_cmd")
			writeFile(t, st, "app.go", "package app // v2\n")
			var out, errs bytes.Buffer
			err := cmdReview(strings.NewReader(""), &out, &errs, nil)
			if code := reviewExitCode(t, err); code != tc.wantCode {
				t.Fatalf("exit = %d, want %d (err %v)", code, tc.wantCode, err)
			}
			if tc.wantWarn && !strings.Contains(errs.String(), "no verdict line") {
				t.Fatalf("missing verdict warning:\n%s", errs.String())
			}
			if strings.Contains(out.String(), "Specs:") != true {
				t.Fatalf("scope summary missing:\n%s", out.String())
			}
		})
	}
}

func TestReviewFindingsNotPrefixedAsError(t *testing.T) {
	// run() must not print "error:" for the findings exit — findings are the
	// review's output, not a failure.
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st, _, _, _ := reviewRepo(t, "### low — app.go:1 — nit\nverdict: findings\n", "agent_cmd")
	writeFile(t, st, "app.go", "package app // v2\n")
	var out, errs bytes.Buffer
	code := run([]string{"review"}, &out, &errs)
	if code != 1 {
		t.Fatalf("run exit = %d, want 1", code)
	}
	if strings.Contains(errs.String(), "error:") {
		t.Fatalf("findings reported as error:\n%s", errs.String())
	}
}

func TestReviewAgentFailureIsOperational(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st, _, commit, _ := reviewRepo(t, "verdict: clean\n", "agent_cmd")
	dir := t.TempDir()
	fake := filepath.Join(dir, "agent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > /dev/null\nexit 1\n"), 0o755)
	writeFile(t, st, ".spec/config.yml", "agent_cmd: sh "+fake+"\n")
	commit("swap agent")
	writeFile(t, st, "app.go", "package app // v2\n")
	err := cmdReview(strings.NewReader(""), io.Discard, io.Discard, nil)
	if code := reviewExitCode(t, err); code != 2 || !strings.Contains(err.Error(), "review agent failed") {
		t.Fatalf("agent failure: code %d err %v", code, err)
	}
}

func TestReviewNoAgentConfigured(t *testing.T) {
	st, _, _, _ := reviewRepo(t, "", "")
	writeFile(t, st, "app.go", "package app // v2\n")
	err := cmdReview(strings.NewReader(""), io.Discard, io.Discard, nil)
	if code := reviewExitCode(t, err); code != 2 || !strings.Contains(err.Error(), "needs an LLM agent") {
		t.Fatalf("no agent: code %d err %v", code, err)
	}
}

func TestReviewAgentClassResolution(t *testing.T) {
	st, _, _, _ := reviewRepo(t, "", "")
	// review_agent_cmd overrides the base agent_cmd for review invocations.
	writeFile(t, st, ".spec/config.yml", "agent_cmd: sh /nonexistent-base-agent\n")
	dir := t.TempDir()
	outFile, promptFile := filepath.Join(dir, "out.txt"), filepath.Join(dir, "prompt.txt")
	os.WriteFile(outFile, []byte("verdict: clean\n"), 0o644)
	fake := filepath.Join(dir, "agent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > '"+promptFile+"'\ncat '"+outFile+"'\n"), 0o755)
	data, _ := os.ReadFile(filepath.Join(st.Root, ".spec", "config.yml"))
	os.WriteFile(filepath.Join(st.Root, ".spec", "config.yml"),
		append(data, []byte("review_agent_cmd: sh "+fake+"\n")...), 0o644)
	writeFile(t, st, "app.go", "package app // v2\n")

	var out bytes.Buffer
	if err := cmdReview(strings.NewReader(""), &out, io.Discard, nil); err != nil {
		t.Fatalf("review class should win over base: %v", err)
	}
	if _, err := os.Stat(promptFile); err != nil {
		t.Fatalf("review-class agent never ran: %v", err)
	}
}

func TestReviewStructuredOverlayResolves(t *testing.T) {
	st, _, _, _ := reviewRepo(t, "", "")
	dir := t.TempDir()
	outFile, promptFile := filepath.Join(dir, "out.txt"), filepath.Join(dir, "prompt.txt")
	os.WriteFile(outFile, []byte("verdict: clean\n"), 0o644)
	fake := filepath.Join(dir, "agent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > '"+promptFile+"'\ncat '"+outFile+"'\n"), 0o755)
	writeFile(t, st, ".spec/config.yml", "agents:\n  review:\n    cmd: sh "+fake+"\n")
	writeFile(t, st, "app.go", "package app // v2\n")

	var out bytes.Buffer
	if err := cmdReview(strings.NewReader(""), &out, io.Discard, nil); err != nil {
		t.Fatalf("structured agents.review.cmd should resolve: %v", err)
	}
	if _, err := os.Stat(promptFile); err != nil {
		t.Fatalf("structured review agent never ran: %v", err)
	}
}

func TestReviewStagedAndBaseMutuallyExclusive(t *testing.T) {
	_, _, _, _ = reviewRepo(t, "verdict: clean\n", "agent_cmd")
	err := cmdReview(strings.NewReader(""), io.Discard, io.Discard, []string{"--staged", "--base", "HEAD"})
	if err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("expected exclusivity error: %v", err)
	}
}
