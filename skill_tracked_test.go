package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrackedGeneratedSkillsDetectsAndIgnoresSource(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)

	// A tracked generated install under .agents/skills and a tracked source
	// skill under .spec/skills; only the former should be flagged.
	for _, p := range []string{
		filepath.Join(st.Root, ".agents", "skills", "spec", "SKILL.md"),
		filepath.Join(st.Root, configDir, "skills", "local", "SKILL.md"),
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("# skill\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Force-add so we model an older repo that tracked installs before the
	// .gitignore rule existed.
	if out, err := runGit(st.Root, "add", "-f", "--", ".agents/skills/spec/SKILL.md", ".spec/skills/local/SKILL.md"); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	commit("track skills")

	targets := []string{".agents/skills", ".spec/skills"}
	found := trackedGeneratedSkills(st.Root, targets)
	if len(found) != 1 || found[0] != ".agents/skills/spec/SKILL.md" {
		t.Fatalf("tracked = %v, want only the generated install", found)
	}

	var buf bytes.Buffer
	if n := reportTrackedGeneratedSkills(st.Root, targets, &buf); n != 1 {
		t.Fatalf("report count = %d, want 1", n)
	}
	out := buf.String()
	if !strings.Contains(out, "git rm -r --cached") || !strings.Contains(out, ".agents/skills") {
		t.Fatalf("report missing guidance:\n%s", out)
	}
}

func TestTrackedGeneratedSkillsSilentWithoutGit(t *testing.T) {
	st := setupRepo(t)
	if got := trackedGeneratedSkills(st.Root, []string{".agents/skills"}); got != nil {
		t.Fatalf("expected nil outside a git work tree, got %v", got)
	}
}

func TestCheckWarnsOnTrackedGeneratedSkills(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	p := filepath.Join(st.Root, ".agents", "skills", "spec", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(p, []byte("# skill\n"), 0o644)
	if out, err := runGit(st.Root, "add", "-f", "--", ".agents/skills/spec/SKILL.md"); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	commit("track install")

	var buf bytes.Buffer
	// check must warn (printed) but not fail on this condition alone.
	_ = cmdCheck(&buf, &bytes.Buffer{})
	if !strings.Contains(buf.String(), "tracked file(s) under generated skill target") {
		t.Fatalf("check did not warn about tracked install:\n%s", buf.String())
	}
}

func TestSkillWarnsOnTrackedGeneratedInstalls(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	p := filepath.Join(st.Root, ".agents", "skills", "spec", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("# skill\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runGit(st.Root, "add", "-f", "--", ".agents/skills/spec/SKILL.md"); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	commit("track install")

	// The default listing surfaces the advisory.
	var buf bytes.Buffer
	_ = cmdSkill(&buf, &bytes.Buffer{}, nil)
	if !strings.Contains(buf.String(), "tracked file(s) under generated skill target") {
		t.Fatalf("spec skill did not warn about tracked install:\n%s", buf.String())
	}

	// The advisory is not a failure: check exits only on non-current skills.
	var checkBuf, checkErr bytes.Buffer
	_ = cmdSkill(&checkBuf, &checkErr, []string{"check"})
	if !strings.Contains(checkBuf.String(), "tracked file(s) under generated skill target") {
		t.Fatalf("spec skill check did not warn about tracked install:\n%s", checkBuf.String())
	}
}
