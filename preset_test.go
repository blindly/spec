package main

// FEAT-113: spec config preset applies reusable config fragments.

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/testutil"
)

func writePreset(t *testing.T, dir, name, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name+".yml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPresetResolvePrecedence(t *testing.T) {
	st := setupRepo(t)
	repoDir := filepath.Join(st.Root, ".spec", "presets")
	globalDir := config.PresetDir()

	// built-in only
	p, err := loadPreset(st.Root, "orbit")
	if err != nil || p.Source != "built-in" {
		t.Fatalf("want built-in orbit, got %+v err=%v", p, err)
	}

	// global shadows built-in
	writePreset(t, globalDir, "orbit", "name: orbit\ndescription: global\nbuild: [echo global]\n")
	p, err = loadPreset(st.Root, "orbit")
	if err != nil || p.Source != "global" {
		t.Fatalf("want global orbit, got %+v err=%v", p, err)
	}

	// repo shadows global
	writePreset(t, repoDir, "orbit", "name: orbit\ndescription: repo\nbuild: [echo repo]\n")
	p, err = loadPreset(st.Root, "orbit")
	if err != nil || p.Source != "repo" {
		t.Fatalf("want repo orbit, got %+v err=%v", p, err)
	}
}

func TestPresetUnknownKeyRejected(t *testing.T) {
	st := setupRepo(t)
	writePreset(t, filepath.Join(st.Root, ".spec", "presets"), "bad", "name: bad\nnot_a_key: [x]\n")
	_, err := loadPreset(st.Root, "bad")
	if err == nil || !strings.Contains(err.Error(), "not_a_key") {
		t.Fatalf("want error naming the unknown key, got %v", err)
	}
}

func TestPresetApplyRiskGating(t *testing.T) {
	st := setupRepo(t)
	writePreset(t, filepath.Join(st.Root, ".spec", "presets"), "p",
		"name: p\nbuild: [echo build]\nclean: [echo clean]\ndeploy: [echo deploy]\n")

	var out bytes.Buffer
	if err := cmdConfigPreset(&out, io.Discard, []string{"apply", "p"}); err != nil {
		t.Fatal(err)
	}
	cfg := config.ParseConfigFile(config.RepoConfigPath(st.Root))
	if cfg["build"] != "[echo build]" {
		t.Fatalf("build should apply: %q", cfg["build"])
	}
	if _, ok := cfg["clean"]; ok {
		t.Fatal("clean must be gated behind --include-risky")
	}
	if _, ok := cfg["deploy"]; ok {
		t.Fatal("deploy must be gated behind --include-risky")
	}
	if !strings.Contains(out.String(), "--include-risky") {
		t.Fatalf("want skipped-risk guidance:\n%s", out.String())
	}

	out.Reset()
	if err := cmdConfigPreset(&out, io.Discard, []string{"apply", "p", "--include-risky"}); err != nil {
		t.Fatal(err)
	}
	cfg = config.ParseConfigFile(config.RepoConfigPath(st.Root))
	if cfg["clean"] != "[echo clean]" || cfg["deploy"] != "[echo deploy]" {
		t.Fatalf("risky keys should apply with the flag: %#v", cfg)
	}
}

func TestPresetApplyNoOverwriteAndForce(t *testing.T) {
	st := setupRepo(t)
	writeFile(t, st, ".spec/config.yml", "version: 1\nbuild: [echo original]\n")
	writePreset(t, filepath.Join(st.Root, ".spec", "presets"), "p", "name: p\nbuild: [echo preset]\n")

	if err := cmdConfigPreset(io.Discard, io.Discard, []string{"apply", "p"}); err != nil {
		t.Fatal(err)
	}
	if got := config.ParseConfigFile(config.RepoConfigPath(st.Root))["build"]; got != "[echo original]" {
		t.Fatalf("existing key must be left untouched, got %q", got)
	}

	if err := cmdConfigPreset(io.Discard, io.Discard, []string{"apply", "p", "--force"}); err != nil {
		t.Fatal(err)
	}
	if got := config.ParseConfigFile(config.RepoConfigPath(st.Root))["build"]; got != "[echo preset]" {
		t.Fatalf("--force should replace, got %q", got)
	}
}

func TestPresetApplyUnionSkills(t *testing.T) {
	st := setupRepo(t)
	writeFile(t, st, ".spec/config.yml", "version: 1\nskills: [existing]\n")
	writePreset(t, filepath.Join(st.Root, ".spec", "presets"), "p", "name: p\nskills: [orbit-html-apps]\n")

	if err := cmdConfigPreset(io.Discard, io.Discard, []string{"apply", "p"}); err != nil {
		t.Fatal(err)
	}
	skills := config.ConfigFileSkills(config.RepoConfigPath(st.Root))
	if len(skills) != 2 || skills[0] != "existing" || skills[1] != "orbit-html-apps" {
		t.Fatalf("skills should union, got %v", skills)
	}
}

func TestPresetSaveRoundTrip(t *testing.T) {
	st := setupRepo(t)
	writeFile(t, st, ".spec/config.yml", "version: 1\nbuild: [go build ./...]\nverify: [go test ./...]\n")

	if err := cmdConfigPreset(io.Discard, io.Discard, []string{"save", "golocal", "--keys", "build,verify"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(st.Root, ".spec", "presets", "golocal.yml")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("preset not written: %v", err)
	}
	p, err := loadPreset(st.Root, "golocal")
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != "repo" {
		t.Fatalf("want repo source, got %s", p.Source)
	}
	got := map[string]string{}
	for _, v := range p.Values {
		got[v.Key] = v.Value
	}
	if got["build"] != "[go build ./...]" || got["verify"] != "[go test ./...]" {
		t.Fatalf("round-trip mismatch: %#v", got)
	}

	// overwrite refused without --force
	if err := cmdConfigPreset(io.Discard, io.Discard, []string{"save", "golocal", "--keys", "build"}); err == nil {
		t.Fatal("save must refuse to overwrite without --force")
	}
	if err := cmdConfigPreset(io.Discard, io.Discard, []string{"save", "golocal", "--keys", "build", "--force"}); err != nil {
		t.Fatalf("--force should overwrite: %v", err)
	}
}

// FEAT-115: spec init --preset scaffolds files and seeds fact hints.

func TestInitPresetOrbitScaffolds(t *testing.T) {
	st := setupRepo(t)
	var buf bytes.Buffer
	if err := cmdInitArgs(&buf, io.Discard, []string{"--preset", "orbit", "--include-risky"}); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(st.Root, "scripts", "deploy.sh")
	info, err := os.Stat(shim)
	if err != nil {
		t.Fatalf("deploy shim not created: %v", err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("shim not executable: %v", info.Mode())
	}
	cfg := config.ParseConfigFile(config.RepoConfigPath(st.Root))
	for _, key := range []string{"skills", "verify", "deploy"} {
		if cfg[key] == "" {
			t.Fatalf("preset key %q not applied: %v", key, cfg)
		}
	}
	facts, _ := os.ReadFile(filepath.Join(st.Root, ".spec", "facts.yml"))
	for _, key := range []string{"orbit_dest", "orbit_sources", "orbit_stamp"} {
		if !strings.Contains(string(facts), "# "+key+":") {
			t.Fatalf("missing fact hint %q in:\n%s", key, facts)
		}
	}
}

func TestInitPresetKeepsExistingShim(t *testing.T) {
	st := setupRepo(t)
	shim := filepath.Join(st.Root, "scripts", "deploy.sh")
	if err := os.MkdirAll(filepath.Dir(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	custom := "#!/bin/sh\necho custom\n"
	if err := os.WriteFile(shim, []byte(custom), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := cmdInitArgs(io.Discard, io.Discard, []string{"--preset", "orbit", "--include-risky"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(shim)
	if string(got) != custom {
		t.Fatalf("shim overwritten without --force:\n%s", got)
	}
	if err := cmdInitArgs(io.Discard, io.Discard, []string{"--preset", "orbit", "--include-risky", "--force"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(shim); string(got) == custom {
		t.Fatal("--force did not replace the shim")
	}
}

func TestInitPresetRiskGatingSkipsScaffold(t *testing.T) {
	st := setupRepo(t)
	if err := cmdInitArgs(io.Discard, io.Discard, []string{"--preset", "orbit"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(st.Root, "scripts", "deploy.sh")); !os.IsNotExist(err) {
		t.Fatal("shim written despite gated deploy key")
	}
	cfg := config.ParseConfigFile(config.RepoConfigPath(st.Root))
	if cfg["deploy"] != "" {
		t.Fatalf("gated deploy key was written: %v", cfg)
	}
}

func TestInitPresetFactHintsRespectExisting(t *testing.T) {
	st := setupRepo(t)
	facts := filepath.Join(st.Root, ".spec", "facts.yml")
	if err := os.WriteFile(facts, []byte("orbit_dest: Games/Mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cmdInitArgs(io.Discard, io.Discard, []string{"--preset", "orbit"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(facts)
	if !strings.Contains(string(got), "orbit_dest: Games/Mine") {
		t.Fatalf("existing fact changed:\n%s", got)
	}
	if strings.Contains(string(got), "# orbit_dest:") {
		t.Fatalf("hint written for an existing fact:\n%s", got)
	}
}

func TestInitPresetVite(t *testing.T) {
	st := setupRepo(t)
	if err := cmdInitArgs(io.Discard, io.Discard, []string{"--preset", "orbit-vite", "--include-risky"}); err != nil {
		t.Fatal(err)
	}
	cfg := config.ParseConfigFile(config.RepoConfigPath(st.Root))
	if !strings.Contains(cfg["build"], "npm run build") {
		t.Fatalf("orbit-vite build not applied: %v", cfg)
	}
	if _, err := os.Stat(filepath.Join(st.Root, "scripts", "deploy.sh")); err != nil {
		t.Fatalf("orbit-vite shim missing: %v", err)
	}
	facts, _ := os.ReadFile(filepath.Join(st.Root, ".spec", "facts.yml"))
	if !strings.Contains(string(facts), `["dist"]`) {
		t.Fatalf("orbit-vite fact hint missing dist: \n%s", facts)
	}
}

// FEAT-113: the python preset targets uv projects.
func TestInitPresetPythonUv(t *testing.T) {
	st := setupRepo(t)
	if err := cmdInitArgs(io.Discard, io.Discard, []string{"--preset", "python", "--include-risky"}); err != nil {
		t.Fatal(err)
	}
	cfg := config.ParseConfigFile(config.RepoConfigPath(st.Root))
	for key, want := range map[string]string{
		"build":      "uv sync",
		"verify":     "uv run ruff check .",
		"pre_commit": "uv run ruff check .",
		"clean":      ".venv",
	} {
		if !strings.Contains(cfg[key], want) {
			t.Fatalf("python preset %s = %q, want substring %q", key, cfg[key], want)
		}
	}
	if !strings.Contains(cfg["verify"], "uv run pytest") {
		t.Fatalf("verify missing pytest: %q", cfg["verify"])
	}
}

// TASK-027: bare --preset lists presets instead of erroring.

func TestInitBarePresetLists(t *testing.T) {
	st := setupRepo(t)
	writePreset(t, filepath.Join(st.Root, ".spec", "presets"), "mine", "name: mine\nbuild: [echo x]\n")
	var buf bytes.Buffer
	if err := cmdInitArgs(&buf, io.Discard, []string{"--preset"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"orbit", "mine", "[repo]", "[built-in]"} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("listing missing %q:\n%s", want, buf.String())
		}
	}
}

func TestInitBarePresetOutsideRepo(t *testing.T) {
	dir := testutil.SetupRepoDir(t)
	var buf bytes.Buffer
	if err := cmdInitArgs(&buf, io.Discard, []string{"--preset"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "orbit") {
		t.Fatalf("built-in presets missing:\n%s", buf.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".spec")); !os.IsNotExist(err) {
		t.Fatal("bare --preset initialized a repository")
	}
}

func TestInitPresetFollowedByFlag(t *testing.T) {
	setupRepo(t)
	err := cmdInitArgs(io.Discard, io.Discard, []string{"--preset", "--force"})
	if err == nil || !strings.Contains(err.Error(), "needs a name") {
		t.Fatalf("--preset followed by a flag should error, got %v", err)
	}
}
