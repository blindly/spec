package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDescription(t *testing.T) {
	cases := []struct {
		name string
		data string
		want string
	}{
		{"plain", "---\ndescription: Does a thing\n---\nbody\n", "Does a thing"},
		{"multiline", "---\ndescription: first line\n  second line\n---\n", "first line"},
		{"missing", "---\nname: x\n---\n", ""},
		{"truncated", "---\ndescription: " + strings.Repeat("a", 120) + "\n---\n", strings.Repeat("a", 79) + "…"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := Description(tt.data); got != tt.want {
				t.Fatalf("Description() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLintDir(t *testing.T) {
	dir := t.TempDir()
	if got := LintDir(dir); len(got) != 1 || got[0] != "no SKILL.md" {
		t.Fatalf("missing SKILL.md = %v", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: x\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LintDir(dir); len(got) != 1 || got[0] != "SKILL.md has no description:" {
		t.Fatalf("missing description = %v", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\ndescription: ok\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LintDir(dir); len(got) != 0 {
		t.Fatalf("valid skill = %v", got)
	}
}
