package cmdskill

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
)

func setup(t *testing.T) spec.Store {
	t.Helper()
	return testutil.SetupRepo(t, func() error { return Initialize(io.Discard, io.Discard, nil) })
}

func writeLibrarySkill(t *testing.T, name string, files map[string]string) {
	t.Helper()
	dir := LibrarySkillDir(name)
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func writeRepoSkill(t *testing.T, st spec.Store, name string, files map[string]string) {
	t.Helper()
	dir := RepoSkillDir(st.Root, name)
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
