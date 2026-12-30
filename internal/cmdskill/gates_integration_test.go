package cmdskill_test

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func checkGateWarnings(t *testing.T, output string, names ...string) {
	t.Helper()
	if got := strings.Count(output, "WARN  skill gate "); got != len(names) {
		t.Fatalf("got %d gate warnings, want %d (%v):\n%s", got, len(names), names, output)
	}
	for _, name := range names {
		want := `WARN  skill gate "` + name + `" is installed but not enabled — add it to pre_apply_skills: or pre_accept_skills: to activate`
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in:\n%s", want, output)
		}
	}
}

func testGateSkill(name string) map[string]string {
	files := testutil.SimpleSkill(name, "Test gate.")
	files["pre-invoke.py"] = "raise RuntimeError('a check or sync must not run this hook')\n"
	return files
}

func TestDormantRepoSkillGate(t *testing.T) {
	st := repofixture.Setup(t)
	const base = "skill_targets: [.test-skills]\n"
	testutil.WriteGlobalConfig(t, "skills: [spec-ready, patterns, red-team]\npre_apply_skills: [spec-ready, red-team]\n")
	testutil.WriteFile(t, st, ".spec/config.yml", base)
	repofixture.WriteRepoSkill(t, st, "future-gate", testGateSkill("future-gate"))
	repofixture.WriteRepoSkill(t, st, "plain", testutil.SimpleSkill("plain", "No hook."))
	repofixture.WriteLibrarySkill(t, "disabled-gate", testGateSkill("disabled-gate"))

	var out bytes.Buffer
	if err := cmdcheck.CmdCheckScoped(&out, io.Discard, repo.CheckRepo); err == nil {
		t.Fatalf("check should fail on missing installs:\n%s", out.String())
	}
	checkGateWarnings(t, out.String())

	for _, tc := range []struct {
		name, settings string
		want           []string
	}{
		{"dormant", "", []string{"future-gate"}},
		{"pre-apply", "pre_apply_skills: [spec-ready, red-team, future-gate]\n", nil},
		{"pre-accept", "pre_accept_skills: [future-gate]\n", nil},
		{"suppressed", "lint_ignore: [dormant-skill-gate]\n", nil},
		{"lint-ignore-all", "lint_ignore: [all]\n", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configText := base + tc.settings
			testutil.WriteFile(t, st, ".spec/config.yml", configText)
			var out bytes.Buffer
			if err := cmdskill.CmdSync(&out, io.Discard, []string{"--quiet"}); err != nil {
				t.Fatalf("sync failed: %v\n%s", err, out.String())
			}
			checkGateWarnings(t, out.String(), tc.want...)
			if got := testutil.Slurp(config.RepoConfigPath(st.Root)); got != configText {
				t.Fatalf("sync changed repo config:\n%s", got)
			}
			if tc.name == "dormant" {
				// An exact copy also counts when symlinks aren't available.
				testutil.MaterializeInstall(t, filepath.Join(st.Root, ".test-skills", "future-gate"))
			}
			out.Reset()
			if err := cmdcheck.CmdCheck(&out, io.Discard); err != nil || !strings.Contains(out.String(), "OK  check passed") {
				t.Fatalf("check did not pass: %v\n%s", err, out.String())
			}
			checkGateWarnings(t, out.String(), tc.want...)
		})
	}

	// A missing source still counts as one failure; the installed gate does not.
	testutil.WriteFile(t, st, ".spec/config.yml", base+"skills: [missing-gate]\n")
	out.Reset()
	if err := cmdcheck.CmdCheck(&out, io.Discard); err == nil || err.Error() != "1 check failure(s)" {
		t.Fatalf("check should only count the orphaned skill: %v\n%s", err, out.String())
	}
	checkGateWarnings(t, out.String(), "future-gate")
	out.Reset()
	if err := cmdskill.CmdSync(&out, io.Discard, []string{"--quiet"}); err == nil || err.Error() != "1 skill path(s) not synced" {
		t.Fatalf("sync should only count the orphaned skill: %v\n%s", err, out.String())
	}
	checkGateWarnings(t, out.String(), "future-gate")
}

func TestDormantGlobalSkillGate(t *testing.T) {
	st := repofixture.Setup(t)
	// Seed the existing legacy enables explicitly so the test observes only
	// the effect of the advisory on config, not older-binary compatibility.
	const base = "skills: [spec-ready, patterns, red-team, global-gate]\nagent: claude\n"
	repofixture.WriteLibrarySkill(t, "global-gate", testGateSkill("global-gate"))
	repofixture.WriteLibrarySkill(t, "disabled-gate", testGateSkill("disabled-gate"))
	testutil.WriteFile(t, st, ".spec/config.yml", "pre_accept_skills: [red-team, global-gate]\n")
	for _, tc := range []struct {
		name, settings string
		want           []string
	}{
		{"dormant", "pre_apply_skills: [spec-ready]\n", []string{"global-gate", "red-team"}},
		{"pre-apply", "pre_apply_skills: [spec-ready, red-team, global-gate]\n", nil},
		{"pre-accept", "pre_accept_skills: [spec-ready, red-team, global-gate]\n", nil},
		{"suppressed", "lint_ignore: [dormant-skill-gate]\n", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configText := base + tc.settings
			testutil.WriteGlobalConfig(t, configText)
			var out bytes.Buffer
			if err := cmdskill.CmdSync(&out, io.Discard, []string{"--global", "--quiet"}); err != nil {
				t.Fatalf("global sync failed: %v\n%s", err, out.String())
			}
			checkGateWarnings(t, out.String(), tc.want...)
			if got := testutil.Slurp(config.GlobalConfigPath()); got != configText {
				t.Fatalf("global sync changed config:\n%s", got)
			}
			out.Reset()
			if err := cmdcheck.CmdCheckArgs(&out, io.Discard, []string{"--global"}); err != nil {
				t.Fatalf("global check failed: %v\n%s", err, out.String())
			}
			checkGateWarnings(t, out.String(), tc.want...)
		})
	}

	// Repo overrides affect the repo diagnostic, not the global diagnostic.
	// The repo's plain skill shadows the globally installed gate of that name.
	testutil.WriteGlobalConfig(t, base+"pre_accept_skills: [spec-ready, red-team, global-gate]\n")
	testutil.WriteFile(t, st, ".spec/config.yml", "pre_accept_skills: []\npre_apply_skills: [spec-ready]\n")
	repofixture.WriteRepoSkill(t, st, "global-gate", testutil.SimpleSkill("global-gate", "Repo override without a hook."))
	var out bytes.Buffer
	if err := cmdskill.CmdSync(&out, io.Discard, []string{"--quiet"}); err != nil {
		t.Fatalf("repo sync failed: %v\n%s", err, out.String())
	}
	checkGateWarnings(t, out.String(), "red-team")
	out.Reset()
	if err := cmdcheck.CmdCheckArgs(&out, io.Discard, []string{"--repo"}); err != nil {
		t.Fatalf("repo check failed: %v\n%s", err, out.String())
	}
	checkGateWarnings(t, out.String(), "red-team")
}
