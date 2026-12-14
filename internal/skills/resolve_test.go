package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolverChains(t *testing.T) {
	root := t.TempDir()
	lib := t.TempDir()
	repoDir := filepath.Join(root, "repo", "demo")
	libDir := filepath.Join(lib, "managed")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	r := Resolver{
		RepoSkillDir: func(name string) string { return filepath.Join(root, "repo", name) },
		LibraryDir:   func(name string) string { return filepath.Join(lib, name) },
		Managed:      func(name string) bool { return name == "managed" },
		Enabled:      func(name string) bool { return name == "demo" },
	}
	if got := r.Resolve("demo"); got.Kind != "repo" || got.Dir != repoDir {
		t.Fatalf("repo resolution = %+v", got)
	}
	if got := r.Resolve("managed"); got.Kind != "built-in" || got.Dir != "" {
		t.Fatalf("managed without library = %+v", got)
	}
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(lib, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := r.Resolve("managed"); got.Kind != "library" || got.Dir != libDir {
		t.Fatalf("managed with library = %+v", got)
	}
	if got := r.Resolve("orphan"); got.Kind != "" || got.Dir != "" {
		t.Fatalf("disabled name = %+v", got)
	}
	if got := r.Global("managed"); got.Kind != "library" || got.Dir != libDir {
		t.Fatalf("global = %+v", got)
	}
	if got := r.Readable("orphan"); got.Kind != "" {
		t.Fatalf("readable orphan = %+v", got)
	}
	if got := r.Readable("demo"); got.Kind != "repo" {
		t.Fatalf("readable repo = %+v", got)
	}
}
