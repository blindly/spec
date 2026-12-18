package cmdreview

import (
	"bytes"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/testutil"
)

func TestDriftJSONNoGit(t *testing.T) {
	testutil.SetupFiles(t)
	// setupRepo is not a git repo, so drift should emit the "no git" shape.
	var buf bytes.Buffer
	if err := CmdDrift(strings.NewReader(""), &buf, &bytes.Buffer{}, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	var res driftJSON
	testutil.DecodeJSON(t, buf.Bytes(), &res)
	if res.Git || res.Specs == nil || res.Uncovered == nil {
		t.Fatalf("unexpected no-git drift json: %+v", res)
	}
}

func TestDriftJSONRejectsReview(t *testing.T) {
	testutil.SetupFiles(t)
	err := CmdDrift(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}, []string{"--json", "--review"})
	if err == nil || !strings.Contains(err.Error(), "--review") {
		t.Fatalf("expected --json/--review conflict, got %v", err)
	}
}

func TestDriftJSONProvenance(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s := testutil.LiveFeature(t, st, "jd", "app.go")
	testutil.WriteFile(t, st, "app.go", "1")
	testutil.WriteFile(t, st, "extra.go", "1")
	commit("spec + code")
	testutil.EditSpecBody(t, st, s)
	testutil.WriteFile(t, st, "extra.go", "2")
	commit("spec + code again")
	testutil.WriteFile(t, st, "app.go", "2")
	testutil.WriteFile(t, st, "extra.go", "3")
	commit("change both")
	var buf bytes.Buffer
	if err := CmdDrift(strings.NewReader(""), &buf, &bytes.Buffer{}, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	var res driftJSON
	testutil.DecodeJSON(t, buf.Bytes(), &res)
	if len(res.Specs) != 1 {
		t.Fatalf("want one stale spec: %+v", res.Specs)
	}
	got := res.Specs[0]
	if got.ID != s.ID() || !git.ContainsStr(got.Files, "app.go") || !git.ContainsStr(got.ExplicitFiles, "app.go") {
		t.Fatalf("explicit files wrong: %+v", got)
	}
	if !git.ContainsStr(got.InferredFiles, "extra.go") {
		t.Fatalf("inferred_files wrong: %+v", got)
	}
	if git.ContainsStr(got.Files, "extra.go") {
		t.Fatalf("files must stay explicit-only: %+v", got.Files)
	}
}
