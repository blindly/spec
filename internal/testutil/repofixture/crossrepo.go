package repofixture

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/spec"
)

// NewUpstreamRepo creates a second spec-managed repo under a fresh temp dir
// and returns it. The caller must have set HOME/XDG via its own setupRepo;
// this helper only builds a sibling tree, so it does not change the cwd.
func NewUpstreamRepo(t *testing.T, base string) spec.Store {
	t.Helper()
	root := filepath.Join(base, "ts-engine")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	if err := cmdskill.Initialize(io.Discard, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	return spec.Store{Root: root}
}
