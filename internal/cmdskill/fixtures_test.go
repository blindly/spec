package cmdskill

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
)

func setup(t *testing.T) spec.Store {
	t.Helper()
	return testutil.SetupRepo(t, func() error { return initialize(t) })
}

// initialize runs Initialize with output captured so a failed init reports
// the skill-sync findings instead of only the summary error.
func initialize(t *testing.T) error {
	t.Helper()
	var log bytes.Buffer
	if err := Initialize(&log, io.Discard, nil); err != nil {
		return fmt.Errorf("%w\n%s", err, log.String())
	}
	return nil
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
