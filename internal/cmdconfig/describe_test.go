package cmdconfig

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/repoinfo"
)

func TestDetectManifests(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/foo\n\ngo 1.22\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"w","type":"module"}`), 0o644)
	os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte("[project]\nname = \"api\"\ndependencies = [\"fastapi\"]\n"), 0o644)

	got := repoinfo.DetectManifests(dir)
	joined := make([]string, len(got))
	for i, m := range got {
		joined[i] = m.Eco + ":" + m.Detail
	}
	s := strings.Join(joined, "|")
	for _, want := range []string{"go:example.com/foo", "js:w · type module", "python:api · fastapi"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in %v", want, joined)
		}
	}
}

func TestJSFrameworks(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{
		"dependencies": {"@sveltejs/kit": "^2", "react": "^18"},
		"devDependencies": {"tailwindcss": "^3"}
	}`), 0o644)
	os.WriteFile(filepath.Join(dir, "astro.config.mjs"), []byte(""), 0o644)

	fw := repoinfo.JsFrameworks(dir)
	joined := strings.Join(fw, ",")
	// dep-driven (sveltekit, react, tailwind) + config-driven (astro)
	for _, want := range []string{"sveltekit", "react", "tailwind", "astro"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %v", want, fw)
		}
	}
	// sveltekit implies svelte dep transitively but svelte itself must
	// not appear unless listed — sveltekit's deps include svelte though.
}

func TestInferPM(t *testing.T) {
	dir := t.TempDir()
	if got := repoinfo.InferPM(dir); !strings.Contains(got, "unknown") {
		t.Fatalf("no lockfile → unknown, got %q", got)
	}
	os.WriteFile(filepath.Join(dir, "bun.lock"), []byte(""), 0o644)
	if got := repoinfo.InferPM(dir); got != "bun (bun.lock)" {
		t.Fatalf("got %q", got)
	}
}

func TestDetectContent(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"index.html", "app.orbit", "nb.ipynb"} {
		os.WriteFile(filepath.Join(dir, f), []byte(""), 0o644)
	}
	os.MkdirAll(filepath.Join(dir, "node_modules", "junk"), 0o755)
	os.WriteFile(filepath.Join(dir, "node_modules", "junk", "x.html"), []byte(""), 0o644)

	got := strings.Join(repoinfo.DetectContent(dir), ",")
	for _, want := range []string{"1 .html", "1 .ipynb"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "2 .html") {
		t.Fatal("vendored node_modules html counted")
	}
}

func TestOrbitManifest(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "app.orbit"), []byte(""), 0o644)
	os.WriteFile(filepath.Join(dir, "budget.orbit"), []byte(""), 0o644)

	got := repoinfo.DetectManifests(dir)
	if len(got) != 1 || got[0].Eco != "orbit" {
		t.Fatalf("want the orbit manifest, got %v", got)
	}
	if !strings.Contains(got[0].Detail, "app.orbit") ||
		!strings.Contains(got[0].Detail, "budget.orbit") {
		t.Fatalf("pages not listed: %q", got[0].Detail)
	}
}

func TestPyprojectTools(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte(`[project]
name = "x"
[tool.uv]
dev-dependencies = ["pytest"]
[tool.ruff]
line-length = 100
[tool.pytest.ini_options]
testpaths = ["tests"]
`), 0o644)

	got := pyprojectToolNames(dir)
	joined := strings.Join(got, ",")
	for _, want := range []string{"uv", "ruff", "pytest"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %v", want, got)
		}
	}
}

func TestDetectSubManifests(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "api"), 0o755)
	os.WriteFile(filepath.Join(dir, "api", "go.mod"), []byte("module example.com/api\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, "ml"), 0o755)
	os.WriteFile(filepath.Join(dir, "ml", "pyproject.toml"), []byte("[project]\nname = \"trainer\"\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, "docs"), 0o755) // no manifest — absent
	os.MkdirAll(filepath.Join(dir, "node_modules", "junk"), 0o755)
	os.WriteFile(filepath.Join(dir, "node_modules", "junk", "package.json"), []byte(`{"name":"x"}`), 0o644)
	os.MkdirAll(filepath.Join(dir, ".hidden"), 0o755)
	os.WriteFile(filepath.Join(dir, ".hidden", "go.mod"), []byte("module x\n"), 0o644)

	got := detectSubManifests(dir)
	if len(got) != 2 {
		t.Fatalf("want api + ml only, got %v", got)
	}
	if got[0].name != "api" || got[0].stacks[0] != "go: example.com/api" {
		t.Fatalf("api: %v", got[0])
	}
	if got[1].name != "ml" || got[1].stacks[0] != "python: trainer" {
		t.Fatalf("ml: %v", got[1])
	}
}

func TestDescribeVersion(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer

	os.WriteFile(filepath.Join(dir, "VERSION"), []byte("1.26.11-build-301350\n"), 0o644)
	describeVersion(dir, &out)
	if !strings.Contains(out.String(), "last updated 2026-11-30 13:50") {
		t.Fatalf("stamp not translated: %q", out.String())
	}

	out.Reset()
	os.WriteFile(filepath.Join(dir, "VERSION"), []byte("2.0\n"), 0o644)
	describeVersion(dir, &out)
	if !strings.Contains(out.String(), "VERSION: 2.0") {
		t.Fatalf("non-conforming should print raw: %q", out.String())
	}

	out.Reset()
	os.Remove(filepath.Join(dir, "VERSION"))
	describeVersion(dir, &out)
	if out.String() != "" {
		t.Fatalf("absent VERSION should be quiet: %q", out.String())
	}
}
