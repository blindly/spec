package repofixture

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
)

func NewIdea(t *testing.T, st spec.Store, title string, extra map[string][]string) spec.Spec {
	t.Helper()
	s, err := st.Create("idea", title, repo.TemplateFor("idea", title), extra)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func WritePersona(t *testing.T, st spec.Store, name, content string) {
	t.Helper()
	dir := repo.PersonaDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func CreateTyped(t *testing.T, st spec.Store, typ, title, status string) spec.Spec {
	t.Helper()
	body := repo.TemplateFor(typ, title)
	if typ == "imported" {
		body = "# " + title + "\n\nreference\n"
	}
	s, err := st.Create(typ, title, body, map[string][]string{"status": {status}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// WriteLibrarySkill creates a library skill at ~/.config/spec/skills/<name>/.
func WriteLibrarySkill(t *testing.T, name string, files map[string]string) {
	t.Helper()
	dir := cmdskill.LibrarySkillDir(name)
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func WriteRepoSkill(t *testing.T, st spec.Store, name string, files map[string]string) {
	t.Helper()
	dir := cmdskill.RepoSkillDir(st.Root, name)
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Setup initializes a repository with managed skills, as the CLI does.
func Setup(t *testing.T) spec.Store {
	t.Helper()
	return testutil.SetupRepo(t, func() error { return initialize(t) })
}

// initialize runs cmdskill.Initialize with output captured so a failed init
// reports the skill-sync findings instead of only the summary error.
func initialize(t *testing.T) error {
	t.Helper()
	var log bytes.Buffer
	if err := cmdskill.Initialize(&log, io.Discard, nil); err != nil {
		return fmt.Errorf("%w\n%s", err, log.String())
	}
	return nil
}

// FilledTemplate renders a built-in template with real content replacing the
// placeholder markers, since accepted/proposed work must not carry them
// (FEAT-064).
func FilledTemplate(specType, title string) string {
	return strings.ReplaceAll(repo.TemplateFor(specType, title), "TODO", "work")
}

func TaskWithStatus(t *testing.T, st spec.Store, title, status string) spec.Spec {
	t.Helper()
	s, err := st.Create("task", title, FilledTemplate("task", title), map[string][]string{"status": {status}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
