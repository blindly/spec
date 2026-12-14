package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegistry(t *testing.T) {
	dir := t.TempDir()
	path := RegistryPath(filepath.Join(dir, "config.yml"))
	if path != filepath.Join(dir, "repos") {
		t.Fatalf("registry path = %q", path)
	}
	if got := RegistryPath(""); got != "" {
		t.Fatalf("empty config path = %q", got)
	}
	live := filepath.Join(dir, "live")
	dead := filepath.Join(dir, "dead")
	if err := os.MkdirAll(filepath.Join(live, ".spec"), 0o755); err != nil {
		t.Fatal(err)
	}
	Register(path, live, ".spec")
	Register(path, live, ".spec")
	Register(path, dead, ".spec")
	got := Registered(path, ".spec")
	if len(got) != 1 || got[0] != live {
		t.Fatalf("registered = %v", got)
	}
	Register(path, live, ".spec")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != live+"\n" {
		t.Fatalf("registry contents = %q", data)
	}
	if got := Registered(filepath.Join(dir, "missing"), ".spec"); got != nil {
		t.Fatalf("missing registry = %v", got)
	}
}
