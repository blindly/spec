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
	out := suggestionsFromAgent(`
Here are suggestions:
build: go build -o x .    # go.mod
verify: [go test ./..., spec validate]    # ci.yml + .spec/
pre_commit: [ruff check]
deploy: [fly deploy]
release: true
build: duplicate
editor: vim
not a config line
`, "claude")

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
}

func TestSuggestAgentFirst(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	quietPATH(t)
	st := setupRepo(t)
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte(`#!/bin/sh
echo "build: [make build]    # Makefile build target"
echo "verify: [make test]    # Makefile test target"
echo "release: true    # VERSION file"
`), 0o755)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+"\n"), 0o644)
	os.WriteFile(filepath.Join(st.Root, "go.mod"), []byte("module x\n"), 0o644)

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

func TestSuggestAgentFallsBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	quietPATH(t)
	st := setupRepo(t)
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\necho 'no config lines here'\n"), 0o755)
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
printf '%s\n' 'verify: [make test]  # from agent'
`)
	st := setupRepo(t)
	calls := filepath.Join(t.TempDir(), "calls")
	t.Setenv("CLAUDE_CALLS", calls)
	const config = "agent: claude\nagents:\n  base:\n    model: opus\n"
	writeFile(t, st, ".spec/config.yml", config)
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
		string(data) != config+"\n# suggested by spec config suggest\nverify: [make test]\n" {
		t.Fatalf("suggest --apply should append only the flat suggestion: config = %q, err = %v", data, err)
	}
}
