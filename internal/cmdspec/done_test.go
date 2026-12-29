package cmdspec

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestDoneFeatureMetadataAndNewOutcome(t *testing.T) {
	st := testutil.SetupFiles(t)
	body := "# Manual feature\n\n## Acceptance Criteria\n\n- [x] It works.\n"
	s, err := st.Create("feature", "Manual feature", body, nil)
	if err != nil {
		t.Fatal(err)
	}
	// A draft can be completed without verify, hooks, or readiness checks.
	testutil.WriteFile(t, st, ".spec/config.yml", "verify: [false]\npre_accept_skills: [spec-ready]\npre_apply_skills: [spec-ready]\n")
	testutil.GitInit(t, st)("before completion")
	head, err := git.Out(st.Root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}

	const dateFormat = "2006-01-02"
	today := time.Now().Format(dateFormat)
	var warnings bytes.Buffer
	if err := CmdDone(io.Discard, &warnings, []string{s.ID(), "--result", "finished  by hand"}); err != nil {
		t.Fatal(err)
	}
	got := st.Get(s.ID())
	if got.Status() != "implemented" || spec.MetaGet(got.Meta, "commit", "") != strings.TrimSpace(head) ||
		spec.MetaGet(got.Meta, "result", "") != "finished by hand" {
		t.Fatalf("unexpected completion metadata: %v", got.Meta)
	}
	if dates := got.Field("completed"); len(dates) != 1 || (dates[0] != today && dates[0] != time.Now().Format(dateFormat)) {
		t.Fatalf("completed = %v, want today's date", dates)
	}
	if want := "\n" + body + "\n## Outcome\n\nfinished by hand\n"; got.Body != want {
		t.Fatalf("body = %q, want %q", got.Body, want)
	}
	if warnings.Len() != 0 {
		t.Fatalf("checked criteria should not warn: %s", &warnings)
	}
}

func TestDoneMixedIDs(t *testing.T) {
	st := testutil.SetupFiles(t)
	project := repofixture.CreateTyped(t, st, "project", "Project", "accepted")
	adr := repofixture.CreateTyped(t, st, "adr", "Decision", "accepted")
	idea := repofixture.NewIdea(t, st, "Idea", nil)
	finished := testutil.NewFeature(t, st, "Finished", "rejected", nil)
	implemented := testutil.LiveFeature(t, st, "Already implemented")
	archived := testutil.NewFeature(t, st, "Archived", "draft", nil)
	archivedPath, err := st.Archive(archived)
	if err != nil {
		t.Fatal(err)
	}
	feature := testutil.NewFeature(t, st, "Manual feature", "proposed", nil)
	task := repofixture.TaskWithStatus(t, st, "Manual task", "accepted")

	unchanged := map[string]string{}
	for _, path := range []string{project.Path, adr.Path, idea.Path, finished.Path, implemented.Path, archivedPath} {
		unchanged[path] = testutil.Slurp(path)
	}
	var out bytes.Buffer
	err = CmdDone(&out, io.Discard, []string{project.ID(), feature.ID(), adr.ID(), idea.ID(), finished.ID(),
		implemented.ID(), archived.ID(), "FEAT-999", task.ID()})
	if err == nil || !strings.Contains(err.Error(), "6 spec(s) not marked done") {
		t.Fatalf("expected six per-id failures, got %v:\n%s", err, &out)
	}
	testutil.RequireText(t, out.String(),
		project.ID()+": project is not a task or feature",
		adr.ID()+": adr is not a task or feature",
		idea.ID()+": idea is not a task or feature",
		finished.ID()+": rejected — can't mark a finished feature done",
		implemented.ID()+": already implemented",
		archived.ID()+": archived",
		"FEAT-999: no such spec",
	)
	for path, before := range unchanged {
		if got := testutil.Slurp(path); before == "" || got != before {
			t.Errorf("ineligible spec changed or was missing: %s", path)
		}
	}
	for _, id := range []string{feature.ID(), task.ID()} {
		if got := st.Get(id).Status(); got != "implemented" {
			t.Errorf("%s status = %q, want implemented", id, got)
		}
	}
}

func TestDoneVerifyFailureLeavesAllIDsUnchanged(t *testing.T) {
	st := testutil.SetupFiles(t)
	feature := testutil.NewFeature(t, st, "Verify feature", "accepted", map[string][]string{"covers": {"feature.go"}})
	task := repofixture.TaskWithStatus(t, st, "Verify task", "accepted")
	testutil.WriteFile(t, st, ".spec/config.yml", "verify:\n  - true\n  - command: false\n    paths: [unrelated/**]\n")
	featureBefore, taskBefore := testutil.Slurp(feature.Path), testutil.Slurp(task.Path)
	var out bytes.Buffer
	err := CmdDone(&out, &out, []string{"--verify", "--result", "not recorded", feature.ID(), task.ID()})
	if err == nil || !strings.Contains(err.Error(), "verify failed; no specs marked done") {
		t.Fatalf("expected unrelated path-mapped verify check to block completion, got %v:\n%s", err, &out)
	}
	if testutil.Slurp(feature.Path) != featureBefore || testutil.Slurp(task.Path) != taskBefore {
		t.Fatal("failed verify changed a feature or task")
	}
}

func TestDoneWarnsOnlyForUncheckedFeatureCriteria(t *testing.T) {
	st := testutil.SetupFiles(t)
	body := "# Manual completion\n\n## Acceptance Criteria\n\n- [x] Already checked.\n- [ ] Not checked yet.\n"
	feature, err := st.Create("feature", "Manual feature", body, nil)
	if err != nil {
		t.Fatal(err)
	}
	task, err := st.Create("task", "Manual task", body, nil)
	if err != nil {
		t.Fatal(err)
	}
	before := st.Get(feature.ID()).Body
	var warnings bytes.Buffer
	if err := CmdDone(io.Discard, &warnings, []string{feature.ID(), task.ID()}); err != nil {
		t.Fatal(err)
	}
	want := "warning: " + feature.ID() + ": 1 of 2 acceptance criteria are unchecked\n"
	if got := warnings.String(); got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
	if got := st.Get(feature.ID()); got.Status() != "implemented" || got.Body != before {
		t.Fatalf("warning blocked completion or rewrote criteria: %s\n%s", got.Status(), got.Body)
	}
}
