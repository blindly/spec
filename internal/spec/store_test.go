package spec

import (
	"os"
	"path/filepath"
	"testing"
)

func newStore(t *testing.T) Store {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"specs/features", "specs/tasks", "specs/project", "specs/adr", "specs/imported"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return Store{Root: root}
}

func TestStoreCreateGetArchive(t *testing.T) {
	st := newStore(t)
	s, err := st.Create("feature", "Hello, World", "## Summary\n\nbody\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.ID() != "FEAT-001" || s.Status() != "draft" || s.Type() != "feature" {
		t.Fatalf("bad spec: %s %s %s", s.ID(), s.Status(), s.Type())
	}
	if got := st.Get("FEAT-001"); got == nil || got.Title() != "Hello, World" {
		t.Fatalf("Get failed: %v", got)
	}
	if _, err := st.Archive(*st.Get("FEAT-001")); err != nil {
		t.Fatal(err)
	}
	g := st.Get("FEAT-001")
	if g == nil || !g.Archived {
		t.Fatalf("not archived: %v", g)
	}
	if _, err := st.Unarchive(*g); err != nil {
		t.Fatal(err)
	}
	if g := st.Get("FEAT-001"); g == nil || g.Archived {
		t.Fatalf("not unarchived: %v", g)
	}
}

func TestStoreTaskDefaultsKind(t *testing.T) {
	st := newStore(t)
	s, err := st.Create("task", "Do thing", "body\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := MetaGet(s.Meta, "kind", ""); got != "chore" {
		t.Fatalf("kind=%q want chore", got)
	}
}
