package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const preApplyConvertingHook = `import os
from pathlib import Path

root = Path(os.environ["SPEC_REPO_ROOT"])
targets = os.environ["SPEC_APPLY_TARGETS"]
(root / "hook-env.txt").write_text(
    "cwd=" + os.getcwd() + "\n"
    + "root=" + str(root) + "\n"
    + "targets=" + targets + "\n"
    + "skill=" + os.environ["SPEC_SKILL_DIR"] + "\n"
)
for spec in (root / "specs" / "features").glob("*.md"):
    if targets in spec.name:
        text = spec.read_text()
        spec.write_text(text.replace("## Summary\n\ns", "## Summary\n\nhook conversion marker"))
`

func writePreApplyHookSkill(t *testing.T, name, script string) string {
	t.Helper()
	files := simpleSkill(name, "hook")
	if script != "" {
		files["pre-invoke.py"] = script
	}
	writeLibrarySkill(t, name, files)
	return librarySkillDir(name)
}

func readTextFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestPreApplySkillHookRefreshesPrompt(t *testing.T) {
	st := setupRepo(t)
	hookDir := writePreApplyHookSkill(t, "hookskill", preApplyConvertingHook)
	fakeApplyAgent(t, st, "skills: [hookskill]\npre_apply_skills: [hookskill]\n")
	id := featureWithStatus(t, st, "convert me", "accepted")
	t.Setenv("FAKE_IMPLEMENT", id)
	t.Setenv("FAKE_REQUIRE_PROMPT", "hook conversion marker")
	t.Setenv("SPEC_REPO_ROOT", "wrong")
	t.Setenv("SPEC_APPLY_TARGETS", "wrong")
	t.Setenv("SPEC_SKILL_DIR", "wrong")

	out, err := runApply([]string{id}, applyOpts{}, "")
	if err != nil {
		t.Fatalf("apply with pre-apply hook failed: %v\n%s", err, out)
	}
	env := readTextFile(t, filepath.Join(st.Root, "hook-env.txt"))
	wantDir, err := filepath.EvalSymlinks(hookDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"cwd=" + wantDir,
		"root=" + st.Root,
		"targets=" + id,
		"skill=" + wantDir,
	} {
		if !strings.Contains(env, want) {
			t.Fatalf("hook environment missing %q:\n%s", want, env)
		}
	}
	pre := strings.Index(out, "── pre-apply hookskill")
	apply := strings.Index(out, "Applying "+id)
	if pre < 0 || apply < 0 || pre > apply {
		t.Fatalf("hook did not run before apply:\n%s", out)
	}
}

func TestPreApplyManualInstalledSkill(t *testing.T) {
	st := setupRepo(t)
	writeFile(t, st, ".devin/skills/manualhook/SKILL.md", "---\nname: manualhook\ndescription: hook\n---\n")
	writeFile(t, st, ".devin/skills/manualhook/pre-invoke.py", preApplyConvertingHook)
	fakeApplyAgent(t, st, "pre_apply_skills: [manualhook]\n")
	id := featureWithStatus(t, st, "manual hook", "accepted")
	t.Setenv("FAKE_IMPLEMENT", id)

	out, err := runApply([]string{id}, applyOpts{}, "")
	if err != nil {
		t.Fatalf("manual installed skill hook did not run: %v\n%s", err, out)
	}
	if !strings.Contains(readTextFile(t, filepath.Join(st.Root, "hook-env.txt")), "targets="+id) {
		t.Fatal("manual hook did not receive the apply target")
	}
}

func TestPreApplySkillHookFailures(t *testing.T) {
	cases := []struct {
		name       string
		setupSkill func(t *testing.T)
		config     string
		want       string
	}{
		{
			name:       "missing skill",
			setupSkill: func(t *testing.T) {},
			config:     "pre_apply_skills: [missing]\n",
			want:       "not found",
		},
		{
			name: "missing hook file",
			setupSkill: func(t *testing.T) {
				writePreApplyHookSkill(t, "hookskill", "")
			},
			config: "skills: [hookskill]\npre_apply_skills: [hookskill]\n",
			want:   "has no pre-invoke.py",
		},
		{
			name: "failing hook",
			setupSkill: func(t *testing.T) {
				writePreApplyHookSkill(t, "hookskill", "raise SystemExit(3)\n")
			},
			config: "skills: [hookskill]\npre_apply_skills: [hookskill]\n",
			want:   "failed",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := setupRepo(t)
			tc.setupSkill(t)
			fakeApplyAgent(t, st, tc.config)
			id := featureWithStatus(t, st, "must not run", "accepted")
			t.Setenv("FAKE_IMPLEMENT", id)

			out, err := runApply([]string{id}, applyOpts{}, "")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected hook error containing %q, got %v\n%s", tc.want, err, out)
			}
			if strings.Contains(out, "Applying "+id) {
				t.Fatalf("agent ran despite hook failure:\n%s", out)
			}
			if st.Get(id).Status() != "accepted" {
				t.Fatal("agent changed the spec despite hook failure")
			}
		})
	}
}

func TestPreApplyMissingPython(t *testing.T) {
	st := setupRepo(t)
	writePreApplyHookSkill(t, "hookskill", preApplyConvertingHook)
	fakeApplyAgent(t, st, "skills: [hookskill]\npre_apply_skills: [hookskill]\n")
	id := featureWithStatus(t, st, "no python", "accepted")
	t.Setenv("PATH", t.TempDir())

	out, err := runApply([]string{id}, applyOpts{}, "")
	if err == nil || !strings.Contains(err.Error(), "no Python interpreter") {
		t.Fatalf("expected missing Python error, got %v\n%s", err, out)
	}
	if strings.Contains(out, "Applying "+id) {
		t.Fatal("agent ran without Python")
	}
}

func TestPreApplyHooksRunOnceForMultipleTargets(t *testing.T) {
	st := setupRepo(t)
	writePreApplyHookSkill(t, "hookskill", `import os
from pathlib import Path
root = Path(os.environ["SPEC_REPO_ROOT"])
count = root / "hook-count"
n = int(count.read_text()) if count.exists() else 0
count.write_text(str(n + 1))
(root / "hook-targets").write_text(os.environ["SPEC_APPLY_TARGETS"])
`)
	fakeApplyAgent(t, st, "skills: [hookskill]\npre_apply_skills: [hookskill]\n")
	a := featureWithStatus(t, st, "first", "accepted")
	b := featureWithStatus(t, st, "second", "accepted")
	t.Setenv("FAKE_IMPLEMENT", a+" "+b)

	out, err := runApply([]string{a, b}, applyOpts{}, "")
	if err != nil {
		t.Fatalf("multi-target apply failed: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(readTextFile(t, filepath.Join(st.Root, "hook-count"))); got != "1" {
		t.Fatalf("hook ran %s times, want 1", got)
	}
	if got := strings.TrimSpace(readTextFile(t, filepath.Join(st.Root, "hook-targets"))); got != a+","+b {
		t.Fatalf("hook targets %q, want %q", got, a+","+b)
	}
}

func TestPreApplyHooksDoNotRunForPrint(t *testing.T) {
	st := setupRepo(t)
	writePreApplyHookSkill(t, "hookskill", preApplyConvertingHook)
	fakeApplyAgent(t, st, "skills: [hookskill]\npre_apply_skills: [hookskill]\n")
	id := featureWithStatus(t, st, "print conversion", "proposed")

	out, err := runApply([]string{id}, applyOpts{Print: true}, "")
	if err != nil {
		t.Fatalf("--print with hook failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(st.Root, "hook-env.txt")); !os.IsNotExist(err) {
		t.Fatal("--print ran the pre-apply hook")
	}
	if strings.Contains(out, "hook conversion marker") {
		t.Fatalf("printed prompt unexpectedly includes hook edit:\n%s", out)
	}
}

func TestPreApplyHookWorktree(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	writePreApplyHookSkill(t, "hookskill", preApplyConvertingHook)
	id := featureWithStatus(t, st, "worktree conversion", "accepted")
	fakeApplyAgent(t, st, "skills: [hookskill]\npre_apply_skills: [hookskill]\n")
	commit("setup pre-apply worktree")
	t.Setenv("FAKE_IMPLEMENT", id)
	t.Setenv("FAKE_WRITE", "agent-worktree-change.txt")
	t.Setenv("FAKE_REQUIRE_PROMPT", "hook conversion marker")

	out, err := runApply([]string{id}, applyOpts{Worktree: true}, "")
	if err != nil {
		t.Fatalf("worktree apply with hook failed: %v\n%s", err, out)
	}
	if got := readTextFile(t, filepath.Join(st.Root, "hook-env.txt")); !strings.Contains(got, "targets="+id) {
		t.Fatalf("hook edit was not imported from worktree:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(st.Root, "agent-worktree-change.txt")); err != nil {
		t.Fatal("agent worktree change missing after hooked apply")
	}
}
