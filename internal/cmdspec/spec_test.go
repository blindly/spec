package cmdspec

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
)

func TestBootstrapSkipsGeneratedDirs(t *testing.T) {
	st := testutil.SetupFiles(t)
	os.MkdirAll(filepath.Join(st.Root, "node_modules", "dep"), 0o755)
	os.WriteFile(filepath.Join(st.Root, "node_modules", "dep", "package.json"), []byte("{}"), 0o644)
	os.MkdirAll(filepath.Join(st.Root, "docs"), 0o755)
	os.WriteFile(filepath.Join(st.Root, "docs", "guide.md"), []byte("# Guide\n"), 0o644)
	os.WriteFile(filepath.Join(st.Root, "package.json"), []byte("{}"), 0o644)
	if err := CmdBootstrap(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	s := st.Get("PROJ-001")
	if s == nil {
		t.Fatal("bootstrap created no project spec")
	}
	if s.Status() != "implemented" {
		t.Fatalf("bootstrapped spec should be implemented, got %q", s.Status())
	}
	if strings.Contains(s.Body, "node_modules") {
		t.Fatalf("dependency dir leaked into spec:\n%s", s.Body)
	}
	if !strings.Contains(s.Body, "`package.json`") || !strings.Contains(s.Body, "docs/guide.md") {
		t.Fatalf("real files missing from spec:\n%s", s.Body)
	}
}

func TestAgentDraftAndRefine(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := testutil.SetupFiles(t)
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > /dev/null\nprintf '# Agent Spec\\n\\n## Summary\\n\\nAI content.\\n\\n## Design\\n\\nD.\\n\\n## Acceptance Criteria\\n\\n- [ ] x\\n'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+"\n"), 0o644)
	if ag, err := agent.Resolve(config.LoadConfig(st.Root)); err != nil || ag == nil {
		t.Fatalf("agent_cmd not resolved: %v", err)
	}
	if err := CmdDraftFeature(io.Discard, io.Discard, "agent feature"); err != nil {
		t.Fatal(err)
	}
	feat := st.Get("FEAT-001")
	if feat == nil || !strings.Contains(feat.Body, "AI content") {
		t.Fatalf("agent body not used: %+v", feat)
	}
	if err := CmdRefine(io.Discard, io.Discard, "FEAT-001"); err != nil {
		t.Fatal(err)
	}
	if st.Get("FEAT-001").Meta["id"][0] != "FEAT-001" {
		t.Fatal("refine clobbered frontmatter")
	}
}

func TestRefineWarnsOnTypeMismatch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := testutil.SetupFiles(t)
	CmdNew(io.Discard, io.Discard, "feature", "pick a db")
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > /dev/null\nprintf '# Pick a db\\n\\n## Summary\\n\\nS.\\n\\n## Design\\n\\nD.\\n\\n## Acceptance Criteria\\n\\n- [ ] x\\n\\nSPEC-TYPE-SUGGESTION: adr: chooses Postgres over SQLite\\n'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"), []byte("agent_cmd: sh "+fake+"\n"), 0o644)
	var errBuf bytes.Buffer
	if err := CmdRefine(io.Discard, &errBuf, "FEAT-001"); err != nil {
		t.Fatal(err)
	}
	if w := errBuf.String(); !strings.Contains(w, "agent suggests adr") || !strings.Contains(w, "Postgres") {
		t.Fatalf("missing type warning: %q", w)
	}
	s := st.Get("FEAT-001")
	if s.Type() != "feature" || strings.Contains(s.Body, "SPEC-TYPE") {
		t.Fatalf("type changed or marker saved: %s %q", s.Type(), s.Body)
	}
}

func TestMissingAgentErrors(t *testing.T) {
	st := testutil.SetupFiles(t)
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"), []byte("agent: nosuchtool\n"), 0o644)
	if _, err := agent.Resolve(config.LoadConfig(st.Root)); err == nil {
		t.Fatal("expected error for unknown agent")
	}
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"), []byte("agent: claude\n"), 0o644)
	if _, err := agent.Resolve(config.LoadConfig(st.Root)); err == nil {
		t.Skip("claude is installed; can't test missing binary")
	}
}

func TestRefineBadAgentOutputDumpsToStderr(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := testutil.SetupFiles(t)
	CmdNew(io.Discard, io.Discard, "feature", "x")
	fake := filepath.Join(st.Root, "badagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > /dev/null\necho 'sorry I cannot help with that'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+"\n"), 0o644)
	var outBuf, errBuf bytes.Buffer
	err := CmdRefine(&outBuf, &errBuf, "FEAT-001")
	if err == nil {
		t.Fatal("expected refine to fail on garbage agent output")
	}
	if !strings.Contains(errBuf.String(), "sorry I cannot help") {
		t.Fatalf("agent output not dumped to stderr: %q", errBuf.String())
	}
	if !strings.Contains(outBuf.String(), "Refining FEAT-001") {
		t.Fatalf("missing start announcement: %q", outBuf.String())
	}
}

func TestRefineInjectsPatternIndex(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := testutil.SetupFiles(t)
	CmdNew(io.Discard, io.Discard, "feature", "accrual timing")
	testutil.WriteFile(t, st, ".spec/patterns/README.md", "# Patterns\n\n- [Accrual decoupled](accrual.md) — measurement tables never write behind a consumer flag\n")
	promptPath := filepath.Join(st.Root, "prompt.txt")
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > "+promptPath+"\nprintf '# T\\n\\n## Summary\\n\\nS.\\n\\n## Design\\n\\nD.\\n\\n## Acceptance Criteria\\n\\n- [ ] x\\n'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+"\n"), 0o644)
	if err := CmdRefine(io.Discard, io.Discard, "FEAT-001"); err != nil {
		t.Fatal(err)
	}
	prompt, err := os.ReadFile(promptPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Project pattern index", "accrual.md", "align the spec's requirements and design"} {
		if !strings.Contains(string(prompt), want) {
			t.Fatalf("refine prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestRefineOmitsPatternIndexWhenAbsent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := testutil.SetupFiles(t)
	CmdNew(io.Discard, io.Discard, "feature", "x")
	promptPath := filepath.Join(st.Root, "prompt.txt")
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > "+promptPath+"\nprintf '# T\\n\\n## Summary\\n\\nS.\\n\\n## Design\\n\\nD.\\n\\n## Acceptance Criteria\\n\\n- [ ] x\\n'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+"\n"), 0o644)
	if err := CmdRefine(io.Discard, io.Discard, "FEAT-001"); err != nil {
		t.Fatal(err)
	}
	prompt, err := os.ReadFile(promptPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(prompt), "pattern index") {
		t.Fatalf("refine prompt mentions patterns with no index file:\n%s", prompt)
	}
}

func TestApplyPromptIncludesVerify(t *testing.T) {
	st := testutil.SetupFiles(t)
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"),
		[]byte("verify: [go test ./..., spec validate]\n"), 0o644)
	s, err := st.Create("feature", "x", "# x\n\n## Summary\n\ns\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	meta := s.Meta
	meta["status"] = []string{"accepted"}
	os.WriteFile(s.Path, []byte(spec.DumpFrontmatter(meta, s.Body)), 0o644)
	var buf bytes.Buffer
	if err := CmdApply(strings.NewReader(""), &buf, io.Discard, nil, ApplyOpts{Print: true}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "unit tests") || !strings.Contains(out, "go test ./...") {
		t.Fatalf("verify/test instructions missing from apply prompt:\n%s", out)
	}
}

// ADR-003: agents must keep other specs accurate, and archived specs are
// flagged as history in the prompt's spec list.
func TestApplyPromptKeepsSpecsCurrent(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.FeatureWithStatus(t, st, "target", "accepted")
	old := testutil.FeatureWithStatus(t, st, "old", "deprecated")
	if err := CmdArchive(io.Discard, []string{old}); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := CmdApply(strings.NewReader(""), &buf, io.Discard, []string{"FEAT-001"}, ApplyOpts{Print: true}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"update that spec's text in the same change",
		"Do not change other specs' status",
		"list any other specs you updated",
		old + " (feature, deprecated, archived — history, may be outdated)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("apply prompt missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Do not edit the spec files under specs/") {
		t.Fatal("old no-edit rule still in the prompt")
	}
}

func TestRefineWithoutAgentFails(t *testing.T) {
	st := testutil.SetupFiles(t)
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"), []byte("agent: none\n"), 0o644)
	CmdNew(io.Discard, io.Discard, "feature", "x")
	if err := CmdRefine(io.Discard, io.Discard, "FEAT-001"); err == nil {
		t.Fatal("expected error with agent: none")
	}
}

// FEAT-040: spec accept is the proposed/draft → accepted approval step.
func TestSpecAccept(t *testing.T) {
	st := testutil.SetupFiles(t)
	body := "# x\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n"
	mk := func(title, status string) string {
		s, err := st.Create("feature", title, body, map[string][]string{"status": {status}})
		if err != nil {
			t.Fatal(err)
		}
		return s.ID()
	}
	draft, proposed, done := mk("a-draft", "draft"), mk("a-proposed", "proposed"), mk("a-done", "implemented")
	idea, _ := st.Create("idea", "an-idea", "# x\n", nil)

	var out bytes.Buffer
	if err := CmdAccept(&out, io.Discard, []string{draft, proposed}); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	for _, id := range []string{draft, proposed} {
		if got := st.Get(id).Status(); got != "accepted" {
			t.Fatalf("%s not accepted: %s", id, got)
		}
	}

	// per-id refusals → non-zero, others still processed
	out.Reset()
	if err := CmdAccept(&out, io.Discard, []string{"FEAT-999", done, idea.ID()}); err == nil {
		t.Fatalf("want failure on refused ids:\n%s", out.String())
	}
	s := out.String()
	for _, want := range []string{"no such spec", "can't accept a finished", "an idea"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing refusal %q:\n%s", want, s)
		}
	}

	// already accepted → note, not failure
	out.Reset()
	if err := CmdAccept(&out, io.Discard, []string{draft}); err != nil || !strings.Contains(out.String(), "already accepted") {
		t.Fatalf("already-accepted should be a no-op note: %v\n%s", err, out.String())
	}
}
