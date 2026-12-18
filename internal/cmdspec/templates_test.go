package cmdspec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestRepositoryTemplatePromotion(t *testing.T) {
	st := testutil.SetupFiles(t)
	idea := repofixture.NewIdea(t, st, "Pick a database", nil)
	testutil.WriteFile(t, st, "specs/inbox/"+filepath.Base(idea.Path), spec.DumpFrontmatter(idea.Meta, "# Pick a database\n\n## Notes\n\nEvaluate SQLite.\n"))
	const templatePath = ".spec/templates/adr.md"
	for _, bad := range []string{" \n", "---\ntitle: Override\n---\n# Title\n"} {
		testutil.WriteFile(t, st, templatePath, bad)
		_, err := PromoteIdea(st, idea.ID(), "adr", false)
		if err == nil || !strings.Contains(err.Error(), filepath.FromSlash(templatePath)) {
			t.Fatalf("expected a template error with its path, got %v", err)
		}
		if _, err := os.Stat(idea.Path); err != nil || st.Get("ADR-001") != nil {
			t.Fatalf("invalid template changed the source or created an ADR: %v", err)
		}
	}
	testutil.WriteFile(t, st, templatePath, "# {{.Title}}\n\n## Context\nTODO: keep this prompt.\n")
	s, err := PromoteIdea(st, idea.ID(), "adr", false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.Body, "## Context\n\nEvaluate SQLite.\n\nTODO: keep this prompt.") ||
		spec.MetaGet(s.Meta, "promoted_from", "") != idea.ID() {
		t.Fatalf("unexpected promoted spec: %+v", s)
	}
}
