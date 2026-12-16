package main

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNewHelpDocumentsRepositoryTemplates(t *testing.T) {
	for _, args := range [][]string{{"help", "new"}, {"new", "--help"}} {
		var out bytes.Buffer
		if code := run(args, &out, io.Discard); code != 0 {
			t.Fatalf("%v exited %d", args, code)
		}
		for _, want := range []string{
			".spec/templates/<type>.md",
			"project, feature, task, or adr",
			"Ideas always use the built-in template",
			"{{.Title}}",
			"frontmatter",
		} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%v output missing %q:\n%s", args, want, out.String())
			}
		}
	}
}

func TestRepositoryTemplatesCreateAndDraft(t *testing.T) {
	st, srv, token := setupWeb(t)
	if err := os.Chdir(filepath.Join(st.Root, ".spec")); err != nil {
		t.Fatal(err)
	}
	for _, specType := range []string{"project", "feature", "task", "adr"} {
		writeFile(t, st, ".spec/templates/"+specType+".md", "# {{.Title}}\n\n"+specType+" prompt at 100%\n")
		title := "New " + specType
		if err := cmdNew(io.Discard, io.Discard, specType, title); err != nil {
			t.Fatal(err)
		}
		s := st.Get(prefixes[specType] + "-001")
		if s == nil || s.Type() != specType || s.Title() != title ||
			!strings.Contains(s.Body, "# "+title+"\n\n"+specType+" prompt at 100%") {
			t.Fatalf("unexpected %s spec: %+v", specType, s)
		}
	}
	resp := postForm(t, srv.URL+"/new", url.Values{"token": {token}, "type": {"feature"}, "title": {"Web feature"}})
	resp.Body.Close()
	if s := st.Get("FEAT-002"); resp.StatusCode != http.StatusSeeOther ||
		s == nil || !strings.Contains(s.Body, "# Web feature\n\nfeature prompt at 100%") {
		t.Fatalf("web creation returned %d, spec %+v", resp.StatusCode, s)
	}

	writeFile(t, st, ".spec/config.yml", "agent: none\n")
	if err := cmdDraftFeature(io.Discard, io.Discard, "Offline feature"); err != nil {
		t.Fatal(err)
	}
	if s := st.Get("FEAT-003"); s == nil || !strings.Contains(s.Body, "# Offline feature\n\nfeature prompt at 100%") {
		t.Fatalf("unexpected offline draft: %+v", s)
	}
}

func TestRepositoryTemplateInDraftPrompt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := setupRepo(t)
	writeFile(t, st, ".spec/templates/feature.md", "# {{.Title}}\n\n## Custom drafting prompt\n")
	writeFile(t, st, ".spec/config.yml", "agent_cmd: sh draft.sh\n")
	writeFile(t, st, "draft.sh", "grep -F '## Custom drafting prompt' >/dev/null || exit 1\nprintf '# Agent draft\\n'\n")
	if err := cmdDraftFeature(io.Discard, io.Discard, "Draft"); err != nil {
		t.Fatal(err)
	}
	if s := st.Get("FEAT-001"); s == nil || !strings.Contains(s.Body, "# Agent draft") {
		t.Fatalf("unexpected agent draft: %+v", s)
	}
}

func TestRepositoryTemplatePromotion(t *testing.T) {
	st := setupRepo(t)
	idea := newIdea(t, st, "Pick a database", nil)
	writeFile(t, st, "specs/inbox/"+filepath.Base(idea.Path), dumpFrontmatter(idea.Meta, "# Pick a database\n\n## Notes\n\nEvaluate SQLite.\n"))
	const templatePath = ".spec/templates/adr.md"
	for _, bad := range []string{" \n", "---\ntitle: Override\n---\n# Title\n"} {
		writeFile(t, st, templatePath, bad)
		_, err := promoteIdea(st, idea.ID(), "adr", false)
		if err == nil || !strings.Contains(err.Error(), filepath.FromSlash(templatePath)) {
			t.Fatalf("expected a template error with its path, got %v", err)
		}
		if _, err := os.Stat(idea.Path); err != nil || st.Get("ADR-001") != nil {
			t.Fatalf("invalid template changed the source or created an ADR: %v", err)
		}
	}
	writeFile(t, st, templatePath, "# {{.Title}}\n\n## Context\nTODO: keep this prompt.\n")
	s, err := promoteIdea(st, idea.ID(), "adr", false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.Body, "## Context\n\nEvaluate SQLite.\n\nTODO: keep this prompt.") ||
		metaGet(s.Meta, "promoted_from", "") != idea.ID() {
		t.Fatalf("unexpected promoted spec: %+v", s)
	}
}

// TASK-034: validate enforces the repo template's sections, not the
// built-in set — a spec in the repo format passes; a spec in the
// built-in format fails on the renamed required sections.
func TestValidateUsesRepoTemplateSections(t *testing.T) {
	st := setupRepo(t)
	writeFile(t, st, ".spec/templates/feature.md",
		"# {{.Title}}\n\n## Goal\n\nTODO\n\n## Rollout\n\nTODO\n")

	writeFile(t, st, "specs/features/FEAT-901-custom-format.md", `---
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
	writeFile(t, st, "specs/features/FEAT-902-builtin-format.md", `---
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
	if err := cmdValidate(&out, io.Discard); err == nil {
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
	if err := cmdValidate(&out, io.Discard); err == nil {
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
	st := setupRepo(t)
	writeFile(t, st, ".spec/templates/feature.md",
		"# {{.Title}}\n\n## 5. Quality Attributes\n\nTODO\n\n## 10. SDD Artifacts\n\nTODO\n")
	writeFile(t, st, ".spec/config.yml", "design_agent_cmd: sh refine.sh\n")
	writeFile(t, st, "refine.sh",
		"grep -F 'required sections are: 5. Quality Attributes, 10. SDD Artifacts' >/dev/null || exit 1\n"+
			"cat >/dev/null\nprintf '# X\\n\\n## 5. Quality Attributes\\n\\nx\\n\\n## 10. SDD Artifacts\\n\\ny\\n'\n")
	writeFile(t, st, "specs/features/FEAT-001-x.md", `---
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
	if err := cmdRefine(io.Discard, io.Discard, "FEAT-001"); err != nil {
		t.Fatal(err)
	}
	if s := st.Get("FEAT-001"); s == nil || !strings.Contains(s.Body, "## 5. Quality Attributes") {
		t.Fatalf("refine dropped repo template sections: %+v", s)
	}
}
