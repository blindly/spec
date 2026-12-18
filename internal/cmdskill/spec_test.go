package cmdskill

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	skilldata "github.com/blindly/spec/skills"
)

func TestSkill(t *testing.T) {
	st := setup(t)
	home, _ := os.UserHomeDir()
	globalSkill := filepath.Join(home, ".claude", "skills", "spec")
	repoSkill := filepath.Join(st.Root, ".devin", "skills", "spec")

	var out bytes.Buffer
	if err := CmdSkill(&out, io.Discard, nil); err != nil {
		t.Fatalf("fresh init should be current: %v", err)
	}
	specLine := ""
	for _, l := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "spec ") {
			specLine = l
		}
	}
	if !strings.Contains(specLine, "library(global)") || !strings.Contains(specLine, "current") {
		t.Fatalf("want current global library spec skill, got:\n%s", out.String())
	}

	// A missing user-level install fails the repo-facing check; repo targets
	// are irrelevant because the managed skill is global.
	os.RemoveAll(globalSkill)
	out.Reset()
	err := CmdSkill(&out, io.Discard, []string{"check"})
	if err == nil || !strings.Contains(err.Error(), "not current") {
		t.Fatalf("expected non-zero check, got %v", err)
	}
	if !strings.Contains(out.String(), "missing") {
		t.Fatalf("want missing global install, got:\n%s", out.String())
	}

	// Repo sync must not recreate repo-local copies or repair the global install.
	if err := CmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(repoSkill); !os.IsNotExist(err) {
		t.Fatal("repo sync recreated a repo-local spec skill")
	}
	if _, err := os.Lstat(globalSkill); !os.IsNotExist(err) {
		t.Fatal("repo sync unexpectedly repaired the global install")
	}

	// Global sync repairs the user-level install from the physical library source.
	if err := CmdSkillGlobal(io.Discard, io.Discard, "sync", "", false, true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(globalSkill, "SKILL.md"))
	if err != nil || string(data) != skilldata.SpecSkillPayload() {
		t.Fatalf("global spec skill not refreshed: %v", err)
	}
	if err := CmdSkill(io.Discard, io.Discard, []string{"check"}); err != nil {
		t.Fatalf("post-sync check should pass: %v", err)
	}
}
