package cmdskill_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestInitAndNew(t *testing.T) {
	st := repofixture.Setup(t)
	for _, p := range []string{
		filepath.Join(st.Root, ".devin", "skills", "spec"),
		filepath.Join(st.Root, ".claude", "skills", "spec"),
		filepath.Join(st.Root, ".agents", "skills", "spec"),
	} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("global spec skill must not install into repo target %s", p)
		}
	}
	data, err := os.ReadFile(filepath.Join(cmdskill.LibrarySkillDir("spec"), "SKILL.md"))
	if err != nil || !strings.Contains(string(data), "name: spec") {
		t.Fatalf("managed library spec skill not seeded: %v", err)
	}
	home, _ := os.UserHomeDir()
	data, err = os.ReadFile(filepath.Join(home, ".claude", "skills", "spec", "SKILL.md"))
	if err != nil || !strings.Contains(string(data), "name: spec") {
		t.Fatalf("global spec skill not installed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(st.Root, ".devin", "skills", "spec-ready")); !os.IsNotExist(err) {
		t.Fatal("global spec-ready skill must not install into repo targets")
	}
	readyHook := filepath.Join(home, ".claude", "skills", "spec-ready", "pre-invoke.py")
	data, err = os.ReadFile(readyHook)
	if err != nil || !strings.Contains(string(data), "spec-ready gate failed") {
		t.Fatalf("global spec-ready hook not installed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(st.Root, ".devin", "skills", "patterns")); !os.IsNotExist(err) {
		t.Fatal("global patterns skill must not install into repo targets")
	}
	data, err = os.ReadFile(filepath.Join(home, ".claude", "skills", "patterns", "SKILL.md"))
	if err != nil || !strings.Contains(string(data), "name: patterns") {
		t.Fatalf("global patterns skill not installed: %v", err)
	}
	for _, typ := range []string{"project", "feature", "adr"} {
		if err := cmdspec.CmdNew(io.Discard, io.Discard, typ, "My "+typ); err != nil {
			t.Fatal(err)
		}
	}
	specs := st.Specs()
	if len(specs) != 3 {
		t.Fatalf("want 3 specs, got %d", len(specs))
	}
	if specs[1].ID() != "FEAT-001" || specs[0].ID() != "ADR-001" {
		t.Fatalf("bad ids: %v", specs)
	}
	if err := cmdspec.CmdNew(io.Discard, io.Discard, "bogus", "x"); err == nil {
		t.Fatal("expected error for bad type")
	}
}
