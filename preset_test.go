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
