package cmdspec

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/cmdreport"
	"github.com/blindly/spec/internal/cmdreview"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestTaskCreationValidationAndTrace(t *testing.T) {
	st := testutil.SetupFiles(t)
	if err := CmdNew(io.Discard, io.Discard, "task", "Fix validate panic"); err != nil {
		t.Fatal(err)
	}
	s := st.Get("TASK-001")
	if s == nil || repo.RelPath(st, s.Path) != "specs/tasks/TASK-001-fix-validate-panic.md" {
		t.Fatalf("unexpected task: %+v", s)
	}
	if _, err := st.Create("project", "Example", strings.ReplaceAll(repo.TemplateFor("project", "Example"), "TODO", "Example"), nil); err != nil {
		t.Fatal(err)
	}
	s.Body += "\nAdditional context mentions REQ-001 and REQ-999.\n"
	if err := spec.WriteFileAtomic(s.Path, []byte(spec.DumpFrontmatter(s.Meta, s.Body)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cmdcheck.CmdValidate(io.Discard, io.Discard); err != nil {
		t.Fatalf("well-formed task with incidental REQ mentions: %v", err)
	}
	var out bytes.Buffer
	if err := cmdreport.CmdTrace(&out, io.Discard); err != nil || !strings.Contains(out.String(), "Coverage: 0/1") || strings.Contains(out.String(), s.ID()) {
		t.Fatalf("task affected trace: %v\n%s", err, &out)
	}
	out.Reset()
	if err := cmdreport.CmdStatus(&out, io.Discard); err != nil || !strings.Contains(out.String(), "task       1") ||
		!strings.Contains(out.String(), "Requirements: 0/1 traced to features") {
		t.Fatalf("status did not count tasks: %v\n%s", err, &out)
	}
	bad := spec.CopyMeta(s.Meta)
	bad["id"] = []string{"FEAT-999"}
	bad["status"] = []string{"bogus"}
	if err := os.Rename(s.Path, filepath.Join(st.SpecPath(), "project", filepath.Base(s.Path))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(st.SpecPath(), "project", filepath.Base(s.Path))
	if err := spec.WriteFileAtomic(path, []byte(spec.DumpFrontmatter(bad, strings.Replace(s.Body, "## Spec Impact", "## Impact", 1))), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := cmdcheck.CmdValidate(&out, io.Discard); err == nil {
		t.Fatal("invalid task passed validation")
	}
	for _, want := range []string{"doesn't match id prefix", "doesn't match directory", "unknown status", `missing section "Spec Impact"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in validation output:\n%s", want, &out)
		}
	}
}

func TestTaskInboxWorkflow(t *testing.T) {
	st := testutil.SetupFiles(t)
	for _, title := range []string{"Fix validate panic", "Bug: duplicate IDs", "Refactor the loader", "Investigate a regression", "Migrate old data", "Cleanup test fixtures"} {
		if got, _ := suggestTypeHeuristic("# " + title); got != "task" {
			t.Errorf("%q suggested %q", title, got)
		}
	}
	idea := repofixture.NewIdea(t, st, "Investigate slow validation", nil)
	if err := Refine(io.Discard, io.Discard, idea.ID(), false); err != nil {
		t.Fatal(err)
	}
	if got := spec.MetaGet(st.Get(idea.ID()).Meta, "suggested_type", ""); got != "task" {
		t.Fatalf("recorded suggestion = %q", got)
	}
	s, err := PromoteIdea(st, idea.ID(), "task", false)
	if err != nil || st.Get(idea.ID()) != nil || !strings.Contains(s.Body, "## Problem") {
		t.Fatalf("promotion failed: %+v, %v", s, err)
	}
	testutil.WriteBody(t, st, s.ID(), repofixture.FilledTemplate("task", s.Title()))
	if err := CmdAccept(io.Discard, io.Discard, []string{s.ID()}); err != nil {
		t.Fatal(err)
	}
	back, err := demoteSpec(st, s.ID())
	if err != nil || back.ID() != idea.ID() || st.Get(s.ID()) != nil {
		t.Fatalf("demotion failed: %+v, %v", back, err)
	}
	done := repofixture.TaskWithStatus(t, st, "Completed fix", "implemented")
	if _, err := demoteSpec(st, done.ID()); err == nil || !strings.Contains(err.Error(), "completed work") {
		t.Fatalf("implemented task demotion: %v", err)
	}
}

func TestTaskApplyScopeAndPrompt(t *testing.T) {
	st := testutil.SetupFiles(t)
	accepted := repofixture.TaskWithStatus(t, st, "Fix crash", "accepted")
	proposed := repofixture.TaskWithStatus(t, st, "Refactor parser", "proposed")
	feature := testutil.FeatureWithStatus(t, st, "Add export", "accepted")
	project, err := st.Create("project", "Example", repofixture.FilledTemplate("project", "Example"), map[string][]string{"status": {"accepted"}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := runApply([]string{proposed.ID()}, ApplyOpts{Print: true}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"executing a task", "binding, reviewed", "spec-neutral", "appropriate PROJ/FEAT", "status unchanged"} {
		if !strings.Contains(out, want) {
			t.Errorf("task prompt missing %q:\n%s", want, out)
		}
	}
	testutil.FakeApplyAgent(t, st, "")
	testutil.SetTerminal(t, true)
	out, err = runApply(nil, ApplyOpts{}, "n\n")
	if err == nil || !strings.Contains(out, "Apply 3 spec(s)") || strings.Contains(out, proposed.ID()) || strings.Contains(out, "fake agent") {
		t.Fatalf("unexpected confirmation: %v\n%s", err, out)
	}
	for _, id := range []string{accepted.ID(), feature, project.ID()} {
		if !strings.Contains(out, id) {
			t.Errorf("confirmation missing %s", id)
		}
	}
	for _, typ := range []string{"adr", "imported"} {
		s, err := st.Create(typ, typ, "# Record", map[string][]string{"status": {"accepted"}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := runApply([]string{s.ID()}, ApplyOpts{Print: true}, ""); err == nil || !strings.Contains(err.Error(), "projects, features, or tasks") {
			t.Errorf("unexpected apply eligibility error: %v", err)
		}
		if _, err := runApply([]string{s.ID()}, ApplyOpts{Print: true, Force: true}, ""); err != nil {
			t.Errorf("forced run rejected: %v", err)
		}
	}
}

func TestTaskApplyOutcome(t *testing.T) {
	for _, tc := range []struct {
		name, verify, implement, want string
		ok                            bool
	}{
		{"incomplete", "true", "", "not implemented", false},
		{"verification fails", "false", "TASK-001", "verify failed", false},
		{"complete", "true", "TASK-001", "TASK-001: implemented", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			s := repofixture.TaskWithStatus(t, st, "Fix parser", "proposed")
			testutil.FakeApplyAgent(t, st, "verify: ["+tc.verify+"]\n")
			t.Setenv("FAKE_IMPLEMENT", tc.implement)
			out, err := runApply([]string{s.ID()}, ApplyOpts{}, "")
			if (err == nil) != tc.ok || !strings.Contains(out, tc.want) {
				t.Fatalf("unexpected apply outcome: %v\n%s", err, out)
			}
		})
	}
}

func TestTaskCoverageIsExecutionHistory(t *testing.T) {
	st := testutil.SetupFiles(t)
	s := repofixture.TaskWithStatus(t, st, "Fix parser", "implemented")
	cmdreview.TrackCoverage(io.Discard, st, config.DefaultConfig(), s.ID(), []string{"parser.go"}, true)
	if !git.CoveredBy(st.Get(s.ID()).Field("covers"), "parser.go") {
		t.Fatal("completed task did not record changed files")
	}
	if git.CountCoverers(st, "parser.go") != 0 {
		t.Fatal("task history affected living spec coverage")
	}
	g := &git.Repo{Root: st.Root}
	if stale, gaps, uncovered := g.SystemDrift(st, config.DefaultConfig()); len(stale)+len(gaps)+len(uncovered) != 0 {
		t.Fatalf("task affected drift: %v, %v, %v", stale, gaps, uncovered)
	}
}

func TestTaskDoneMetadata(t *testing.T) {
	st := testutil.SetupFiles(t)
	if err := CmdNewWithKind(io.Discard, io.Discard, "task", "Fix parser", "bug"); err != nil {
		t.Fatal(err)
	}
	s := st.Get("TASK-001")
	if got := spec.MetaGet(s.Meta, "kind", ""); got != "bug" {
		t.Fatalf("kind = %q", got)
	}
	var out bytes.Buffer
	if err := CmdDone(&out, io.Discard, []string{"--result", "fixed malformed covers", s.ID()}); err != nil {
		t.Fatal(err)
	}
	done := st.Get(s.ID())
	if done.Status() != "implemented" || spec.MetaGet(done.Meta, "completed", "") == "" ||
		spec.MetaGet(done.Meta, "result", "") != "fixed malformed covers" ||
		!strings.Contains(done.Body, "## Outcome\n\nfixed malformed covers") {
		t.Fatalf("done metadata/body incorrect: %+v\n%s", done.Meta, done.Body)
	}
	if err := CmdDone(io.Discard, io.Discard, []string{done.ID()}); err != nil {
		t.Fatalf("already-done task should be reported but not fail: %v", err)
	}
}

func TestDoneReplacesOnlyOutcome(t *testing.T) {
	for _, typ := range []string{"task", "feature"} {
		t.Run(typ, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			before := "# Fix parser\n\n## Problem\n\n```markdown\n## Outcome\nExample only\n```\n\n"
			outcome := "## Outcome\n\nOld result\n\n~~~markdown\n## Not a section\n```\n~~~\n\n"
			after := "## Notes\n\nKeep these notes.\n\n````markdown\n```\n## Outcome\n```\n````\n"
			s, err := st.Create(typ, "Fix parser", before+outcome+after, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := CmdDone(io.Discard, io.Discard, []string{"--result", "fixed parser", s.ID()}); err != nil {
				t.Fatal(err)
			}
			want := "\n" + before + "## Outcome\n\nfixed parser\n\n" + after
			if got := st.Get(s.ID()).Body; got != want {
				t.Fatalf("unexpected spec body:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestTaskRejectsMultipleKinds(t *testing.T) {
	st := testutil.SetupFiles(t)
	if _, err := st.Create("task", "Fix parser", repo.TemplateFor("task", "Fix parser"), map[string][]string{"kind": {"bug", "chore"}}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := cmdcheck.CmdValidate(&out, io.Discard); err == nil || !strings.Contains(out.String(), "kind must have a single value") {
		t.Fatalf("multiple kinds were not rejected: %v\n%s", err, &out)
	}
}

func TestTaskDoneValidationAndVerify(t *testing.T) {
	st := testutil.SetupFiles(t)
	s := repofixture.TaskWithStatus(t, st, "Verify first", "accepted")
	testutil.WriteFile(t, st, ".spec/config.yml", "verify: [false]\n")
	var out bytes.Buffer
	if err := CmdDone(&out, &out, []string{"--verify", s.ID()}); err == nil {
		t.Fatal("failed verify did not stop spec done")
	}
	if got := st.Get(s.ID()); got.Status() != "accepted" || spec.MetaGet(got.Meta, "completed", "") != "" {
		t.Fatalf("failed verify changed task: %+v", got.Meta)
	}
	meta := spec.CopyMeta(s.Meta)
	meta["kind"] = []string{"mystery"}
	if err := spec.WriteFileAtomic(s.Path, []byte(spec.DumpFrontmatter(meta, s.Body)), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := cmdcheck.CmdValidate(&out, io.Discard); err == nil || !strings.Contains(out.String(), `unknown task kind "mystery"`) {
		t.Fatalf("invalid kind not rejected: %v\n%s", err, &out)
	}
}
