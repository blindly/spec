package main

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// filledTemplate renders a built-in template with real content replacing the
// placeholder markers, since accepted/proposed work must not carry them
// (FEAT-064).
func filledTemplate(specType, title string) string {
	return strings.ReplaceAll(templateFor(specType, title), "TODO", "work")
}

func taskWithStatus(t *testing.T, st Store, title, status string) Spec {
	t.Helper()
	s, err := st.Create("task", title, filledTemplate("task", title), map[string][]string{"status": {status}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTaskCreationValidationAndTrace(t *testing.T) {
	st := setupRepo(t)
	if err := cmdNew(io.Discard, io.Discard, "task", "Fix validate panic"); err != nil {
		t.Fatal(err)
	}
	s := st.Get("TASK-001")
	if s == nil || relPath(st, s.Path) != "specs/tasks/TASK-001-fix-validate-panic.md" {
		t.Fatalf("unexpected task: %+v", s)
	}
	if _, err := st.Create("project", "Example", strings.ReplaceAll(templateFor("project", "Example"), "TODO", "Example"), nil); err != nil {
		t.Fatal(err)
	}
	s.Body += "\nAdditional context mentions REQ-001 and REQ-999.\n"
	if err := writeFileAtomic(s.Path, []byte(dumpFrontmatter(s.Meta, s.Body)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cmdValidate(io.Discard, io.Discard); err != nil {
		t.Fatalf("well-formed task with incidental REQ mentions: %v", err)
	}
	var out bytes.Buffer
	if err := cmdTrace(&out, io.Discard); err != nil || !strings.Contains(out.String(), "Coverage: 0/1") || strings.Contains(out.String(), s.ID()) {
		t.Fatalf("task affected trace: %v\n%s", err, &out)
	}
	out.Reset()
	if err := cmdStatus(&out, io.Discard); err != nil || !strings.Contains(out.String(), "task       1") ||
		!strings.Contains(out.String(), "Requirements: 0/1 traced to features") {
		t.Fatalf("status did not count tasks: %v\n%s", err, &out)
	}
	bad := copyMeta(s.Meta)
	bad["id"] = []string{"FEAT-999"}
	bad["status"] = []string{"bogus"}
	if err := os.Rename(s.Path, filepath.Join(st.specPath(), "project", filepath.Base(s.Path))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(st.specPath(), "project", filepath.Base(s.Path))
	if err := writeFileAtomic(path, []byte(dumpFrontmatter(bad, strings.Replace(s.Body, "## Spec Impact", "## Impact", 1))), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := cmdValidate(&out, io.Discard); err == nil {
		t.Fatal("invalid task passed validation")
	}
	for _, want := range []string{"doesn't match id prefix", "doesn't match directory", "unknown status", `missing section "Spec Impact"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in validation output:\n%s", want, &out)
		}
	}
}

func TestTaskInboxWorkflow(t *testing.T) {
	st := setupRepo(t)
	for _, title := range []string{"Fix validate panic", "Bug: duplicate IDs", "Refactor the loader", "Investigate a regression", "Migrate old data", "Cleanup test fixtures"} {
		if got, _ := suggestTypeHeuristic("# " + title); got != "task" {
			t.Errorf("%q suggested %q", title, got)
		}
	}
	idea := newIdea(t, st, "Investigate slow validation", nil)
	if err := refine(io.Discard, io.Discard, idea.ID(), false); err != nil {
		t.Fatal(err)
	}
	if got := metaGet(st.Get(idea.ID()).Meta, "suggested_type", ""); got != "task" {
		t.Fatalf("recorded suggestion = %q", got)
	}
	s, err := promoteIdea(st, idea.ID(), "task", false)
	if err != nil || st.Get(idea.ID()) != nil || !strings.Contains(s.Body, "## Problem") {
		t.Fatalf("promotion failed: %+v, %v", s, err)
	}
	writeBody(t, st, s.ID(), filledTemplate("task", s.Title()))
	if err := cmdAccept(io.Discard, io.Discard, []string{s.ID()}); err != nil {
		t.Fatal(err)
	}
	back, err := demoteSpec(st, s.ID())
	if err != nil || back.ID() != idea.ID() || st.Get(s.ID()) != nil {
		t.Fatalf("demotion failed: %+v, %v", back, err)
	}
	done := taskWithStatus(t, st, "Completed fix", "implemented")
	if _, err := demoteSpec(st, done.ID()); err == nil || !strings.Contains(err.Error(), "completed work") {
		t.Fatalf("implemented task demotion: %v", err)
	}
}

func TestTaskApplyScopeAndPrompt(t *testing.T) {
	st := setupRepo(t)
	accepted := taskWithStatus(t, st, "Fix crash", "accepted")
	proposed := taskWithStatus(t, st, "Refactor parser", "proposed")
	feature := featureWithStatus(t, st, "Add export", "accepted")
	project, err := st.Create("project", "Example", filledTemplate("project", "Example"), map[string][]string{"status": {"accepted"}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := runApply([]string{proposed.ID()}, applyOpts{Print: true}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"executing a task", "binding, reviewed", "spec-neutral", "appropriate PROJ/FEAT", "status unchanged"} {
		if !strings.Contains(out, want) {
			t.Errorf("task prompt missing %q:\n%s", want, out)
		}
	}
	fakeApplyAgent(t, st, "")
	setTerminal(t, true)
	out, err = runApply(nil, applyOpts{}, "n\n")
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
		if _, err := runApply([]string{s.ID()}, applyOpts{Print: true}, ""); err == nil || !strings.Contains(err.Error(), "projects, features, or tasks") {
			t.Errorf("unexpected apply eligibility error: %v", err)
		}
		if _, err := runApply([]string{s.ID()}, applyOpts{Print: true, Force: true}, ""); err != nil {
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
			st := setupRepo(t)
			s := taskWithStatus(t, st, "Fix parser", "proposed")
			fakeApplyAgent(t, st, "verify: ["+tc.verify+"]\n")
			t.Setenv("FAKE_IMPLEMENT", tc.implement)
			out, err := runApply([]string{s.ID()}, applyOpts{}, "")
			if (err == nil) != tc.ok || !strings.Contains(out, tc.want) {
				t.Fatalf("unexpected apply outcome: %v\n%s", err, out)
			}
		})
	}
}

func TestTaskQueuesAndArchive(t *testing.T) {
	st, srv, token := setupWeb(t)
	resp := postForm(t, srv.URL+"/new", url.Values{"token": {token}, "type": {"task"}, "title": {"Fix parser"}})
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("web creation status = %d", resp.StatusCode)
	}
	active := st.Get("TASK-001")
	if active == nil {
		t.Fatal("web task was not created")
	}
	form := url.Values{"token": {token}, "type": {"feature"}, "status": {"accepted"}, "body": {"# incomplete"}}
	resp = postForm(t, srv.URL+"/edit/"+active.ID(), form)
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || !strings.Contains(string(body), "missing required section") || st.Get(active.ID()).Status() != "draft" {
		t.Fatalf("invalid web edit was not rejected: %v\n%s", err, body)
	}
	form.Set("body", active.Body)
	resp = postForm(t, srv.URL+"/edit/"+active.ID(), form)
	resp.Body.Close()
	if got := st.Get(active.ID()); resp.StatusCode != http.StatusSeeOther || got.Type() != "task" || got.Status() != "accepted" {
		t.Fatalf("web edit changed type or failed: %+v (%d)", got, resp.StatusCode)
	}
	done := taskWithStatus(t, st, "Completed fix", "implemented")
	rejected := taskWithStatus(t, st, "Rejected fix", "rejected")
	live := featureWithStatus(t, st, "Live behavior", "implemented")
	if err := setSpecMeta(st.Get(live), map[string][]string{"depends_on": {done.ID()}}); err != nil {
		t.Fatal(err)
	}
	flight := inFlightSpecs(st, defaultConfig())
	if len(flight) != 1 || flight[0].ID() != active.ID() {
		t.Fatalf("incorrect queue: %+v", flight)
	}
	for _, tc := range []struct{ path, want, absent string }{
		{"/board", active.ID(), done.ID()},
		{"/board", active.ID(), rejected.ID()},
		{"/board?all=1", rejected.ID(), done.ID()},
		{"/system", live, "TASK-"},
		{"/spec/" + done.ID(), done.ID(), "may be stale"},
	} {
		page := webGet(t, srv.URL+tc.path)
		if !strings.Contains(page, tc.want) || strings.Contains(page, tc.absent) {
			t.Errorf("%s missing %q or contains %q", tc.path, tc.want, tc.absent)
		}
	}
	var out bytes.Buffer
	if err := cmdRoadmap(&out, io.Discard, ""); err != nil || !strings.Contains(out.String(), active.ID()) || strings.Contains(out.String(), done.ID()) {
		t.Fatalf("incorrect roadmap: %v\n%s", err, &out)
	}
	project, err := st.Create("project", "Example", templateFor("project", "Example"), map[string][]string{"status": {"implemented"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{live, project.ID()} {
		if err := cmdArchive(io.Discard, []string{id}); err == nil {
			t.Errorf("implemented %s archived without force", id)
		}
	}
	if err := cmdArchive(io.Discard, []string{done.ID(), rejected.ID()}); err != nil {
		t.Fatal(err)
	}
	if archived := st.Get(done.ID()); !archived.Archived || st.typeDirOf(*archived) != "tasks" {
		t.Fatalf("task archive path = %s", archived.Path)
	}
	out.Reset()
	if err := cmdSearch(&out, io.Discard, done.ID()); err != nil || !strings.Contains(out.String(), "[archived]") {
		t.Fatalf("search omitted archived task: %v\n%s", err, &out)
	}
}

func TestTaskCoverageIsExecutionHistory(t *testing.T) {
	st := setupRepo(t)
	s := taskWithStatus(t, st, "Fix parser", "implemented")
	trackCoverage(io.Discard, st, defaultConfig(), s.ID(), []string{"parser.go"}, true)
	if !coveredBy(st.Get(s.ID()).Field("covers"), "parser.go") {
		t.Fatal("completed task did not record changed files")
	}
	if countCoverers(st, "parser.go") != 0 {
		t.Fatal("task history affected living spec coverage")
	}
	g := &gitRepo{root: st.Root}
	if stale, gaps, uncovered := g.systemDrift(st, defaultConfig()); len(stale)+len(gaps)+len(uncovered) != 0 {
		t.Fatalf("task affected drift: %v, %v, %v", stale, gaps, uncovered)
	}
}

func TestTaskDoneMetadata(t *testing.T) {
	st := setupRepo(t)
	if err := cmdNewWithKind(io.Discard, io.Discard, "task", "Fix parser", "bug"); err != nil {
		t.Fatal(err)
	}
	s := st.Get("TASK-001")
	if got := metaGet(s.Meta, "kind", ""); got != "bug" {
		t.Fatalf("kind = %q", got)
	}
	var out bytes.Buffer
	if err := cmdDone(&out, io.Discard, []string{"--result", "fixed malformed covers", s.ID()}); err != nil {
		t.Fatal(err)
	}
	done := st.Get(s.ID())
	if done.Status() != "implemented" || metaGet(done.Meta, "completed", "") == "" ||
		metaGet(done.Meta, "result", "") != "fixed malformed covers" ||
		!strings.Contains(done.Body, "## Outcome\n\nfixed malformed covers") {
		t.Fatalf("done metadata/body incorrect: %+v\n%s", done.Meta, done.Body)
	}
	if err := cmdDone(io.Discard, io.Discard, []string{done.ID()}); err != nil {
		t.Fatalf("already-done task should be reported but not fail: %v", err)
	}
}

func TestTaskDoneReplacesOnlyOutcome(t *testing.T) {
	st := setupRepo(t)
	before := "# Fix parser\n\n## Problem\n\n```markdown\n## Outcome\nExample only\n```\n\n"
	outcome := "## Outcome\n\nOld result\n\n~~~markdown\n## Not a section\n```\n~~~\n\n"
	after := "## Notes\n\nKeep these notes.\n\n````markdown\n```\n## Outcome\n```\n````\n"
	task, err := st.Create("task", "Fix parser", before+outcome+after, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := cmdDone(io.Discard, io.Discard, []string{"--result", "fixed parser", task.ID()}); err != nil {
		t.Fatal(err)
	}
	want := "\n" + before + "## Outcome\n\nfixed parser\n\n" + after
	if got := st.Get(task.ID()).Body; got != want {
		t.Fatalf("unexpected task body:\n%s\nwant:\n%s", got, want)
	}
}

func TestTaskRejectsMultipleKinds(t *testing.T) {
	st := setupRepo(t)
	if _, err := st.Create("task", "Fix parser", templateFor("task", "Fix parser"), map[string][]string{"kind": {"bug", "chore"}}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := cmdValidate(&out, io.Discard); err == nil || !strings.Contains(out.String(), "kind must have a single value") {
		t.Fatalf("multiple kinds were not rejected: %v\n%s", err, &out)
	}
}

func TestTaskRejectsEmptyKindFlag(t *testing.T) {
	st := setupRepo(t)
	for _, flag := range [][]string{{"--kind="}, {"--kind", ""}} {
		args := append([]string{"task"}, flag...)
		args = append(args, "Fix parser")
		err := commands["new"](args, io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), "--kind requires") {
			t.Errorf("new with %q: got %v, want a --kind usage error", flag, err)
		}
	}
	if st.Get("TASK-001") != nil {
		t.Fatal("invalid flag created a task")
	}
}

func TestTaskDoneValidationAndVerify(t *testing.T) {
	st := setupRepo(t)
	s := taskWithStatus(t, st, "Verify first", "accepted")
	writeFile(t, st, ".spec/config.yml", "verify: [false]\n")
	var out bytes.Buffer
	if err := cmdDone(&out, &out, []string{"--verify", s.ID()}); err == nil {
		t.Fatal("failed verify did not stop spec done")
	}
	if got := st.Get(s.ID()); got.Status() != "accepted" || metaGet(got.Meta, "completed", "") != "" {
		t.Fatalf("failed verify changed task: %+v", got.Meta)
	}
	meta := copyMeta(s.Meta)
	meta["kind"] = []string{"mystery"}
	if err := writeFileAtomic(s.Path, []byte(dumpFrontmatter(meta, s.Body)), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := cmdValidate(&out, io.Discard); err == nil || !strings.Contains(out.String(), `unknown task kind "mystery"`) {
		t.Fatalf("invalid kind not rejected: %v\n%s", err, &out)
	}
}

func TestTaskCompletion(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish"} {
		var script bytes.Buffer
		err := cmdCompletion(&script, io.Discard, []string{shell})
		for _, types := range []string{"adr feature idea project task", "adr feature project task"} {
			if err != nil || !strings.Contains(script.String(), types) {
				t.Errorf("%s completion omitted %q: %v", shell, types, err)
			}
		}
	}
	for _, kind := range []string{"spec-type", "promotable-type"} {
		if !containsStr(completeCandidates(kind), "task") {
			t.Errorf("%s omitted task", kind)
		}
	}
	for _, kind := range []string{"bug", "refactor", "migration", "investigation", "chore"} {
		if !containsStr(completeCandidates("task-kind"), kind) {
			t.Errorf("task-kind omitted %s", kind)
		}
	}
	if containsStr(completeCandidates("promotable-type"), "idea") || containsStr(completeCandidates("promotable-type"), "imported") {
		t.Fatal("promotion completion offered an invalid type")
	}
}
