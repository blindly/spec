package cmdcheck

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
)

func TestImportPreservesFrontmatterKeys(t *testing.T) {
	st := testutil.SetupFiles(t)
	src := filepath.Join(st.Root, "guide.md")
	os.WriteFile(src, []byte("---\ntitle: Style Guide\nstatus: proposed\ndepends_on: [PROJ-001]\nauthor: jane\n---\n# Guide\n\nbody\n"), 0o644)
	if err := CmdImport(io.Discard, io.Discard, []string{src}); err != nil {
		t.Fatal(err)
	}
	s := st.Get("DOC-001")
	if s == nil {
		t.Fatal("import failed")
	}
	if s.Status() != "proposed" || s.Field("author")[0] != "jane" || s.Field("depends_on")[0] != "PROJ-001" {
		t.Fatalf("source frontmatter keys lost: %+v", s.Meta)
	}
	if s.Field("source")[0] != "guide.md" || s.Type() != "imported" || s.Title() != "Style Guide" {
		t.Fatalf("tool keys wrong: %+v", s.Meta)
	}
	// no status in source → defaults to accepted, not draft
	src2 := filepath.Join(st.Root, "plain.md")
	os.WriteFile(src2, []byte("# Plain doc\n\nx\n"), 0o644)
	if err := CmdImport(io.Discard, io.Discard, []string{src2}); err != nil {
		t.Fatal(err)
	}
	if s := st.Get("DOC-002"); s == nil || s.Status() != "accepted" {
		t.Fatalf("import without status should default to accepted: %+v", s)
	}
}

func TestValidateTypeMismatch(t *testing.T) {
	st := testutil.SetupFiles(t)
	adr := "# x\n\n## Context\n\nc\n\n## Decision\n\nd\n\n## Consequences\n\nq\n"
	// type adr, but FEAT id in specs/features → both checks fire
	os.MkdirAll(filepath.Join(st.Root, repo.SpecDir, "features"), 0o755)
	os.WriteFile(filepath.Join(st.Root, repo.SpecDir, "features", "FEAT-001-x.md"),
		[]byte("---\nid: FEAT-001\ntype: adr\nstatus: draft\n---\n"+adr), 0o644)
	var buf bytes.Buffer
	if err := CmdValidate(&buf, io.Discard); err == nil {
		t.Fatal("expected validation failure")
	}
	out := buf.String()
	if !strings.Contains(out, "doesn't match id prefix") || !strings.Contains(out, "doesn't match directory") {
		t.Fatalf("missing mismatch errors:\n%s", out)
	}
	// correct id but wrong directory → only the directory check fires
	os.Remove(filepath.Join(st.Root, repo.SpecDir, "features", "FEAT-001-x.md"))
	os.WriteFile(filepath.Join(st.Root, repo.SpecDir, "features", "ADR-001-x.md"),
		[]byte("---\nid: ADR-001\ntype: adr\nstatus: draft\n---\n"+adr), 0o644)
	buf.Reset()
	CmdValidate(&buf, io.Discard)
	if out := buf.String(); strings.Contains(out, "id prefix") || !strings.Contains(out, "want specs/adr") {
		t.Fatalf("wrong mismatch errors:\n%s", out)
	}
	// nested dir under the right type dir is fine
	os.Remove(filepath.Join(st.Root, repo.SpecDir, "features", "ADR-001-x.md"))
	os.MkdirAll(filepath.Join(st.Root, repo.SpecDir, "adr", "infra"), 0o755)
	os.WriteFile(filepath.Join(st.Root, repo.SpecDir, "adr", "infra", "ADR-001-x.md"),
		[]byte("---\nid: ADR-001\ntype: adr\nstatus: draft\n---\n"+adr), 0o644)
	if err := CmdValidate(io.Discard, io.Discard); err != nil {
		t.Fatalf("nested adr should validate: %v", err)
	}
}

func TestCheckWarnsForUnknownFreehandModel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake freehand")
	}
	bin := testutil.QuietPATH(t)
	testutil.WriteFakeFreehandModels(t, bin)
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".spec/config.yml", `agent: freehand
agents:
  implementation:
    model: typo-model
`)
	var out bytes.Buffer
	if err := CmdCheckScoped(&out, io.Discard, repo.CheckRepo); err != nil {
		t.Fatalf("unknown catalog model should warn, not fail: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "agents.implementation.model") || !strings.Contains(out.String(), "typo-model") {
		t.Fatalf("missing catalog warning:\n%s", out.String())
	}
}

func TestCheckDoesNotValidateClaudeModels(t *testing.T) {
	testutil.WriteFakeClaude(t, `printf '%s\n' "$*" >> "$CLAUDE_CALLS"
exit 42
`)
	st := testutil.SetupFiles(t)
	calls := filepath.Join(t.TempDir(), "calls")
	t.Setenv("CLAUDE_CALLS", calls)
	testutil.WriteFile(t, st, ".spec/config.yml", `agent: claude
agents:
  implementation:
    model: typo-model
`)
	var out, errs bytes.Buffer
	if err := CmdCheckScoped(&out, &errs, repo.CheckRepo); err != nil {
		t.Fatalf("check must accept an opaque Claude model: %v\n%s\n%s", err, &out, &errs)
	}
	if text := out.String(); strings.Contains(text, "model catalog") || strings.Contains(text, "typo-model") || errs.Len() != 0 {
		t.Fatalf("check must be silent about Claude models:\n%s\n%s", text, &errs)
	}
	if data, err := os.ReadFile(calls); !os.IsNotExist(err) {
		t.Fatalf("check must not run Claude: calls = %q, err = %v", data, err)
	}
}
