package main

// FEAT-051: spec config suggest detects stack signals and proposes config.

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func findSug(sugs []suggestion, key string) *suggestion {
	for i := range sugs {
		if sugs[i].key == key {
			return &sugs[i]
		}
	}
	return nil
}

// quietPATH points PATH at an empty dir plus system bins (for sh — fake
// agents run via agent_cmd) so agent detection finds nothing
// machine-dependent.
func quietPATH(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/bin:/usr/bin")
	return bin
}

func writeCI(t *testing.T, dir, body string) {
	t.Helper()
	wf := filepath.Join(dir, ".github", "workflows")
	if err := os.MkdirAll(wf, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wf, "ci.yml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSuggestConfigFromCI(t *testing.T) {
	dir := t.TempDir()
	quietPATH(t)
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module github.com/wk/thing\n\ngo 1.22\n"), 0o644)
	writeCI(t, dir, `name: CI
jobs:
  test:
    steps:
      - run: go build -o thing .
      - run: go test ./...
      - run: test -z "$(gofmt -l .)"
`)

	got := suggestConfig(dir)
	if s := findSug(got, "build"); s == nil || s.value != "[go build -o thing .]" || !strings.Contains(s.reason, "ci.yml") {
		t.Fatalf("build: %+v", s)
	}
	if s := findSug(got, "verify"); s == nil || s.value != "[go test ./...]" {
		t.Fatalf("verify: %+v", s)
	}
	// shell constructs get wrapped so the config command survives argv-split
	if s := findSug(got, "pre_commit"); s == nil || !strings.Contains(s.value, `sh -c 'test -z "$(gofmt -l .)"'`) {
		t.Fatalf("pre_commit: %+v", s)
	}
}

func TestSuggestConfigManifestDefaults(t *testing.T) {
	dir := t.TempDir()
	quietPATH(t)
	os.WriteFile(filepath.Join(dir, "Cargo.toml"), []byte("[package]\nname = \"x\"\n"), 0o644)

	got := suggestConfig(dir)
	if s := findSug(got, "build"); s == nil || s.value != "[cargo build]" {
		t.Fatalf("build: %+v", s)
	}
	if s := findSug(got, "verify"); s == nil || s.value != "[cargo test]" {
		t.Fatalf("verify: %+v", s)
	}
	if s := findSug(got, "pre_commit"); s == nil || !strings.Contains(s.value, "cargo fmt --check") {
		t.Fatalf("pre_commit: %+v", s)
	}
}

func TestSuggestConfigNpmAndPython(t *testing.T) {
	dir := t.TempDir()
	quietPATH(t)
	os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{
		"packageManager": "pnpm@9.1.0",
		"scripts": {"build": "vite build", "test": "vitest", "lint": "eslint ."}
	}`), 0o644)

	got := suggestConfig(dir)
	if s := findSug(got, "build"); s == nil || s.value != "[pnpm build]" {
		t.Fatalf("build: %+v", s)
	}
	if s := findSug(got, "verify"); s == nil || s.value != "[pnpm test]" {
		t.Fatalf("verify: %+v", s)
	}
	if s := findSug(got, "pre_commit"); s == nil || s.value != "[pnpm lint]" {
		t.Fatalf("pre_commit: %+v", s)
	}

	dir2 := t.TempDir()
	os.WriteFile(filepath.Join(dir2, "pyproject.toml"), []byte("[project]\nname = \"x\"\n[tool.pytest.ini_options]\n[tool.ruff]\n"), 0o644)
	os.WriteFile(filepath.Join(dir2, "uv.lock"), []byte(""), 0o644)
	got = suggestConfig(dir2)
	if s := findSug(got, "verify"); s == nil || s.value != "[uv run pytest]" {
		t.Fatalf("verify: %+v", s)
	}
	if s := findSug(got, "pre_commit"); s == nil || !strings.Contains(s.value, "uv run ruff check") {
		t.Fatalf("pre_commit: %+v", s)
	}
}

func TestSuggestConfigDeployAndRelease(t *testing.T) {
	dir := t.TempDir()
	quietPATH(t)
	os.WriteFile(filepath.Join(dir, "fly.toml"), []byte("app = \"x\"\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "VERSION"), []byte("1.0.0\n"), 0o644)

	got := suggestConfig(dir)
	if s := findSug(got, "deploy"); s == nil || s.value != "[fly deploy]" {
		t.Fatalf("deploy: %+v", s)
	}
	// a VERSION file alone is a stamp, not release machinery — no suggestion
	if s := findSug(got, "release"); s != nil {
		t.Fatalf("VERSION alone should not suggest release: %+v", s)
	}

	writeCI(t, dir, `name: Release
jobs:
  build:
    steps:
      - run: go build -o x-${{ matrix.goos }}-${{ matrix.goarch }} .
        env:
          GOOS: ${{ matrix.goos }}
          GOARCH: ${{ matrix.goarch }}
`)
	got = suggestConfig(dir)
	if s := findSug(got, "release"); s == nil || s.value != "true" {
		t.Fatalf("binary-shipping CI should suggest release: %+v", s)
	}
}

func TestSuggestConfigAgentOnPath(t *testing.T) {
	dir := t.TempDir()
	bin := quietPATH(t)
	os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"), 0o755)

	got := suggestConfig(dir)
	if s := findSug(got, "agent"); s == nil || s.value != "claude" {
		t.Fatalf("agent: %+v", s)
	}
}

func TestSuggestConfigFreehandOnPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("executable-bit path shadowing")
	}
	dir := t.TempDir()
	bin := quietPATH(t)
	// Shadow every earlier adapter as non-executable so a machine-installed
	// harness later in PATH cannot win the ordered probe before freehand.
	for _, name := range []string{"claude", "devin", "gemini", "codex", "aider", "opencode", "amp", "cline", "vibe"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(`not executable`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "freehand"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := suggestConfig(dir)
	if s := findSug(got, "agent"); s == nil || s.value != "freehand" {
		t.Fatalf("agent: %+v", s)
	}
}

func TestSuggestApply(t *testing.T) {
	quietPATH(t)
	st := setupRepo(t)
	os.WriteFile(filepath.Join(st.Root, "go.mod"), []byte("module github.com/wk/x\n"), 0o644)
	writeCI(t, st.Root, "jobs:\n  t:\n    steps:\n      - run: go test ./...\n")
	// pre-set build so apply only writes the missing keys
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"), []byte("version: 1\nbuild: [custom]\n"), 0o644)

	var out bytes.Buffer
	if err := cmdConfigSuggest(&out, io.Discard, []string{"--apply"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(st.Root, configDir, "config.yml"))
	cfg := string(data)
	if !strings.Contains(cfg, "verify: [go test ./..., spec validate, spec check]") {
		t.Fatalf("verify not appended:\n%s", cfg)
	}
	if strings.Count(cfg, "build:") != 1 {
		t.Fatalf("already-set build should not be appended:\n%s", cfg)
	}
	if !strings.Contains(cfg, "pre_commit:") {
		t.Fatalf("go.mod defaults should fill the gap CI left:\n%s", cfg)
	}

	out.Reset()
	if err := cmdConfigSuggest(&out, io.Discard, []string{"--apply"}); err != nil {
		t.Fatal(err)
	}
	data2, _ := os.ReadFile(filepath.Join(st.Root, configDir, "config.yml"))
	if len(data2) != len(data) {
		t.Fatal("second --apply should append nothing")
	}
	if !strings.Contains(out.String(), "Already configured") {
		t.Fatalf("re-run should report configured: %s", out.String())
	}
}

func TestSuggestionsFromAgent(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte("[tool.ruff]\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "fly.toml"), []byte("app = \"x\"\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "VERSION"), []byte("1.0.0\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, ".spec"), 0o755)
	writeCI(t, dir, "jobs:\n  t:\n    steps:\n      - run: go test ./...\n")

	out, rejected := suggestionsFromAgent(dir, `
Here are suggestions:
build: go build -o x .    # go.mod
verify: [go test ./..., spec validate]    # ci.yml + .spec/
pre_commit: [ruff check]    # pyproject.toml
deploy: [fly deploy]    # fly.toml
release: true    # VERSION + ci.yml
build: duplicate
editor: vim
not a config line
agent: spec-absent-harness-xyz    # spec-absent-harness-xyz on PATH
`)

	if len(out) != 5 {
		t.Fatalf("want 5 suggestions (dup + unknown key dropped), got %v", out)
	}
	if out[0].key != "build" || out[0].value != "[go build -o x .]" {
		t.Fatalf("scalar should wrap in list: %v", out[0])
	}
	if out[0].reason != "go.mod" {
		t.Fatalf("trailing # should become reason: %v", out[0])
	}
	if out[1].value != "[go test ./..., spec validate]" {
		t.Fatalf("list value kept: %v", out[1])
	}
	if out[4].key != "release" || out[4].value != "true" {
		t.Fatalf("release: %v", out[4])
	}
	if len(rejected) != 1 || !strings.Contains(rejected[0], "agent") {
		t.Fatalf("agent line without a real PATH binary should be rejected: %v", rejected)
	}
}

func TestEvidenceVerified(t *testing.T) {
	bin := quietPATH(t)
	os.WriteFile(filepath.Join(bin, "ghostbin"), []byte("#!/bin/sh\n"), 0o755)
	for _, tc := range []struct {
		name   string
		files  map[string]string
		reason string
		want   bool
	}{
		{"file", map[string]string{"go.mod": "module x"}, "go.mod", true},
		{"dir", map[string]string{".spec/config.yml": "version: 1"}, ".spec/", true},
		{"prose only", nil, "standard Go project", false},
		{"empty", nil, "", false},
		{"missing file", nil, "ci.yml", false},
		{"workflow basename", map[string]string{".github/workflows/ci.yml": "x"}, "ci.yml", true},
		{"absolute path", nil, "/etc/passwd", false},
		{"parent escape", map[string]string{"go.mod": "x"}, "../go.mod", false},
		{"one failed citation", map[string]string{"go.mod": "x"}, "go.mod, missing.yml", false},
		{"prose plus file", map[string]string{"go.mod": "x"}, "go.mod, standard layout", true},
		{"script exists", map[string]string{"package.json": `{"scripts":{"build":"x"}}`}, "package.json: scripts.build", true},
		{"script missing", map[string]string{"package.json": `{"scripts":{"test":"x"}}`}, "package.json: scripts.build", false},
		{"make target", map[string]string{"Makefile": "test:\n\techo ok\n"}, "Makefile: test target", true},
		{"make target missing", map[string]string{"Makefile": "build:\n"}, "Makefile: test target", false},
		{"makefile bare", map[string]string{"Makefile": "x"}, "Makefile", true},
		{"on PATH", nil, "ghostbin on PATH", true},
		{"not on PATH", nil, "no-such-bin on PATH", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := Store{Root: t.TempDir()}
			for name, body := range tc.files {
				writeFile(t, st, name, body)
			}
			if got := evidenceVerified(st.Root, tc.reason); got != tc.want {
				t.Fatalf("evidenceVerified(%q) = %t, want %t", tc.reason, got, tc.want)
			}
		})
	}
}

func TestSuggestAgentFirst(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	quietPATH(t)
	st := setupRepo(t)
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte(`#!/bin/sh
echo "build: [make build]    # Makefile: build target"
echo "verify: [make test]    # Makefile: test target"
echo "release: true    # VERSION file"
`), 0o755)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+"\n"), 0o644)
	os.WriteFile(filepath.Join(st.Root, "go.mod"), []byte("module x\n"), 0o644)
	os.WriteFile(filepath.Join(st.Root, "Makefile"), []byte("build:\n\necho build\ntest:\n\necho test\n"), 0o644)
	os.WriteFile(filepath.Join(st.Root, "VERSION"), []byte("1.0.0\n"), 0o644)

	var out, errs bytes.Buffer
	if err := cmdConfigSuggest(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if !strings.Contains(s, "Inspecting repo via") || !strings.Contains(s, "build: [make build]") {
		t.Fatalf("agent suggestions should win over go.mod defaults:\n%s", s)
	}
	if strings.Contains(s, "go build") {
		t.Fatalf("detection should not run when the agent answers:\n%s", s)
	}
}

func TestSuggestAgentEvidenceGate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	quietPATH(t)
	st := setupRepo(t)
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte(`#!/bin/sh
echo "build: [make build]    # Makefile: build target"
echo "verify: [invented]     # plausible standard layout"
`), 0o755)
	writeFile(t, st, ".spec/config.yml", "agent_cmd: sh "+fake+"\n")
	writeFile(t, st, "Makefile", "build:\n\techo build\n")
	writeFile(t, st, "go.mod", "module x\n")

	var out, errs bytes.Buffer
	if err := cmdConfigSuggest(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errs.String(), "dropping suggestion without verifiable evidence: verify") {
		t.Fatalf("expected drop warning: %s", errs.String())
	}
	if !strings.Contains(out.String(), "build: [make build]") || strings.Contains(out.String(), "invented") {
		t.Fatalf("only the verified line should survive:\n%s", out.String())
	}
}

func TestSuggestAgentAllRejectedFallsBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	quietPATH(t)
	st := setupRepo(t)
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\necho 'verify: [invented]    # looks right'\n"), 0o755)
	writeFile(t, st, ".spec/config.yml", "agent_cmd: sh "+fake+"\n")
	writeFile(t, st, "go.mod", "module x\n")

	var out, errs bytes.Buffer
	if err := cmdConfigSuggest(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errs.String(), "dropping suggestion without verifiable evidence") ||
		!strings.Contains(errs.String(), "falling back to detection") {
		t.Fatalf("expected drop + fallback warnings: %s", errs.String())
	}
	if !strings.Contains(out.String(), "go test ./...") {
		t.Fatalf("detection should supply go defaults:\n%s", out.String())
	}
}

func TestSuggestCacheDropsStaleEvidence(t *testing.T) {
	st := setupRepo(t)
	writeFile(t, st, "go.mod", "module x\n")
	writeSuggestCache(st.Root, []suggestion{
		{"verify", "[stale]", "deleted.txt"},
		{"build", "[kept]", "go.mod"},
	})
	got := readSuggestCache(st.Root)
	if len(got) != 1 || got[0].key != "build" {
		t.Fatalf("stale citation should drop the cached line: %v", got)
	}
}

func TestSuggestAgentFallsBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	quietPATH(t)
	st := setupRepo(t)
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\necho 'no config lines here'\necho 'clean: [invented-cleanup] # unsupported'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+"\n"), 0o644)
	os.WriteFile(filepath.Join(st.Root, "go.mod"), []byte("module x\n"), 0o644)

	var out, errs bytes.Buffer
	if err := cmdConfigSuggest(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errs.String(), "falling back to detection") {
		t.Fatalf("should warn about fallback: %s", errs.String())
	}
	if !strings.Contains(out.String(), "go build") {
		t.Fatalf("detection should supply go defaults:\n%s", out.String())
	}
	if shown := out.String() + errs.String(); strings.Contains(shown, "clean:") || strings.Contains(shown, "invented-cleanup") {
		t.Fatalf("agent proposal without cleanup evidence should be ignored:\n%s", shown)
	}
}

func TestSuggestApplyReusesCache(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	quietPATH(t)
	st := setupRepo(t)
	count := filepath.Join(st.Root, "count")
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\necho x >> "+count+"\necho 'verify: [make test]    # Makefile'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, "Makefile"), []byte("test:\n\necho test\n"), 0o644)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+"\n"), 0o644)

	var out, errs bytes.Buffer
	if err := cmdConfigSuggest(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := cmdConfigSuggest(&out, &errs, []string{"--apply"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(count)
	if n := strings.Count(string(data), "x"); n != 1 {
		t.Fatalf("agent ran %d times — --apply should reuse the cached scan", n)
	}
	if !strings.Contains(out.String(), "previous scan") {
		t.Fatalf("should note the cache was used: %s", out.String())
	}
	cfgdata, _ := os.ReadFile(filepath.Join(st.Root, configDir, "config.yml"))
	if !strings.Contains(string(cfgdata), "verify: [make test]") {
		t.Fatalf("cached suggestion not applied:\n%s", cfgdata)
	}
	// the cache is consumed on apply — a later apply rescans
	if _, err := os.Stat(suggestCachePath(st.Root)); !os.IsNotExist(err) {
		t.Fatal("cache should be deleted after apply")
	}
}

func TestSuggestApplyPreservesEvidence(t *testing.T) {
	st := setupRepo(t)
	writeFile(t, st, ".spec/config.yml", "agent: none\n")
	writeFile(t, st, "go.mod", "module x\n")
	writeFile(t, st, "package.json", `{"scripts":{"clean":"rm -rf x"}}`)
	writeSuggestCache(st.Root, []suggestion{
		{"build", "[custom build]", "go.mod, package.json: scripts.clean"},
		{"verify", "[custom verify]", "package.json  scripts"},
	})
	var out bytes.Buffer
	if err := cmdConfigSuggest(&out, io.Discard, []string{"--apply"}); err != nil {
		t.Fatal(err)
	}
	cfg := readSuggestTestConfig(t, st)
	want := "# suggested by spec config suggest\n" +
		"# go.mod, package.json: scripts.clean\nbuild: [custom build]\n" +
		"# package.json scripts\nverify: [custom verify]\n"
	if !strings.Contains(cfg, want) {
		t.Fatalf("apply should write evidence comments above each key:\n%s", cfg)
	}
}

func TestNormalizePMCommands(t *testing.T) {
	pkgWithScripts := `{"scripts":{"build":"vite build","test":"vitest"}}`
	for _, tc := range []struct {
		name    string
		files   map[string]string
		in      string
		want    string
		rewrite bool
	}{
		{"pnpm npx", map[string]string{"pnpm-lock.yaml": "", "package.json": pkgWithScripts}, "[npx netlify-cli deploy --prod --dir=./dist]", "[pnpm dlx netlify-cli deploy --prod --dir=./dist]", true},
		{"pnpm npm run", map[string]string{"pnpm-lock.yaml": "", "package.json": pkgWithScripts}, "[npm run build]", "[pnpm run build]", true},
		{"pnpm npm script", map[string]string{"packageManager": "", "package.json": `{"packageManager":"pnpm@10.1.0","scripts":{"test":"vitest"}}`}, "[npm test]", "[pnpm test]", true},
		{"pnpm npm non-script", map[string]string{"pnpm-lock.yaml": "", "package.json": pkgWithScripts}, "[npm lint]", "[npm lint]", false},
		{"pnpm npm ci untouched", map[string]string{"pnpm-lock.yaml": "", "package.json": pkgWithScripts}, "[npm ci]", "[npm ci]", false},
		{"pnpm npm install untouched", map[string]string{"pnpm-lock.yaml": "", "package.json": pkgWithScripts}, "[npm install]", "[npm install]", false},
		{"bun npx", map[string]string{"bun.lock": "", "package.json": pkgWithScripts}, "[npx serve .]", "[bunx serve .]", true},
		{"yarn npx untouched", map[string]string{"yarn.lock": "", "package.json": pkgWithScripts}, "[npx serve .]", "[npx serve .]", false},
		{"yarn npm run", map[string]string{"yarn.lock": "", "package.json": pkgWithScripts}, "[npm run build]", "[yarn run build]", true},
		{"npm repo untouched", map[string]string{"package-lock.json": "", "package.json": pkgWithScripts}, "[npm run build]", "[npm run build]", false},
		{"lockfile-less untouched", map[string]string{"package.json": pkgWithScripts}, "[npx serve .]", "[npx serve .]", false},
		{"npx flags untouched", map[string]string{"pnpm-lock.yaml": "", "package.json": pkgWithScripts}, "[npx -p netlify-cli netlify deploy]", "[npx -p netlify-cli netlify deploy]", false},
		{"mid-command untouched", map[string]string{"pnpm-lock.yaml": "", "package.json": pkgWithScripts}, "[sh -c 'npm test && echo ok']", "[sh -c 'npm test && echo ok']", false},
		{"non-npm untouched", map[string]string{"pnpm-lock.yaml": "", "package.json": pkgWithScripts}, "[pnpm run build]", "[pnpm run build]", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := Store{Root: t.TempDir()}
			for name, body := range tc.files {
				if name != "packageManager" {
					writeFile(t, st, name, body)
				}
			}
			sugs := []suggestion{{"verify", tc.in, "package.json"}}
			notes := normalizePMCommands(st.Root, sugs)
			if sugs[0].value != tc.want {
				t.Fatalf("value = %q, want %q", sugs[0].value, tc.want)
			}
			if (len(notes) > 0) != tc.rewrite {
				t.Fatalf("notes = %v, rewrite expected %t", notes, tc.rewrite)
			}
			if tc.rewrite && !strings.Contains(notes[0], "rewrote npm→") {
				t.Fatalf("note should describe the rewrite: %q", notes[0])
			}
		})
	}
}

func TestSuggestNeedsSpecDir(t *testing.T) {
	quietPATH(t)
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".xdg"))
	old, _ := os.Getwd()
	os.Chdir(dir)
	t.Cleanup(func() { os.Chdir(old) })
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644)

	for _, args := range [][]string{nil, {"--apply"}} {
		err := cmdConfigSuggest(io.Discard, io.Discard, args)
		if err == nil || !strings.Contains(err.Error(), "spec init") {
			t.Fatalf("args %v: outside a spec repo should refuse naming spec init: %v", args, err)
		}
	}
}

func writeFakeFreehandModels(t *testing.T, bin string) {
	t.Helper()
	for _, name := range []string{"claude", "devin", "gemini", "codex", "aider", "opencode", "amp", "cline", "vibe"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(`not executable`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	script := `#!/bin/sh
if [ "$1" = models ]; then
  printf '%s\n' 'gpt-6.2-sol  (GPT-6.2-Sol)' 'gpt-6.1-terra  (GPT-6.1 Terra)'
  exit 0
fi
cat >/dev/null
exit 0
`
	if err := os.WriteFile(filepath.Join(bin, "freehand"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestSuggestReportsFreehandModelsAdvisoryOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake freehand")
	}
	bin := quietPATH(t)
	writeFakeFreehandModels(t, bin)
	st := setupRepo(t)
	writeFile(t, st, ".spec/config.yml", `agent: freehand
agents:
  implementation:
    model: gpt-6.2-sol
    effort: high
`)

	var out, errs bytes.Buffer
	if err := cmdConfigSuggest(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{"Agent model guidance", "freehand models available locally: gpt-6.2-sol, gpt-6.1-terra",
		"already configured: agents.implementation.harness: freehand", "already configured: agents.implementation.model: gpt-6.2-sol", "not applied"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in output:\n%s", want, text)
		}
	}

	out.Reset()
	if err := cmdConfigSuggest(&out, &errs, []string{"--apply"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(st.Root, configDir, "config.yml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := string(data)
	if strings.Count(cfg, "agents:") != 1 || strings.Contains(cfg, "agents.implementation.model") {
		t.Fatalf("apply must not write structured model settings:\n%s", cfg)
	}
}

func TestSuggestFreehandModelDiscoveryFailureDegrades(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake freehand")
	}
	bin := quietPATH(t)
	writeFakeFreehandModels(t, bin)
	script := "#!/bin/sh\nif [ \"$1\" = models ]; then exit 42; fi\ncat >/dev/null\n"
	if err := os.WriteFile(filepath.Join(bin, "freehand"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	st := setupRepo(t)
	writeFile(t, st, ".spec/config.yml", "agent: freehand\n")
	var out, errs bytes.Buffer
	if err := cmdConfigSuggest(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errs.String(), "model discovery unavailable") {
		t.Fatalf("missing discovery warning: %s", errs.String())
	}
	if !strings.Contains(out.String(), "spec validate") {
		t.Fatalf("ordinary suggestions should continue:\n%s", out.String())
	}
}

func TestSuggestClaudeNoCatalogAdvisory(t *testing.T) {
	writeFakeClaude(t, `printf '%s\n' "$1" >> "$CLAUDE_CALLS"
[ "$#" -eq 4 ] && [ "$1 $2 $3" = "-p --model opus" ] || exit 2
printf '%s\n' 'verify: [make test]  # Makefile'
`)
	st := setupRepo(t)
	calls := filepath.Join(t.TempDir(), "calls")
	t.Setenv("CLAUDE_CALLS", calls)
	const config = "agent: claude\nagents:\n  base:\n    model: opus\n"
	writeFile(t, st, ".spec/config.yml", config)
	writeFile(t, st, "Makefile", "test:\n\techo test\n")
	var out, errs bytes.Buffer
	for _, args := range [][]string{nil, {"--apply"}} {
		out.Reset()
		if err := cmdConfigSuggest(&out, &errs, args); err != nil {
			t.Fatal(err)
		}
		text := out.String()
		const advisory = "claude: no local model catalog; set agents.<class>.model to an alias or full model name (Claude resolves it at launch)."
		if strings.Count(text, advisory) != 1 || strings.Contains(text, "Agent model guidance") || errs.Len() != 0 {
			t.Fatalf("expected one advisory and no catalog section for %v:\n%s\nstderr: %s", args, text, errs.String())
		}
		if len(args) == 0 && !strings.Contains(text, "make test") {
			t.Fatalf("ordinary suggestions must remain visible:\n%s", text)
		}
	}
	if data, err := os.ReadFile(calls); err != nil || string(data) != "-p\n" {
		t.Fatalf("suggest must run Claude only for repo inspection: calls = %q, err = %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(st.Root, configDir, "config.yml")); err != nil ||
		string(data) != config+"\n# suggested by spec config suggest\n# Makefile\nverify: [make test]\n" {
		t.Fatalf("suggest --apply should append only the flat suggestion: config = %q, err = %v", data, err)
	}
}

func TestSuggestCleanEvidence(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		value string
		why   string
	}{
		{"npm default", map[string]string{"package.json": `{"scripts":{"clean":"delete generated files"}}`}, "[npm run clean]", "package.json: scripts.clean"},
		{"pinned manager wins", map[string]string{"package.json": `{"packageManager":"pnpm@9.0.0","scripts":{"clean":"echo cleanup"}}`, "bun.lock": ""}, "[pnpm run clean]", "package.json: scripts.clean"},
		{"yarn lock", map[string]string{"package.json": `{"scripts":{"clean":""}}`, "yarn.lock": ""}, "[yarn run clean]", "package.json: scripts.clean"},
		{"both", map[string]string{"package.json": `{"scripts":{"clean":"echo cleanup"}}`, "bun.lockb": "", "Makefile": "clean:; @echo cleanup\n"}, "[bun run clean, make clean]", "package.json: scripts.clean, Makefile: clean target"},
		{"literal make rule", map[string]string{"Makefile": "  dist \\\n    clean ::prerequisite\n\t@echo cleanup\n"}, "[make clean]", "Makefile: clean target"},
		{"bad package does not mask make", map[string]string{"package.json": `{"scripts":{"clean":"echo cleanup"}} trailing`, "Makefile": "clean:\n"}, "[make clean]", "Makefile: clean target"},
		{"no evidence", nil, "", ""},
		{"stack only", map[string]string{"package.json": `{"scripts":{"build":"echo ok"}}`, "go.mod": "module x", "pyproject.toml": "[tool.ruff]", "node_modules/.keep": "", "__pycache__/.keep": "", ".github/workflows/ci.yml": "- run: make clean"}, "", ""},
		{"nested only", map[string]string{"app/package.json": `{"scripts":{"clean":"echo ok"}}`, "app/Makefile": "clean:\n", "cleanup.mk": "clean:\n"}, "", ""},
		{"malformed package", map[string]string{"package.json": `{"scripts":{"clean":"echo ok"}`}, "", ""},
		{"non-string script", map[string]string{"package.json": `{"scripts":{"clean":null}}`}, "", ""},
		{"invalid scripts", map[string]string{"package.json": `{"scripts":["clean"]}`}, "", ""},
		{"unsupported manager", map[string]string{"package.json": `{"packageManager":"custom wrapper@9","scripts":{"clean":"echo ok"}}`}, "", ""},
		{"not a make rule", map[string]string{"Makefile": "# clean:\n.PHONY: clean\ndist-clean:\n\tclean:\nclean := value\nclean: VAR = value\ndefine text\nclean:\nendef\nVAR = text \\\nclean:\nclean::: broken\nclean: :\n"}, "", ""},
		{"clean with custom recipe prefix", map[string]string{"Makefile": ".RECIPEPREFIX := >\nclean:\n>@echo cleanup\n"}, "[make clean]", "Makefile: clean target"},
		{"custom prefix recipe is not a rule", map[string]string{"Makefile": ".RECIPEPREFIX := c\nall:\nclean:\n"}, "", ""},
		{"evidence paths are directories", map[string]string{"package.json/file": "", "Makefile/file": ""}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := Store{Root: t.TempDir()}
			for name, body := range tc.files {
				writeFile(t, st, name, body)
			}
			got := cleanSuggestion(st.Root, nil)
			if tc.value == "" {
				if got != nil {
					t.Fatalf("want no clean suggestion, got %+v", got)
				}
			} else if want := (suggestion{"clean", tc.value, tc.why}); got == nil || *got != want {
				t.Fatalf("want %+v, got %+v", want, got)
			}
		})
	}
}

func TestSuggestCleanReviewAndApply(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script cleanup probes")
	}
	for _, mode := range []string{"offline", "agent", "agent fallback"} {
		t.Run(mode, func(t *testing.T) {
			bin := quietPATH(t)
			st := setupRepo(t)
			for _, executable := range []string{"npm", "make"} {
				if err := os.WriteFile(filepath.Join(bin, executable), []byte("#!/bin/sh\n: > cleanup-ran\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			original := "version: 1\npersona: custom\n"
			if mode != "offline" {
				original += "agent_cmd: sh fake-agent.sh\n"
				script := "echo 'clean: [invented-cleanup] # package.json: scripts.clean'\n"
				if mode == "agent" {
					script += "echo 'build: [custom build] # go.mod'\n"
				}
				writeFile(t, st, "fake-agent.sh", script)
			}
			writeFile(t, st, ".spec/config.yml", original)
			writeFile(t, st, "go.mod", "module x\n")
			writeFile(t, st, "package.json", `{"scripts":{"clean":"touch cleanup-ran"}}`)
			writeFile(t, st, "Makefile", "clean:\n\ttouch cleanup-ran\n")

			for _, args := range [][]string{nil, {"--apply", "--include-risky"}} {
				var out, errs bytes.Buffer
				if err := cmdConfigSuggest(&out, &errs, args); err != nil {
					t.Fatal(err)
				}
				for _, want := range []string{"clean: [npm run clean, make clean]", "package.json: scripts.clean", "Makefile: clean target", "may delete files", "Review what they do", "Applying configuration does not run cleanup", "run spec clean explicitly"} {
					if !strings.Contains(out.String(), want) {
						t.Errorf("%v missing %q in output:\n%s", args, want, &out)
					}
				}
				if shown := out.String() + errs.String(); strings.Contains(shown, "invented-cleanup") || strings.Contains(shown, "touch cleanup-ran") {
					t.Fatalf("%v exposed an agent proposal or cleanup body:\n%s", args, shown)
				}
				if mode == "agent" && (!strings.Contains(out.String(), "build: [custom build]") || strings.Contains(out.String(), "go build")) {
					t.Fatalf("other keys did not preserve agent precedence:\n%s", &out)
				}
				if mode != "agent" && !strings.Contains(out.String(), "go build") {
					t.Fatalf("missing fallback build suggestion:\n%s", &out)
				}
				if _, err := os.Stat(filepath.Join(st.Root, "cleanup-ran")); !os.IsNotExist(err) {
					t.Fatalf("%v ran a cleanup entrypoint or failed to check its marker: %v", args, err)
				}
				if len(args) == 0 && readSuggestTestConfig(t, st) != original {
					t.Fatal("review changed configuration")
				}
			}
			applied := readSuggestTestConfig(t, st)
			if !strings.HasPrefix(applied, original) || strings.Contains(applied, "invented-cleanup") ||
				strings.Join(loadConfig(st.Root).Clean, ", ") != "npm run clean, make clean" {
				t.Fatalf("apply did not preserve config and append a valid clean list:\n%s", applied)
			}
			if err := cmdConfigSuggest(io.Discard, io.Discard, []string{"--apply", "--include-risky"}); err != nil {
				t.Fatal(err)
			}
			if got := readSuggestTestConfig(t, st); got != applied {
				t.Fatalf("second apply changed config:\n%s", got)
			}
		})
	}
}

func readSuggestTestConfig(t *testing.T, st Store) string {
	t.Helper()
	data, err := os.ReadFile(repoConfigPath(st.Root))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSuggestCleanRespectsEffectiveConfig(t *testing.T) {
	for _, tc := range []struct{ name, repo, global, want string }{
		{"inherited", "", "[make global-clean]", "[make global-clean]"},
		{"overridden", "[make repo-clean]", "[make global-clean]", "[make repo-clean]"},
		{"disabled", "[]", "[make global-clean]", "[]"},
		{"empty global", "", "[]", "[]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			quietPATH(t)
			st := setupRepo(t)
			if err := os.MkdirAll(filepath.Dir(globalConfigPath()), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(globalConfigPath(), []byte("clean: "+tc.global+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			original := "version: 1\nverify: [spec validate, spec check]\n"
			if tc.repo != "" {
				original += "clean: " + tc.repo + "\n"
			}
			writeFile(t, st, ".spec/config.yml", original)
			if tc.name != "empty global" {
				writeFile(t, st, "Makefile", "clean:\n")
			}
			var out bytes.Buffer
			if err := cmdConfigSuggest(&out, io.Discard, []string{"--apply"}); err != nil {
				t.Fatal(err)
			}
			shown := strings.Join(strings.Fields(out.String()), " ")
			if !strings.Contains(shown, "Already configured:") || !strings.Contains(shown, "clean: (effective: "+tc.want+")") || strings.Contains(shown, "clean: [make clean]") {
				t.Fatalf("incorrect effective clean reporting:\n%s", &out)
			}
			if got := readSuggestTestConfig(t, st); got != original {
				t.Fatalf("configured clean should block append:\n%s", got)
			}
		})
	}
}

func TestSuggestCleanRevalidatesCache(t *testing.T) {
	for _, tc := range []struct{ name, pkg, makefile, cached, want string }{
		{"removed target", `{"scripts":{"clean":"echo ok"}}`, "# clean:\n", "[npm run clean, make clean]", "npm run clean"},
		{"changed script type", `{"scripts":{"clean":false}}`, "clean:\n", "[npm run clean, make clean]", "make clean"},
		{"changed manager", `{"packageManager":"pnpm@9","scripts":{"clean":"echo ok"}}`, "clean:\n", "[npm run clean]", ""},
		{"forged cache", "", "clean:\n", "[invented-cleanup, make clean, make clean]", "make clean"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			quietPATH(t)
			st := setupRepo(t)
			writeFile(t, st, ".spec/config.yml", "version: 1\n")
			writeFile(t, st, "package.json", tc.pkg)
			writeFile(t, st, "Makefile", tc.makefile)
			writeSuggestCache(st.Root, []suggestion{
				{"verify", "[custom verify]", "package.json"},
				{"clean", tc.cached, "unchecked cleanup citation"},
			})
			var out bytes.Buffer
			if err := cmdConfigSuggest(&out, io.Discard, []string{"--apply", "--include-risky"}); err != nil {
				t.Fatal(err)
			}
			cfg := loadConfig(st.Root)
			if got := strings.Join(cfg.Clean, ", "); got != tc.want {
				t.Fatalf("applied clean = %q, want %q; output:\n%s", got, tc.want, &out)
			}
			if got := strings.Join(verifyCommands(cfg.Verify), ", "); got != "custom verify" {
				t.Fatalf("other cached suggestion was not preserved: %q", got)
			}
			shown := out.String()
			if !strings.Contains(shown, "previous scan") || strings.Contains(shown, "unchecked cleanup citation") || strings.Contains(shown, "invented-cleanup") {
				t.Fatalf("incorrect cached suggestion output:\n%s", shown)
			}
			if tc.want == "" {
				if strings.Contains(shown, "clean:") || strings.Contains(readSuggestTestConfig(t, st), "clean:") {
					t.Fatalf("stale or unreviewed clean suggestion was shown or written:\n%s", shown)
				}
			} else if !strings.Contains(shown, "clean: ["+tc.want+"]") || !strings.Contains(shown, "Applying configuration does not run cleanup") {
				t.Fatalf("missing revalidated candidate or warning:\n%s", shown)
			}
		})
	}
}

func TestSuggestCleanHelp(t *testing.T) {
	var out, errs bytes.Buffer
	if code := run([]string{"config", "suggest", "--help"}, &out, &errs); code != 0 {
		t.Fatalf("help exited %d: %s", code, &errs)
	}
	shown := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{"root package.json", "scripts.clean", "Makefile", "may delete files", "Review", "Applying configuration does not run cleanup"} {
		if !strings.Contains(shown, want) {
			t.Errorf("help missing %q", want)
		}
	}
}

func TestSuggestRiskGate(t *testing.T) {
	st := setupRepo(t)
	writeFile(t, st, ".spec/config.yml", "agent: none\n")
	writeFile(t, st, "package.json", `{"scripts":{"clean":"touch must-not-run"}}`)
	sugs := []suggestion{{"build", "[touch must-not-run]", "package.json"}, {"deploy", "[touch must-not-run]", "package.json"}, {"release", "true", "package.json"}, {"agent", "claude", "package.json"}, {"clean", "[npm run clean]", "package.json: scripts.clean"}}
	writeSuggestCache(st.Root, sugs)
	var out bytes.Buffer
	if err := cmdConfigSuggest(&out, io.Discard, []string{"--apply"}); err != nil {
		t.Fatal(err)
	}
	cfg := readSuggestTestConfig(t, st)
	if !strings.Contains(cfg, "build:") || strings.Contains(cfg, "deploy:") || strings.Contains(cfg, "release:") || strings.Contains(cfg, "clean:") {
		t.Fatalf("incorrect default gate: %s", cfg)
	}
	if !strings.Contains(out.String(), "Skipped higher-risk") || !strings.Contains(out.String(), "--include-risky") {
		t.Fatal(out.String())
	}
	if _, err := os.Stat(suggestCachePath(st.Root)); err != nil {
		t.Fatal("partial apply lost cache", err)
	}
	before := cfg
	out.Reset()
	if err := cmdConfigSuggest(&out, io.Discard, []string{"--apply"}); err != nil {
		t.Fatal(err)
	}
	if readSuggestTestConfig(t, st) != before {
		t.Fatal("all-skipped apply changed config")
	}
	if err := cmdConfigSuggest(&out, io.Discard, []string{"--apply", "--include-risky"}); err != nil {
		t.Fatal(err)
	}
	cfg = readSuggestTestConfig(t, st)
	if !strings.Contains(cfg, "deploy:") || !strings.Contains(cfg, "release:") || !strings.Contains(cfg, "clean:") || strings.Count(cfg, "build:") != 1 {
		t.Fatal(cfg)
	}
	if _, err := os.Stat(suggestCachePath(st.Root)); !os.IsNotExist(err) {
		t.Fatal("fully consumed cache remains")
	}
	if _, err := os.Stat(filepath.Join(st.Root, "must-not-run")); !os.IsNotExist(err) {
		t.Fatal("suggestions executed")
	}
}

func TestSuggestIncludeRiskyRequiresApply(t *testing.T) {
	err := cmdConfigSuggest(io.Discard, io.Discard, []string{"--include-risky"})
	if err == nil || !strings.Contains(err.Error(), "--apply") {
		t.Fatalf("expected usage: %v", err)
	}
}

func TestSuggestionRiskClasses(t *testing.T) {
	for _, tc := range []struct {
		key, class string
		optIn      bool
	}{
		{"verify", "checks", false}, {"pre_commit", "checks", false}, {"build", "local-write", false},
		{"clean", "destructive", true}, {"deploy", "external", true}, {"release", "external", true},
		{"agent", "automation", true}, {"unexpected", "unknown", true},
	} {
		class, reason, optIn := suggestionRisk(tc.key)
		if class != tc.class || optIn != tc.optIn || reason == "" {
			t.Fatalf("%s: %s / %s / %t", tc.key, class, reason, optIn)
		}
	}
}

func TestSuggestAllRiskyPreservesCache(t *testing.T) {
	st := setupRepo(t)
	writeFile(t, st, ".spec/config.yml", "agent: none\n")
	writeFile(t, st, "fly.toml", "app = \"x\"\n")
	kept, rejected := suggestionsFromAgent(st.Root, "deploy: [touch never-run] # fly.toml")
	if len(rejected) != 0 {
		t.Fatalf("verifiable citation rejected: %v", rejected)
	}
	writeSuggestCache(st.Root, kept)
	before, err := os.ReadFile(suggestCachePath(st.Root))
	if err != nil {
		t.Fatal(err)
	}
	original := readSuggestTestConfig(t, st)
	var out bytes.Buffer
	if err := cmdConfigSuggest(&out, io.Discard, []string{"--apply"}); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(suggestCachePath(st.Root))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) || readSuggestTestConfig(t, st) != original {
		t.Fatal("all-skipped apply modified cache or config")
	}
	for _, text := range []string{"[external]", "fly.toml", "not safety guarantees", "No eligible", "--include-risky"} {
		if !strings.Contains(out.String(), text) {
			t.Fatalf("missing %q: %s", text, out.String())
		}
	}
	if _, err := os.Stat(filepath.Join(st.Root, "never-run")); !os.IsNotExist(err) {
		t.Fatal("command ran")
	}
}
