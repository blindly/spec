package repo_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/testutil"
)

func TestRepositoryTemplateInDraftPrompt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".spec/templates/feature.md", "# {{.Title}}\n\n## Custom drafting prompt\n")
	testutil.WriteFile(t, st, ".spec/config.yml", "agent_cmd: sh draft.sh\n")
	testutil.WriteFile(t, st, "draft.sh", "grep -F '## Custom drafting prompt' >/dev/null || exit 1\nprintf '# Agent draft\\n'\n")
	if err := cmdspec.CmdDraftFeature(io.Discard, io.Discard, "Draft"); err != nil {
		t.Fatal(err)
	}
	if s := st.Get("FEAT-001"); s == nil || !strings.Contains(s.Body, "# Agent draft") {
		t.Fatalf("unexpected agent draft: %+v", s)
	}
}

// TASK-034: validate enforces the repo template's sections, not the
// built-in set — a spec in the repo format passes; a spec in the
// built-in format fails on the renamed required sections.
func TestValidateUsesRepoTemplateSections(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".spec/templates/feature.md",
		"# {{.Title}}\n\n## Goal\n\nTODO\n\n## Rollout\n\nTODO\n")

	testutil.WriteFile(t, st, "specs/features/FEAT-901-custom-format.md", `---
id: FEAT-901
status: draft
title: Custom format
type: feature
---

# Custom format

## Goal

Do x.

## Rollout

Ship it.
`)
	testutil.WriteFile(t, st, "specs/features/FEAT-902-builtin-format.md", `---
id: FEAT-902
status: draft
title: Builtin format
type: feature
---

# Builtin format

## Summary

Do x.

## Design

Ship it.

## Acceptance Criteria

- [x] done
`)

	var out bytes.Buffer
	if err := cmdcheck.CmdValidate(&out, io.Discard); err == nil {
		t.Fatal("builtin-format spec should fail under the repo template")
	}
	if strings.Contains(out.String(), "FEAT-901") {
		t.Fatalf("spec matching the repo template should validate:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "FEAT-902") ||
		!strings.Contains(out.String(), `missing section "Goal"`) {
		t.Fatalf("expected missing-section failure for builtin format:\n%s", out.String())
	}

	if err := os.Remove(filepath.Join(st.Root, ".spec", "templates", "feature.md")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := cmdcheck.CmdValidate(&out, io.Discard); err == nil {
		t.Fatal("without the override, the custom-format spec should fail on built-in sections")
	}
	if strings.Contains(out.String(), "FEAT-902") {
		t.Fatalf("builtin-format spec should validate without the override:\n%s", out.String())
	}
}

// TASK-035: the refine prompt names the repo template's required sections
// so the agent preserves repo-defined headings instead of drifting back to
// the built-in format.
func TestRefinePromptListsRepoTemplateSections(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".spec/templates/feature.md",
		"# {{.Title}}\n\n## 5. Quality Attributes\n\nTODO\n\n## 10. SDD Artifacts\n\nTODO\n")
	testutil.WriteFile(t, st, ".spec/config.yml", "design_agent_cmd: sh refine.sh\n")
	testutil.WriteFile(t, st, "refine.sh",
		"grep -F 'required sections are: 5. Quality Attributes, 10. SDD Artifacts' >/dev/null || exit 1\n"+
			"cat >/dev/null\nprintf '# X\\n\\n## 5. Quality Attributes\\n\\nx\\n\\n## 10. SDD Artifacts\\n\\ny\\n'\n")
	testutil.WriteFile(t, st, "specs/features/FEAT-001-x.md", `---
id: FEAT-001
status: draft
title: X
type: feature
---

# X

## 5. Quality Attributes

TODO

## 10. SDD Artifacts

TODO
`)
	if err := cmdspec.CmdRefine(io.Discard, io.Discard, "FEAT-001"); err != nil {
		t.Fatal(err)
	}
	if s := st.Get("FEAT-001"); s == nil || !strings.Contains(s.Body, "## 5. Quality Attributes") {
		t.Fatalf("refine dropped repo template sections: %+v", s)
	}
}
