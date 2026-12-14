package spec

import "testing"

func TestSpecAccessorsAndSections(t *testing.T) {
	s := Spec{
		Path: "specs/features/FEAT-001-x.md",
		Meta: map[string][]string{"id": {"FEAT-001"}, "title": {"X"}, "status": {"draft"}},
		Body: "## Summary\n\nbody\n\n```\n## not a section\n```\n\n## Design\n",
	}
	if s.ID() != "FEAT-001" || s.Title() != "X" || s.Type() != "feature" || s.Status() != "draft" {
		t.Fatalf("bad accessors: %s %s %s %s", s.ID(), s.Title(), s.Type(), s.Status())
	}
	secs := s.Sections()
	if len(secs) != 2 || secs[0] != "Summary" || secs[1] != "Design" {
		t.Fatalf("bad sections: %v", secs)
	}
	if got := Slugify("Hello, World! 2"); got != "hello-world-2" {
		t.Fatalf("slug: %q", got)
	}
	if got := Slugify("!!!"); got != "untitled" {
		t.Fatalf("slug empty: %q", got)
	}
	if !(Spec{Meta: map[string][]string{"type": {"task"}, "status": {"implemented"}}}).IsCompletedTask() {
		t.Fatal("IsCompletedTask false for implemented task")
	}
}
