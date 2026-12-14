package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writePersona(t *testing.T, st Store, name, content string) {
	t.Helper()
	dir := personaDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPersonaResolutionAndUse(t *testing.T) {
	st := setupRepo(t)
	writePersona(t, st, "dpa", "# DPA\n\nYou are a DPA dev.\n")
	writePersona(t, st, "go", "# Go\n\nYou are a Go dev.\n")

	role, source := roleFor(st, loadConfig(st.Root))
	if role != "" || source != "" {
		t.Fatalf("no role expected, got %q from %q", role, source)
	}

	var out, errs bytes.Buffer
	if err := cmdPersona([]string{"use", "dpa"}, &out, &errs); err != nil {
		t.Fatal(err)
	}
	cfg := loadConfig(st.Root)
	if cfg.Persona != "dpa" {
		t.Fatalf("persona not written to config: %q", cfg.Persona)
	}
	role, source = roleFor(st, cfg)
	if role != "# DPA\n\nYou are a DPA dev." || !strings.Contains(source, `persona "dpa"`) {
		t.Fatalf("role=%q source=%q", role, source)
	}
	if !strings.Contains(repoContext(st, 50), "You are a DPA dev.") {
		t.Fatal("persona absent from repoContext")
	}

	// listing marks the active persona
	out.Reset()
	if err := cmdPersona(nil, &out, &errs); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "* dpa") || !strings.Contains(out.String(), "  go") {
		t.Fatalf("listing: %q", out.String())
	}

	// spec role shows effective role + source note
	out.Reset()
	errs.Reset()
	if code := run([]string{"role"}, &out, &errs); code != 0 {
		t.Fatal(errs.String())
	}
	if !strings.Contains(out.String(), "You are a DPA dev.") || !strings.Contains(errs.String(), `(from persona "dpa"`) {
		t.Fatalf("role output %q / %q", out.String(), errs.String())
	}

	// project role wins
	writeFile(t, st, ".spec/role.md", "PROJECT ROLE")
	if role, source = roleFor(st, loadConfig(st.Root)); role != "PROJECT ROLE" || source != ".spec/role.md" {
		t.Fatalf("project role lost: %q %q", role, source)
	}
	if !strings.Contains(repoContext(st, 50), "PROJECT ROLE") {
		t.Fatal("project role absent from repoContext")
	}

	// use none clears the key
	out.Reset()
	if err := cmdPersona([]string{"use", "none"}, &out, &errs); err != nil {
		t.Fatal(err)
	}
	if cfg := loadConfig(st.Root); cfg.Persona != "" {
		t.Fatalf("persona not cleared: %q", cfg.Persona)
	}

	// using a missing persona fails
	if err := cmdPersona([]string{"use", "missing"}, &out, &errs); err == nil {
		t.Fatal("use of missing persona accepted")
	}
	// traversal names are rejected everywhere
	if loadPersona("../role") != "" || cmdPersona([]string{"use", "../role"}, &out, &errs) == nil {
		t.Fatal("traversal name accepted")
	}
}

func TestPersonaView(t *testing.T) {
	st := setupRepo(t)
	writePersona(t, st, "dpa", "# DPA\n\nYou are a DPA dev.\n")
	writePersona(t, st, "go", "# Go\n\nYou are a Go dev.\n")

	var out, errs bytes.Buffer
	// verbatim file contents to stdout
	if err := cmdPersona([]string{"view", "go"}, &out, &errs); err != nil {
		t.Fatal(err)
	}
	if out.String() != "# Go\n\nYou are a Go dev.\n" {
		t.Fatalf("view output: %q", out.String())
	}
	// no name and no active persona errors
	if err := cmdPersona([]string{"view"}, &out, &errs); err == nil {
		t.Fatal("view without name or active persona accepted")
	}
	// no name cats the active persona
	if err := cmdPersona([]string{"use", "dpa"}, &out, &errs); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := cmdPersona([]string{"view"}, &out, &errs); err != nil {
		t.Fatal(err)
	}
	if out.String() != "# DPA\n\nYou are a DPA dev.\n" {
		t.Fatalf("view output: %q", out.String())
	}
	// missing and invalid names are rejected
	if err := cmdPersona([]string{"view", "missing"}, &out, &errs); err == nil {
		t.Fatal("view of missing persona accepted")
	}
	if err := cmdPersona([]string{"view", "../role"}, &out, &errs); err == nil {
		t.Fatal("traversal name accepted")
	}
}

func TestRoleAdopt(t *testing.T) {
	st := setupRepo(t)
	writePersona(t, st, "dpa", "# DPA\n\nYou are a DPA dev.\n")
	var out, errs bytes.Buffer

	// nothing to adopt
	if err := cmdRole([]string{"adopt"}, &out, &errs); err == nil {
		t.Fatal("adopt without persona accepted")
	}
	if err := cmdPersona([]string{"use", "dpa"}, &out, &errs); err != nil {
		t.Fatal(err)
	}
	if err := cmdRole([]string{"adopt"}, &out, &errs); err != nil {
		t.Fatal(err)
	}
	if got := loadRole(st.Root); got != "# DPA\n\nYou are a DPA dev." {
		t.Fatalf("adopted role: %q", got)
	}
	// second adopt refuses — project role exists now
	if err := cmdRole([]string{"adopt"}, &out, &errs); err == nil {
		t.Fatal("adopt over existing role accepted")
	}
}

func TestPersonaRefineIsRepoBlind(t *testing.T) {
	st := setupRepo(t)
	writePersona(t, st, "dpa", "# DPA\n\nOld text.\n")
	fakeRefineAgent(t, st, "# DPA\n\nYou are a DPA dev.\n")
	writeFile(t, st, "fakeagent.sh", "#!/bin/sh\ncat > prompt.txt\ncat agent-out.txt\n")
	var out, errs bytes.Buffer
	if err := cmdPersona([]string{"refine", "dpa"}, &out, &errs); err != nil {
		t.Fatal(err)
	}
	if got := loadPersona("dpa"); got != "# DPA\n\nYou are a DPA dev." {
		t.Fatalf("persona not updated: %q", got)
	}
	prompt, err := os.ReadFile(filepath.Join(st.Root, "prompt.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(prompt), "Repository root:") {
		t.Fatal("repo context leaked into persona refine")
	}
	if !strings.Contains(string(prompt), "Current persona:\n# DPA\n\nOld text.") {
		t.Fatal("current persona missing from prompt")
	}
	// bad output leaves the persona alone
	fakeRefineAgent(t, st, "no heading here\n")
	if err := cmdPersona([]string{"refine", "dpa"}, &out, &errs); err == nil {
		t.Fatal("heading-less output accepted")
	}
	if loadPersona("dpa") != "# DPA\n\nYou are a DPA dev." {
		t.Fatal("persona lost on bad output")
	}
}

// FEAT-114 / TASK-026: a configured persona is validated, not silently ignored.

func writeGoRepoTags(t *testing.T, root string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/x\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckPersonaMissingFails(t *testing.T) {
	st := setupRepo(t)
	writeFile(t, st, ".spec/config.yml", "version: 1\npersona: ghost\n")
	var out bytes.Buffer
	if code := run([]string{"check", "--repo"}, &out, io.Discard); code == 0 {
		t.Fatalf("missing persona must fail check, got 0:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "ghost") || !strings.Contains(out.String(), "personas/ghost.md") {
		t.Fatalf("want actionable missing-persona message, got:\n%s", out.String())
	}
}

func TestCheckPersonaAppliesToMismatchWarns(t *testing.T) {
	st := setupRepo(t)
	writeGoRepoTags(t, st.Root)
	writePersona(t, st, "biz", "---\napplies_to: [consulting, salesforce]\n---\n\n# Biz\n\nYou are a consultant.\n")
	writeFile(t, st, ".spec/config.yml", "version: 1\npersona: biz\n")
	var out bytes.Buffer
	if err := cmdCheckScoped(&out, io.Discard, checkRepo); err != nil {
		t.Fatalf("mismatch must warn, not fail: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "may be the wrong role") {
		t.Fatalf("want mismatch warning, got:\n%s", out.String())
	}
}

func TestCheckPersonaMatchingOrNoTagsSilent(t *testing.T) {
	st := setupRepo(t)
	writeGoRepoTags(t, st.Root)
	writePersona(t, st, "gop", "applies_to: [go]\n\n# Go\n\nYou are a Go dev.\n")
	writeFile(t, st, ".spec/config.yml", "version: 1\npersona: gop\n")
	var out bytes.Buffer
	if err := cmdCheckScoped(&out, io.Discard, checkRepo); err != nil {
		t.Fatalf("match must not fail: %v", err)
	}
	if strings.Contains(out.String(), "persona") {
		t.Fatalf("matching persona should be silent, got:\n%s", out.String())
	}

	writePersona(t, st, "plain", "# Plain\n\nYou are plain.\n")
	writeFile(t, st, ".spec/config.yml", "version: 1\npersona: plain\n")
	out.Reset()
	if err := cmdCheckScoped(&out, io.Discard, checkRepo); err != nil {
		t.Fatalf("untagged persona must not fail: %v", err)
	}
	if strings.Contains(out.String(), "persona") {
		t.Fatalf("untagged persona should be silent, got:\n%s", out.String())
	}
}

func TestCheckPersonaRoleFileWins(t *testing.T) {
	st := setupRepo(t)
	writeFile(t, st, ".spec/config.yml", "version: 1\npersona: ghost\n")
	writeFile(t, st, ".spec/role.md", "PROJECT ROLE")
	var out bytes.Buffer
	if err := cmdCheckScoped(&out, io.Discard, checkRepo); err != nil {
		t.Fatalf("project role should suppress persona validation: %v", err)
	}
	if strings.Contains(out.String(), "ghost") {
		t.Fatalf("role file wins; want no persona diagnostic, got:\n%s", out.String())
	}
}

func TestStatusShowsMissingPersona(t *testing.T) {
	st := setupRepo(t)
	_ = st
	writeFile(t, st, ".spec/config.yml", "version: 1\npersona: ghost\n")
	var out bytes.Buffer
	if code := run([]string{"status"}, &out, io.Discard); code != 0 {
		t.Fatal("status should not fail")
	}
	if !strings.Contains(out.String(), "MISSING") {
		t.Fatalf("status should flag the missing persona:\n%s", out.String())
	}
}

func TestParsePersonaMeta(t *testing.T) {
	cases := []struct {
		name string
		body string
		tags []string
		rest string
	}{
		{"frontmatter", "---\napplies_to: [go, js]\n---\n\n# T\nbody", []string{"go", "js"}, "# T\nbody"},
		{"header", "applies_to: go\ntags: [Astro]\n\n# T", []string{"go", "astro"}, "# T"},
		{"none", "# T\n\nbody", nil, "# T\n\nbody"},
		{"unknown-ignored", "---\nfoo: bar\napplies_to: [x]\n---\n\n# T", []string{"x"}, "# T"},
	}
	for _, c := range cases {
		meta, rest := parsePersonaMeta(c.body)
		if strings.Join(meta.AppliesTo, ",") != strings.Join(c.tags, ",") || rest != c.rest {
			t.Errorf("%s: tags=%v rest=%q (want %v %q)", c.name, meta.AppliesTo, rest, c.tags, c.rest)
		}
	}
}

func TestSuggestIncludesPersona(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	quietPATH(t)
	st := setupRepo(t)
	writePersona(t, st, "gop", "# Go\n\nYou are a Go dev.\n")
	promptFile := filepath.Join(st.Root, "seen-prompt.txt")
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > "+promptFile+"\necho 'build: [make build]    # Makefile: build target'\n"), 0o755)
	writeFile(t, st, ".spec/config.yml", "version: 1\npersona: gop\nagent_cmd: sh "+fake+"\n")
	writeFile(t, st, "Makefile", "build:\n\techo build\n")

	var out, errs bytes.Buffer
	if err := cmdConfigSuggest(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	seen, err := os.ReadFile(promptFile)
	if err != nil {
		t.Fatalf("agent prompt not captured: %v", err)
	}
	if !strings.Contains(string(seen), "You are a Go dev.") {
		t.Fatalf("suggest must run the agent with the persona in its prompt; saw:\n%s", seen)
	}
}
