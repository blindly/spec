package main

// FEAT-050: spec demote returns a not-yet-real spec to the inbox.

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

func newFeature(t *testing.T, st Store, title, status string, extra map[string][]string) Spec {
	t.Helper()
	if extra == nil {
		extra = map[string][]string{}
	}
	extra["status"] = []string{status}
	s, err := st.Create("feature", title, "# "+title+"\n\n## Summary\n\nDo the thing.\n\n## Design\n\n- step one\n\n## Acceptance Criteria\n\n- [ ] it works\n", extra)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDemoteSpec(t *testing.T) {
	st := setupRepo(t)
	feat := newFeature(t, st, "too early", "proposed", nil)
	dep := newFeature(t, st, "depends on it", "draft", map[string][]string{"depends_on": {"FEAT-001"}})

	var out bytes.Buffer
	if err := cmdDemote(&out, []string{"FEAT-001"}); err != nil {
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
	if err := cmdValidate(io.Discard, io.Discard); err != nil {
		t.Fatalf("validate after demote: %v", err)
	}
	if !strings.Contains(out.String(), "FEAT-001 → IDEA-001") {
		t.Fatalf("output: %s", out.String())
	}
}

func TestDemoteRestoresOriginalIdeaID(t *testing.T) {
	st := setupRepo(t)
	newIdea(t, st, "originally an idea", nil)
	if err := cmdPromote(io.Discard, []string{"IDEA-001", "feature"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdDemote(io.Discard, []string{"FEAT-001"}); err != nil {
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
	st := setupRepo(t)
	newFeature(t, st, "promoted thing", "accepted", map[string][]string{"promoted_from": {"IDEA-001"}})
	newIdea(t, st, "squatter", nil) // takes IDEA-001
	if err := cmdDemote(io.Discard, []string{"FEAT-001"}); err != nil {
		t.Fatal(err)
	}
	if idea := st.Get("IDEA-002"); idea == nil || idea.Title() != "promoted thing" {
		t.Fatal("expected fresh IDEA-002 when IDEA-001 is taken")
	}
}

func TestDemoteRefusesDoneAndImplemented(t *testing.T) {
	st := setupRepo(t)
	newFeature(t, st, "built", "implemented", nil)
	newFeature(t, st, "dead", "deprecated", nil)
	newFeature(t, st, "nope", "rejected", nil)

	if err := cmdDemote(io.Discard, []string{"FEAT-001"}); err == nil || !strings.Contains(err.Error(), "implemented") {
		t.Fatalf("implemented should refuse, got %v", err)
	}
	if err := cmdDemote(io.Discard, []string{"FEAT-002"}); err == nil || !strings.Contains(err.Error(), "archive") {
		t.Fatalf("deprecated should refuse naming archive, got %v", err)
	}
	if err := cmdDemote(io.Discard, []string{"FEAT-003"}); err == nil || !strings.Contains(err.Error(), "archive") {
		t.Fatalf("rejected should refuse naming archive, got %v", err)
	}
}

func TestDemoteRefusesIdeasAndArchived(t *testing.T) {
	st := setupRepo(t)
	newIdea(t, st, "already inbox", nil)
	old := newFeature(t, st, "gone", "deprecated", nil)
	if _, err := st.Archive(old); err != nil {
		t.Fatal(err)
	}

	if err := cmdDemote(io.Discard, []string{"IDEA-001"}); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("idea should refuse, got %v", err)
	}
	if err := cmdDemote(io.Discard, []string{"FEAT-001"}); err == nil || !strings.Contains(err.Error(), "unarchive") {
		t.Fatalf("archived should refuse naming unarchive, got %v", err)
	}
	if err := cmdDemote(io.Discard, []string{"FEAT-999"}); err == nil || !strings.Contains(err.Error(), "no spec") {
		t.Fatalf("missing id should error, got %v", err)
	}
}
