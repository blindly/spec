package skills

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func fakeGit(workTree bool, files []string) func(args ...string) ([]byte, error) {
	return func(args ...string) ([]byte, error) {
		if len(args) == 0 {
			return nil, errors.New("no args")
		}
		switch args[0] {
		case "rev-parse":
			if !workTree {
				return nil, errors.New("not a work tree")
			}
			return []byte("true\n"), nil
		case "ls-files":
			return []byte(strings.Join(files, "\x00") + "\x00"), nil
		}
		return nil, errors.New("unexpected command")
	}
}

func TestTrackedGenerated(t *testing.T) {
	files := []string{".agents/skills/demo/SKILL.md", ".spec/skills/demo/SKILL.md", "README.md"}
	targets := []string{".agents/skills", ".spec/skills"}
	got := TrackedGenerated(fakeGit(true, files), ".spec/skills", targets)
	if len(got) != 1 || got[0] != ".agents/skills/demo/SKILL.md" {
		t.Fatalf("tracked = %v", got)
	}
	if got := TrackedGenerated(fakeGit(false, files), ".spec/skills", targets); got != nil {
		t.Fatalf("non-worktree = %v", got)
	}
	if got := TrackedGenerated(fakeGit(true, files), ".spec/skills", []string{"/abs/skills"}); got != nil {
		t.Fatalf("absolute-only targets = %v", got)
	}
}

func TestReportTrackedGenerated(t *testing.T) {
	files := []string{".agents/skills/demo/SKILL.md", ".agents/skills/demo/run.py"}
	var buf bytes.Buffer
	n := ReportTrackedGenerated(&buf, fakeGit(true, files), ".spec/skills", []string{".agents/skills"})
	if n != 2 {
		t.Fatalf("count = %d, want 2", n)
	}
	out := buf.String()
	if !strings.Contains(out, "2 tracked file(s)") || !strings.Contains(out, "keep .spec/skills tracked") {
		t.Fatalf("output = %q", out)
	}
}
