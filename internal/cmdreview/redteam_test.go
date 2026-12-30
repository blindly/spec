package cmdreview

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestRedTeamHookScopeAndSetupFailures(t *testing.T) {
	st := repofixture.Setup(t)
	skill := t.TempDir()
	t.Setenv("SPEC_REPO_ROOT", st.Root)
	t.Setenv("SPEC_SKILL_DIR", skill)
	t.Setenv(redTeamDeadlineEnv, "")
	t.Setenv("SPEC_APPLY_TARGETS", "")
	if err := os.Unsetenv("SPEC_APPLY_TARGETS"); err != nil {
		t.Fatal(err)
	}
	for file, metadata := range map[string]string{
		"tasks/x.md":           "id: TASK-001\ntype: task",
		"project/x.md":         "id: PROJ-001\ntype: project",
		"inbox/x.md":           "id: IDEA-001\ntype: idea",
		"imported/x.md":        "id: DOC-001\ntype: imported",
		"features/x.md":        "id: FEAT-001\ntype: feature\nstatus: implemented",
		"archive/adr/x.md":     "id: ADR-001\ntype: adr",
		"features/FEAT-002.md": "id: FEAT-002\ntype: feature\nstatus: proposed",
		"features/a.md":        "id: FEAT-003\ntype: feature",
		"features/b.md":        "id: FEAT-003\ntype: feature",
	} {
		testutil.WriteFile(t, st, "specs/"+file, "---\n"+metadata+"\n---\n# Test spec\n")
	}

	t.Setenv("SPEC_ACCEPT_TARGETS", "TASK-001,PROJ-001,IDEA-001,DOC-001,FEAT-001,ADR-001,TASK-001")
	var out bytes.Buffer
	// Skips need neither a reviewer nor review instructions.
	if err := CmdRedTeamHook(&out, io.Discard); err != nil {
		t.Fatal(err)
	}
	testutil.WantText(t, out.String(), "TASK-001 skipped (task", "PROJ-001 skipped (project", "IDEA-001 skipped (idea", "DOC-001 skipped (imported", "FEAT-001 skipped (implemented)", "ADR-001 skipped (archived)")
	if strings.Count(out.String(), "TASK-001") != 1 {
		t.Fatal("a repeated id was not deduplicated")
	}

	for _, tc := range []struct{ targets, want string }{
		{"", "malformed SPEC_ACCEPT_TARGETS"},
		{"TASK-001,", "malformed SPEC_ACCEPT_TARGETS"},
		{"../../FEAT-001", "malformed SPEC_ACCEPT_TARGETS"},
		{"FEAT-999", "expected one readable spec for FEAT-999, found 0"},
		{"FEAT-003", "expected one readable spec for FEAT-003, found 2"},
		{"FEAT-002", "read review instructions"},
	} {
		t.Run(tc.targets, func(t *testing.T) {
			t.Setenv("SPEC_ACCEPT_TARGETS", tc.targets)
			if err := CmdRedTeamHook(io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
	t.Run("pre-apply", func(t *testing.T) {
		t.Setenv("SPEC_APPLY_TARGETS", "FEAT-002")
		if err := CmdRedTeamHook(io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "not pre_apply_skills") {
			t.Fatalf("expected operation error, got %v", err)
		}
	})
	t.Run("no agent", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("review design"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("SPEC_ACCEPT_TARGETS", "FEAT-002")
		if err := CmdRedTeamHook(io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "configure a review agent") {
			t.Fatalf("expected agent setup error, got %v", err)
		}
	})
}

func TestRedTeamFindingValidation(t *testing.T) {
	targets := []spec.Spec{{Path: "FEAT-001.md", Body: "# Example\n\n## Design\n"}}
	critical := `{"id":"FEAT-001","section":"Design","severity":"critical","status":"likely","title":"Deadlock","evidence":"Trigger"}`
	for _, tc := range []struct {
		name, response string
		blocked        bool
		wantWarning    bool
	}{
		{"fenced JSON", "```json\n[" + critical + "]\n```", true, false},
		{"valid alongside malformed", "[false," + critical + "]", true, true},
		{"irrelevant section", "[" + strings.Replace(critical, "Design", "Missing", 1) + "]", false, true},
		{"irrelevant target", "[" + strings.Replace(critical, "FEAT-001", "FEAT-002", 1) + "]", false, true},
		{"no evidence", "[" + strings.Replace(critical, "Trigger", "", 1) + "]", false, true},
		{"null is not clean", "null", false, true},
		{"clean", "[]", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errs bytes.Buffer
			err := reportRedTeamFindings(&out, &errs, targets, tc.response)
			if (err != nil) != tc.blocked || (errs.Len() != 0) != tc.wantWarning {
				t.Fatalf("unexpected verdict: %v\nstdout: %s\nstderr: %s", err, &out, &errs)
			}
			if tc.blocked {
				testutil.WantText(t, out.String(), "blocking: critical", "FEAT-001 / Design", "Trigger")
			}
		})
	}
}
