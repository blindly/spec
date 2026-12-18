package cmdspec

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestDemoteSpec(t *testing.T) {
	st := testutil.SetupFiles(t)
	feat := testutil.NewFeature(t, st, "too early", "proposed", nil)
	dep := testutil.NewFeature(t, st, "depends on it", "draft", map[string][]string{"depends_on": {"FEAT-001"}})

	var out bytes.Buffer
	if err := CmdDemote(&out, []string{"FEAT-001"}); err != nil {
		t.Fatal(err)
	}
	idea := st.Get("IDEA-001")
	if idea == nil {
		t.Fatalf("no idea created:\n%s", out.String())
	}
	if !idea.IsIdea() || idea.Status() != "refined" || idea.Title() != "too early" {
		t.Fatalf("bad idea meta: %v", idea.Meta)
	}
	if idea.Field("demoted_from")[0] != "FEAT-001" {
		t.Fatalf("demoted_from not stamped: %v", idea.Meta)
	}
	if !strings.Contains(idea.Body, "## Notes") || !strings.Contains(idea.Body, "### Summary") ||
		!strings.Contains(idea.Body, "Do the thing.") {
		t.Fatalf("spec body not folded under Notes:\n%s", idea.Body)
	}
	if _, err := os.Stat(feat.Path); !os.IsNotExist(err) {
		t.Fatal("spec file should be deleted after demote")
	}
	if got := st.Get(dep.ID()).Field("depends_on"); len(got) != 1 || got[0] != "IDEA-001" {
		t.Fatalf("depends_on not rewritten: %v", got)
	}
	if err := cmdcheck.CmdValidate(io.Discard, io.Discard); err != nil {
		t.Fatalf("validate after demote: %v", err)
	}
	if !strings.Contains(out.String(), "FEAT-001 → IDEA-001") {
		t.Fatalf("output: %s", out.String())
	}
}

func TestDemoteRestoresOriginalIdeaID(t *testing.T) {
	st := testutil.SetupFiles(t)
	repofixture.NewIdea(t, st, "originally an idea", nil)
	if err := CmdPromote(io.Discard, []string{"IDEA-001", "feature"}); err != nil {
		t.Fatal(err)
	}
	if err := CmdDemote(io.Discard, []string{"FEAT-001"}); err != nil {
		t.Fatal(err)
	}
	idea := st.Get("IDEA-001")
	if idea == nil || !idea.IsIdea() || idea.Status() != "refined" {
		t.Fatalf("original IDEA-001 not restored: %+v", idea)
	}
	if st.Get("IDEA-002") != nil {
		t.Fatal("fresh id allocated instead of restoring IDEA-001")
	}
}

func TestDemoteFreshIDWhenOriginalTaken(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.NewFeature(t, st, "promoted thing", "accepted", map[string][]string{"promoted_from": {"IDEA-001"}})
	repofixture.NewIdea(t, st, "squatter", nil) // takes IDEA-001
	if err := CmdDemote(io.Discard, []string{"FEAT-001"}); err != nil {
		t.Fatal(err)
	}
	if idea := st.Get("IDEA-002"); idea == nil || idea.Title() != "promoted thing" {
		t.Fatal("expected fresh IDEA-002 when IDEA-001 is taken")
	}
}

func TestDemoteRefusesDoneAndImplemented(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.NewFeature(t, st, "built", "implemented", nil)
	testutil.NewFeature(t, st, "dead", "deprecated", nil)
	testutil.NewFeature(t, st, "nope", "rejected", nil)

	if err := CmdDemote(io.Discard, []string{"FEAT-001"}); err == nil || !strings.Contains(err.Error(), "implemented") {
		t.Fatalf("implemented should refuse, got %v", err)
	}
	if err := CmdDemote(io.Discard, []string{"FEAT-002"}); err == nil || !strings.Contains(err.Error(), "archive") {
		t.Fatalf("deprecated should refuse naming archive, got %v", err)
	}
	if err := CmdDemote(io.Discard, []string{"FEAT-003"}); err == nil || !strings.Contains(err.Error(), "archive") {
		t.Fatalf("rejected should refuse naming archive, got %v", err)
	}
}

func TestDemoteRefusesIdeasAndArchived(t *testing.T) {
	st := testutil.SetupFiles(t)
	repofixture.NewIdea(t, st, "already inbox", nil)
	old := testutil.NewFeature(t, st, "gone", "deprecated", nil)
	if _, err := st.Archive(old); err != nil {
		t.Fatal(err)
	}

	if err := CmdDemote(io.Discard, []string{"IDEA-001"}); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("idea should refuse, got %v", err)
	}
	if err := CmdDemote(io.Discard, []string{"FEAT-001"}); err == nil || !strings.Contains(err.Error(), "unarchive") {
		t.Fatalf("archived should refuse naming unarchive, got %v", err)
	}
	if err := CmdDemote(io.Discard, []string{"FEAT-999"}); err == nil || !strings.Contains(err.Error(), "no spec") {
		t.Fatalf("missing id should error, got %v", err)
	}
}
