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
