package cmdspec

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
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
	files := testutil.SimpleSkill(name, "hook")
	if script != "" {
		files["pre-invoke.py"] = script
	}
	repofixture.WriteLibrarySkill(t, name, files)
	return cmdskill.LibrarySkillDir(name)
}

func TestPreApplySkillHookRefreshesPrompt(t *testing.T) {
	st := repofixture.Setup(t)
	hookDir := writePreApplyHookSkill(t, "hookskill", preApplyConvertingHook)
	testutil.FakeApplyAgent(t, st, "skills: [hookskill]\npre_apply_skills: [hookskill]\n")
	id := testutil.FeatureWithStatus(t, st, "convert me", "accepted")
	t.Setenv("FAKE_IMPLEMENT", id)
	t.Setenv("FAKE_REQUIRE_PROMPT", "hook conversion marker")
	t.Setenv("SPEC_REPO_ROOT", "wrong")
	t.Setenv("SPEC_APPLY_TARGETS", "wrong")
	t.Setenv("SPEC_SKILL_DIR", "wrong")

	out, err := runApply([]string{id}, ApplyOpts{}, "")
	if err != nil {
		t.Fatalf("apply with pre-apply hook failed: %v\n%s", err, out)
	}
	env := testutil.ReadTextFile(t, filepath.Join(st.Root, "hook-env.txt"))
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
	st := repofixture.Setup(t)
	testutil.WriteFile(t, st, ".devin/skills/manualhook/SKILL.md", "---\nname: manualhook\ndescription: hook\n---\n")
	testutil.WriteFile(t, st, ".devin/skills/manualhook/pre-invoke.py", preApplyConvertingHook)
	testutil.FakeApplyAgent(t, st, "pre_apply_skills: [manualhook]\n")
	id := testutil.FeatureWithStatus(t, st, "manual hook", "accepted")
	t.Setenv("FAKE_IMPLEMENT", id)

	out, err := runApply([]string{id}, ApplyOpts{}, "")
	if err != nil {
		t.Fatalf("manual installed skill hook did not run: %v\n%s", err, out)
	}
	if !strings.Contains(testutil.ReadTextFile(t, filepath.Join(st.Root, "hook-env.txt")), "targets="+id) {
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
			st := repofixture.Setup(t)
			tc.setupSkill(t)
			testutil.FakeApplyAgent(t, st, tc.config)
			id := testutil.FeatureWithStatus(t, st, "must not run", "accepted")
			t.Setenv("FAKE_IMPLEMENT", id)

			out, err := runApply([]string{id}, ApplyOpts{}, "")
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

// FEAT-070: a repository can opt into the managed global readiness hook with
// pre_apply_skills alone — no skills: entry or repo-owned copy is needed.
func TestPreApplyManagedSpecReadyHook(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.FakeApplyAgent(t, st, "pre_apply_skills: [spec-ready]\n")
	specID, err := st.Create("feature", "managed ready hook", "# managed ready hook\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", map[string][]string{"status": {"accepted"}, "covers": {"hooktest.go"}})
	if err != nil {
		t.Fatal(err)
	}
	// Keep the test hermetic: the hook's validation subprocess uses this
	// root-local spec command rather than whichever spec happens to be on PATH.
	if err := os.WriteFile(filepath.Join(st.Root, "spec"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_IMPLEMENT", specID.ID())

	out, err := runApply([]string{specID.ID()}, ApplyOpts{}, "")
	if err != nil {
		t.Fatalf("managed spec-ready hook apply failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "── pre-apply spec-ready") || !strings.Contains(out, "OK    pre-apply spec-ready") {
		t.Fatalf("managed spec-ready hook did not run:\n%s", out)
	}
}

// FEAT-070: when the managed global library copy is missing, pre-apply
// resolution fails with the repair action rather than a generic orphan error.
func TestPreApplySpecReadyMissingManagedLibrary(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.FakeApplyAgent(t, st, "pre_apply_skills: [spec-ready]\n")
	if err := os.RemoveAll(cmdskill.LibrarySkillDir("spec-ready")); err != nil {
		t.Fatal(err)
	}
	id := testutil.FeatureWithStatus(t, st, "missing managed hook", "accepted")
	t.Setenv("FAKE_IMPLEMENT", id)

	out, err := runApply([]string{id}, ApplyOpts{}, "")
	if err == nil || !strings.Contains(err.Error(), "spec sync --global") {
		t.Fatalf("expected missing managed library repair error, got %v\n%s", err, out)
	}
	if strings.Contains(out, "Applying "+id) {
		t.Fatal("agent ran despite missing managed hook library")
	}
}

// FEAT-070: an explicit .spec/skills/spec-ready fork wins for pre-apply
// hook resolution even though the managed copy is global.
func TestPreApplySpecReadyRepoOverride(t *testing.T) {
	st := repofixture.Setup(t)
	repofixture.WriteRepoSkill(t, st, "spec-ready", testutil.SimpleSkill("spec-ready", "repo override"))
	cfg := config.LoadConfig(st.Root)
	dir, err := preApplySkillDir(st, cfg, "spec-ready")
	if err != nil {
		t.Fatal(err)
	}
	if dir != cmdskill.RepoSkillDir(st.Root, "spec-ready") {
		t.Fatalf("pre-apply spec-ready dir = %q, want repo override %q", dir, cmdskill.RepoSkillDir(st.Root, "spec-ready"))
	}
}

// FEAT-070: the distributed readiness hook enforces its target-spec rules,
// fails validation failures, and leaves specs untouched.
func TestSpecReadyHookReadinessRules(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake validate command")
	}
	root := t.TempDir()
	hookDir := filepath.Join(root, "hook")
	embedded, err := cmdskill.EmbeddedSkillFiles("spec-ready")
	if err != nil {
		t.Fatal(err)
	}
	if err := cmdskill.WriteSkillFiles(hookDir, embedded); err != nil {
		t.Fatal(err)
	}
	validate := filepath.Join(root, "spec")
	writeValidate := func(success bool) {
		t.Helper()
		script := "#!/bin/sh\nexit 0\n"
		if !success {
			script = "#!/bin/sh\necho validation broke\nexit 3\n"
		}
		if err := os.WriteFile(validate, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeValidate(true)

	targetPath := filepath.Join(root, "specs", "features", "FEAT-001-ready.md")
	writeTarget := func(text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(targetPath, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	validFeature := `---
covers: [x.go]
created: 2026-12-05
id: FEAT-001
status: accepted
title: ready
type: feature
---
# ready

## Summary

s

## Acceptance Criteria

- [ ] x
`
	python, err := pythonInterpreter()
	if err != nil {
		t.Skip("python hook runtime unavailable")
	}
	runHookWithEnv := func(target, targetEnv string) (string, error) {
		t.Helper()
		cmd := exec.Command(python, "pre-invoke.py")
		cmd.Dir = hookDir
		cmd.Env = append(envWithout(os.Environ(), "SPEC_REPO_ROOT", "SPEC_APPLY_TARGETS", "SPEC_ACCEPT_TARGETS", "SPEC_SKILL_DIR"),
			"SPEC_REPO_ROOT="+root,
			targetEnv+"="+target,
			"SPEC_SKILL_DIR="+hookDir,
		)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	runHook := func(target string) (string, error) {
		return runHookWithEnv(target, "SPEC_APPLY_TARGETS")
	}

	writeTarget(validFeature)
	before := testutil.ReadTextFile(t, targetPath)
	out, err := runHook("FEAT-001")
	if err != nil {
		t.Fatalf("valid target failed spec-ready: %v\n%s", err, out)
	}
	if after := testutil.ReadTextFile(t, targetPath); after != before {
		t.Fatal("spec-ready modified the target spec")
	}

	out, err = runHookWithEnv("FEAT-001", "SPEC_ACCEPT_TARGETS")
	if err != nil {
		t.Fatalf("valid accept target failed spec-ready: %v\n%s", err, out)
	}

	cases := []struct {
		name string
		text string
		want string
	}{
		{
			name: "placeholder",
			text: strings.Replace(validFeature, "## Summary\n\ns", "## Summary\n\nTODO", 1),
			want: "unresolved template placeholder",
		},
		{
			name: "missing covers",
			text: strings.Replace(validFeature, "covers: [x.go]\n", "", 1),
			want: "no covers: declaration",
		},
		{
			name: "acceptance without checkbox",
			text: strings.Replace(validFeature, "- [ ] x", "plain criterion", 1),
			want: "no checkbox acceptance criteria",
		},
		{
			name: "task missing spec impact",
			text: strings.Replace(strings.Replace(validFeature, "type: feature", "type: task", 1), "## Acceptance Criteria\n\n- [ ] x", "## Spec Impact", 1),
			want: "no Spec Impact content",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			writeTarget(tc.text)
			out, err := runHook("FEAT-001")
			if err == nil {
				t.Fatalf("spec-ready unexpectedly passed:\n%s", out)
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("spec-ready failure missing %q:\n%s", tc.want, out)
			}
		})
	}

	writeTarget(validFeature)
	writeValidate(false)
	out, err = runHook("FEAT-001")
	if err == nil || !strings.Contains(out, "spec validate failed") || !strings.Contains(out, "validation broke") {
		t.Fatalf("validation failure was not reported: %v\n%s", err, out)
	}
	if after := testutil.ReadTextFile(t, targetPath); after != validFeature {
		t.Fatal("spec-ready modified the target spec on failure")
	}
}

func TestPreApplyMissingPython(t *testing.T) {
	st := repofixture.Setup(t)
	writePreApplyHookSkill(t, "hookskill", preApplyConvertingHook)
	testutil.FakeApplyAgent(t, st, "skills: [hookskill]\npre_apply_skills: [hookskill]\n")
	id := testutil.FeatureWithStatus(t, st, "no python", "accepted")
	t.Setenv("PATH", t.TempDir())

	out, err := runApply([]string{id}, ApplyOpts{}, "")
	if err == nil || !strings.Contains(err.Error(), "no Python interpreter") {
		t.Fatalf("expected missing Python error, got %v\n%s", err, out)
	}
	if strings.Contains(out, "Applying "+id) {
		t.Fatal("agent ran without Python")
	}
}

func TestPreApplyHooksRunOnceForMultipleTargets(t *testing.T) {
	st := repofixture.Setup(t)
	writePreApplyHookSkill(t, "hookskill", `import os
from pathlib import Path
root = Path(os.environ["SPEC_REPO_ROOT"])
count = root / "hook-count"
n = int(count.read_text()) if count.exists() else 0
count.write_text(str(n + 1))
(root / "hook-targets").write_text(os.environ["SPEC_APPLY_TARGETS"])
`)
	testutil.FakeApplyAgent(t, st, "skills: [hookskill]\npre_apply_skills: [hookskill]\n")
	a := testutil.FeatureWithStatus(t, st, "first", "accepted")
	b := testutil.FeatureWithStatus(t, st, "second", "accepted")
	t.Setenv("FAKE_IMPLEMENT", a+" "+b)

	out, err := runApply([]string{a, b}, ApplyOpts{}, "")
	if err != nil {
		t.Fatalf("multi-target apply failed: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(testutil.ReadTextFile(t, filepath.Join(st.Root, "hook-count"))); got != "1" {
		t.Fatalf("hook ran %s times, want 1", got)
	}
	if got := strings.TrimSpace(testutil.ReadTextFile(t, filepath.Join(st.Root, "hook-targets"))); got != a+","+b {
		t.Fatalf("hook targets %q, want %q", got, a+","+b)
	}
}

func TestPreApplyHooksDoNotRunForPrint(t *testing.T) {
	st := repofixture.Setup(t)
	writePreApplyHookSkill(t, "hookskill", preApplyConvertingHook)
	testutil.FakeApplyAgent(t, st, "skills: [hookskill]\npre_apply_skills: [hookskill]\n")
	id := testutil.FeatureWithStatus(t, st, "print conversion", "proposed")

	out, err := runApply([]string{id}, ApplyOpts{Print: true}, "")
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
	st := repofixture.Setup(t)
	commit := testutil.GitInit(t, st)
	writePreApplyHookSkill(t, "hookskill", preApplyConvertingHook)
	id := testutil.FeatureWithStatus(t, st, "worktree conversion", "accepted")
	testutil.FakeApplyAgent(t, st, "skills: [hookskill]\npre_apply_skills: [hookskill]\n")
	commit("setup pre-apply worktree")
	t.Setenv("FAKE_IMPLEMENT", id)
	t.Setenv("FAKE_WRITE", "agent-worktree-change.txt")
	t.Setenv("FAKE_REQUIRE_PROMPT", "hook conversion marker")

	out, err := runApply([]string{id}, ApplyOpts{Worktree: true}, "")
	if err != nil {
		t.Fatalf("worktree apply with hook failed: %v\n%s", err, out)
	}
	if got := testutil.ReadTextFile(t, filepath.Join(st.Root, "hook-env.txt")); !strings.Contains(got, "targets="+id) {
		t.Fatalf("hook edit was not imported from worktree:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(st.Root, "agent-worktree-change.txt")); err != nil {
		t.Fatal("agent worktree change missing after hooked apply")
	}
}
