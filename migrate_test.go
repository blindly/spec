package main

// FEAT-048: spec migrate — audit reports inv's issue list; fixJSON pins
// pnpm and blocks npm without touching unrelated fields.

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPnpmAudit(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "package.json"),
		[]byte(`{"name":"t","dependencies":{"lodash":"^4"}}`), 0o644)
	os.WriteFile(filepath.Join(dir, "package-lock.json"), []byte("{}"), 0o644)

	issues, err := pnpmAudit(dir)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(issues, "|")
	for _, want := range []string{"pin packageManager", "remove package-lock.json", "block npm", "create pnpm-lock.yaml"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %v", want, issues)
		}
	}
}

func TestPnpmAuditStaleLock(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "package.json"),
		[]byte(`{"name":"t","packageManager":"pnpm@10.0.0","scripts":{"preinstall":"npx only-allow pnpm"},"dependencies":{"lodash":"^4","newdep":"^1"}}`), 0o644)
	os.WriteFile(filepath.Join(dir, "pnpm-lock.yaml"),
		[]byte("importers:\n  .:\n    dependencies:\n      lodash:\n        specifier: ^4\n\npackages:\n"), 0o644)

	issues, err := pnpmAudit(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 || !strings.Contains(issues[0], "missing: newdep") {
		t.Fatalf("want only the stale-lockfile issue, got %v", issues)
	}
}

func TestPnpmFixJSON(t *testing.T) {
	pkg := pkgJSON{
		"name":    "t",
		"scripts": map[string]any{"test": "vitest"},
	}
	actions := pnpmFixJSON(pkg)
	if !strings.HasPrefix(pkg["packageManager"].(string), "pnpm@") {
		t.Fatal("packageManager not pinned")
	}
	pre := pkg.scripts()["preinstall"].(string)
	if !strings.Contains(pre, "only-allow pnpm") {
		t.Fatalf("preinstall does not block npm: %q", pre)
	}
	if pkg.scripts()["test"] != "vitest" {
		t.Fatal("unrelated scripts clobbered")
	}
	// Idempotent: second run adds nothing but a (same-version) pin.
	actions = pnpmFixJSON(pkg)
	if len(actions) != 0 {
		t.Fatalf("not idempotent: %v", actions)
	}
}

func TestMigrateBareAndDryRun(t *testing.T) {
	setupRepo(t) // chdirs into a temp repo
	os.WriteFile("package.json", []byte(`{"name":"t"}`), 0o644)
	os.WriteFile("yarn.lock", []byte(""), 0o644)
	var out bytes.Buffer

	if err := cmdMigrate(&out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "pin packageManager") {
		t.Fatalf("bare listing should audit pnpm:\n%s", out.String())
	}

	out.Reset()
	if err := cmdMigrate(&out, io.Discard, []string{"pnpm", "--dry-run"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Dry run") {
		t.Fatalf("want the dry-run marker:\n%s", out.String())
	}
	if _, err := os.Stat("yarn.lock"); err != nil {
		t.Fatal("dry run removed files")
	}
	if _, err := os.Stat("package.json"); err == nil {
		data, _ := os.ReadFile("package.json")
		if strings.Contains(string(data), "packageManager") {
			t.Fatal("dry run edited package.json")
		}
	}
}
