package testutil

import (
	"strings"
	"testing"

	"github.com/blindly/spec/internal/spec"
)

func FeatureWithStatus(t *testing.T, st spec.Store, title, status string) string {
	t.Helper()
	s, err := st.Create("feature", title, "# "+title+"\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", map[string][]string{"status": {status}})
	if err != nil {
		t.Fatal(err)
	}
	return s.ID()
}

func NewFeature(t *testing.T, st spec.Store, title, status string, extra map[string][]string) spec.Spec {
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

func LiveFeature(t *testing.T, st spec.Store, title string, covers ...string) spec.Spec {
	t.Helper()
	extra := map[string][]string{"status": {"implemented"}}
	if len(covers) > 0 {
		extra["covers"] = covers
	}
	s, err := st.Create("feature", title, "# "+title+"\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [x] x\n", extra)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func IdeaWithNotes(t *testing.T, st spec.Store, title, notes string, extra map[string][]string) spec.Spec {
	t.Helper()
	s, err := st.Create("idea", title, "# "+title+"\n\n## Notes\n\n"+notes+"\n", extra)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func BodyWith(lines ...string) string {
	return "# t\n\n" + strings.Join(lines, "\n") + "\n"
}

func WriteBody(t *testing.T, st spec.Store, id, body string) {
	t.Helper()
	s := st.Get(id)
	if s == nil {
		t.Fatalf("no spec %s", id)
	}
	s.Body = body
	if err := spec.WriteFileAtomic(s.Path, []byte(spec.DumpFrontmatter(s.Meta, body)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func PlaceholderFeatureBody() string {
	return "# unfinished\n\n## Summary\n\nreal\n\n## Motivation\n\nTODO\n\n## Requirements\n\nAddresses: REQ-001\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n"
}
