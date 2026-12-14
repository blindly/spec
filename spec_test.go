package main

import (
	"bytes"
	agentpkg "github.com/blindly/spec/internal/agent"
	testutil "github.com/blindly/spec/internal/testutil"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Every command shown in usage must dispatch — a documented command that
// isn't in commands prints "unknown command" (shipped once with push).
func TestEveryDocumentedCommandDispatches(t *testing.T) {
	special := map[string]bool{"version": true, "completion": true, "help": true, "__complete": true}
	for _, d := range commandDocs {
		if _, ok := commands[d.name]; !ok && !special[d.name] {
			t.Errorf("documented command %q not in commands map", d.name)
		}
	}
	for name := range commands {
		if name == "list" { // documented alias of ls
			continue
		}
		if _, ok := commandDocByName[name]; !ok {
			t.Errorf("dispatched command %q has no help entry", name)
		}
	}
}

func TestSpecSkillTeachesCommitAndReviewArtifactWorkflow(t *testing.T) {
	payload := strings.ToLower(strings.Join(strings.Fields(specSkillPayload()), " "))
	for _, want := range []string{
		"never mutate repository state with raw git commands: do not run `git add`, `git commit`, or `git push`",
		"`spec commit` and `spec push` are the supported mutation interfaces",
		"read-only inspection such as `git status`,",
		"`git diff`, and `git log` remains legitimate",
		"a successful `spec commit`",
		"automatically removes pending `review_*.md` reports",
		"finish the harness handoff before committing",
		"manual removal is only for review work abandoned without a commit",
	} {
		if !strings.Contains(payload, want) {
			t.Errorf("embedded spec skill missing guidance %q", want)
		}
	}
}

func TestSpecSkillTeachesDiffCorrelation(t *testing.T) {
	payload := strings.ToLower(strings.Join(strings.Fields(specSkillPayload()), " "))
	for _, want := range []string{
		"before `spec commit`, run `spec diff`",
		"which covering specs changed for each covered file",
		"an unrelated spec update can satisfy the broad presence signal",
		"without satisfying per-file correlation",
		"the report is advisory and `spec commit` enforces the workflow",
		"human output compacts long shared-coverage lists",
		"use `--json` when automation needs every covering or execution id",
	} {
		if !strings.Contains(payload, want) {
			t.Errorf("embedded spec skill missing diff correlation guidance %q", want)
		}
	}
}

func TestSpecSkillTeachesReminderUsage(t *testing.T) {
	payload := strings.ToLower(strings.Join(strings.Fields(specSkillPayload()), " "))
	for _, want := range []string{
		"recurring obligations live in `.spec/reminders.yml`",
		"committed shared state",
		"inspect them with `spec remind` or `spec remind list`",
		"entries show due, cadence, last-done date, and any linked spec",
		"new entries start due",
		"`spec remind add <title>",
		"linking the mandating spec",
		"elapsed-day cadences",
		"calendar periods",
		"mark it `spec remind done <id>`",
		"`spec remind remove <id>`",
		"reminder mutations are repo changes to include in the normal `spec commit`",
		"never ignore it",
	} {
		if !strings.Contains(payload, want) {
			t.Errorf("embedded spec skill missing reminder guidance %q", want)
		}
	}
}

func TestConfigKeysListing(t *testing.T) {
	st := setupRepo(t)
	var out bytes.Buffer
	if err := cmdConfig(&out, io.Discard, []string{"keys"}); err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		key, _, _ := strings.Cut(line, " ")
		rows[key] = line
	}
	canonical, legacy := map[string]string{}, map[string]string{}
	for _, alias := range structuredAgentAliases {
		canonical[alias.Legacy] = alias.Canonical
		legacy[alias.Canonical] = alias.Legacy
	}
	dump := loadConfig(st.Root).String()
	for _, k := range configKeys {
		row, ok := rows[k.Name]
		if !ok {
			t.Errorf("spec config keys output missing %q", k.Name)
			continue
		}
		if strings.HasPrefix(k.Name, "agents.") {
			want := "report path; write nested " + strings.ReplaceAll(k.Name, ".", " > ")
			if flat := legacy[k.Name]; flat != "" {
				want += " (legacy flat key: " + flat + ")"
			}
			if !strings.HasSuffix(row, want) {
				t.Errorf("config keys row %q should end with %q", row, want)
			}
		}
		reportKey := k.Name
		if path := canonical[k.Name]; path != "" {
			reportKey = path
		}
		if k.Set != nil && !strings.Contains("\n"+dump, "\n"+reportKey+":") {
			t.Errorf("spec config value dump missing %q", reportKey)
		}
	}
}

func TestConfigHelpDistinguishesReportPathsFromInput(t *testing.T) {
	for _, want := range []string{
		"reported under dotted paths, e.g. agents.base.harness",
		"Write nested YAML rather than a literal dotted key:\n    agents:\n      base:\n        harness: freehand",
		"legacy flat key agent: freehand is also accepted",
	} {
		if !strings.Contains(commandDocByName["config"], want) {
			t.Errorf("config help missing %q", want)
		}
	}
}

func TestFrontmatterRoundTrip(t *testing.T) {
	meta := map[string][]string{
		"id":         {"FEAT-001"},
		"depends_on": {"PROJ-001", "FEAT-002"},
	}
	text := dumpFrontmatter(meta, "# Hello\n\nbody\n")
	got, body := parseFrontmatter(text)
	if got["id"][0] != "FEAT-001" || len(got["depends_on"]) != 2 || got["depends_on"][1] != "FEAT-002" {
		t.Fatalf("bad meta: %v", got)
	}
	if !strings.Contains(body, "# Hello") {
		t.Fatalf("bad body: %q", body)
	}
}

func TestFrontmatterRewriteIsStable(t *testing.T) {
	text := dumpFrontmatter(map[string][]string{"id": {"X-1"}}, "# Title\n\nbody\n")
	for i := 0; i < 3; i++ {
		meta, body := parseFrontmatter(text)
		if again := dumpFrontmatter(meta, body); again != text {
			t.Fatalf("rewrite %d changed the file:\n%q\nvs\n%q", i, text, again)
		}
	}
}

func TestFrontmatterNoHeader(t *testing.T) {
	meta, body := parseFrontmatter("# Just markdown\n")
	if len(meta) != 0 || body != "# Just markdown\n" {
		t.Fatalf("expected passthrough, got %v %q", meta, body)
	}
}

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.md")
	os.WriteFile(path, []byte("original"), 0o644)
	if err := writeFileAtomic(path, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "new" {
		t.Fatalf("got %q", data)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("temp file left behind: %v", entries)
	}
	// failed write (unwritable dir) leaves the original intact
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a non-root POSIX user to make the dir unwritable")
	}
	os.Chmod(dir, 0o555)
	defer os.Chmod(dir, 0o755)
	if err := writeFileAtomic(path, []byte("clobbered"), 0o644); err == nil {
		t.Fatal("expected error writing into read-only dir")
	}
	if data, _ := os.ReadFile(path); string(data) != "new" {
		t.Fatalf("original changed: %q", data)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("temp file left behind: %v", entries)
	}
}

func setupRepo(t *testing.T) Store {
	t.Helper()
	// Testutil owns the temp/env/chdir scaffolding; cmdInit stays here because
	// it seeds the managed skill library that many tests rely on.
	dir := testutil.SetupRepoDir(t)
	if err := cmdInit(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	return Store{Root: dir}
}

// setHome delegates to internal/testutil; os.UserHomeDir ignores HOME on
// Windows, so both %HOME% and %USERPROFILE% are set.
func setHome(t *testing.T, dir string) { testutil.SetHome(t, dir) }

func TestInitAndNew(t *testing.T) {
	st := setupRepo(t)
	for _, p := range []string{
		filepath.Join(st.Root, ".devin", "skills", "spec"),
		filepath.Join(st.Root, ".claude", "skills", "spec"),
		filepath.Join(st.Root, ".agents", "skills", "spec"),
	} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("global spec skill must not install into repo target %s", p)
		}
	}
	data, err := os.ReadFile(filepath.Join(librarySkillDir("spec"), "SKILL.md"))
	if err != nil || !strings.Contains(string(data), "name: spec") {
		t.Fatalf("managed library spec skill not seeded: %v", err)
	}
	home, _ := os.UserHomeDir()
	data, err = os.ReadFile(filepath.Join(home, ".claude", "skills", "spec", "SKILL.md"))
	if err != nil || !strings.Contains(string(data), "name: spec") {
		t.Fatalf("global spec skill not installed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(st.Root, ".devin", "skills", "spec-ready")); !os.IsNotExist(err) {
		t.Fatal("global spec-ready skill must not install into repo targets")
	}
	readyHook := filepath.Join(home, ".claude", "skills", "spec-ready", "pre-invoke.py")
	data, err = os.ReadFile(readyHook)
	if err != nil || !strings.Contains(string(data), "spec-ready gate failed") {
		t.Fatalf("global spec-ready hook not installed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(st.Root, ".devin", "skills", "patterns")); !os.IsNotExist(err) {
		t.Fatal("global patterns skill must not install into repo targets")
	}
	data, err = os.ReadFile(filepath.Join(home, ".claude", "skills", "patterns", "SKILL.md"))
	if err != nil || !strings.Contains(string(data), "name: patterns") {
		t.Fatalf("global patterns skill not installed: %v", err)
	}
	for _, typ := range []string{"project", "feature", "adr"} {
		if err := cmdNew(io.Discard, io.Discard, typ, "My "+typ); err != nil {
			t.Fatal(err)
		}
	}
	specs := st.Specs()
	if len(specs) != 3 {
		t.Fatalf("want 3 specs, got %d", len(specs))
	}
	if specs[1].ID() != "FEAT-001" || specs[0].ID() != "ADR-001" {
		t.Fatalf("bad ids: %v", specs)
	}
	if err := cmdNew(io.Discard, io.Discard, "bogus", "x"); err == nil {
		t.Fatal("expected error for bad type")
	}
}

func TestSkill(t *testing.T) {
	st := setupRepo(t)
	home, _ := os.UserHomeDir()
	globalSkill := filepath.Join(home, ".claude", "skills", "spec")
	repoSkill := filepath.Join(st.Root, ".devin", "skills", "spec")

	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, nil); err != nil {
		t.Fatalf("fresh init should be current: %v", err)
	}
	specLine := ""
	for _, l := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "spec ") {
			specLine = l
		}
	}
	if !strings.Contains(specLine, "library(global)") || !strings.Contains(specLine, "current") {
		t.Fatalf("want current global library spec skill, got:\n%s", out.String())
	}

	// A missing user-level install fails the repo-facing check; repo targets
	// are irrelevant because the managed skill is global.
	os.RemoveAll(globalSkill)
	out.Reset()
	err := cmdSkill(&out, io.Discard, []string{"check"})
	if err == nil || !strings.Contains(err.Error(), "not current") {
		t.Fatalf("expected non-zero check, got %v", err)
	}
	if !strings.Contains(out.String(), "missing") {
		t.Fatalf("want missing global install, got:\n%s", out.String())
	}

	// Repo sync must not recreate repo-local copies or repair the global install.
	if err := cmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(repoSkill); !os.IsNotExist(err) {
		t.Fatal("repo sync recreated a repo-local spec skill")
	}
	if _, err := os.Lstat(globalSkill); !os.IsNotExist(err) {
		t.Fatal("repo sync unexpectedly repaired the global install")
	}

	// Global sync repairs the user-level install from the physical library source.
	if err := cmdSkillGlobal(io.Discard, io.Discard, "sync", "", false, true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(globalSkill, "SKILL.md"))
	if err != nil || string(data) != specSkillPayload() {
		t.Fatalf("global spec skill not refreshed: %v", err)
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"check"}); err != nil {
		t.Fatalf("post-sync check should pass: %v", err)
	}
}

func TestValidateCatchesMissingSection(t *testing.T) {
	setupRepo(t)
	if err := cmdNew(io.Discard, io.Discard, "feature", "broken"); err != nil {
		t.Fatal(err)
	}
	st, _ := mustStore()
	s := st.Get("FEAT-001")
	if err := os.WriteFile(s.Path, []byte("---\nid: FEAT-001\ntype: feature\n---\n# x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cmdValidate(io.Discard, io.Discard); err == nil {
		t.Fatal("expected validation failure")
	}
}

func TestValidateOK(t *testing.T) {
	setupRepo(t)
	cmdNew(io.Discard, io.Discard, "project", "p")
	cmdNew(io.Discard, io.Discard, "feature", "f")
	if err := cmdValidate(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestSearchAndTrace(t *testing.T) {
	st := setupRepo(t)
	body := "# p\n\n## Overview\n\nx\n\n## Requirements\n\n- REQ-001: login support\n"
	if _, err := st.Create("project", "p", body, nil); err != nil {
		t.Fatal(err)
	}
	if err := cmdSearch(io.Discard, io.Discard, "login support"); err != nil {
		t.Fatal(err)
	}
	if err := cmdDraftFeature(io.Discard, io.Discard, "add login page"); err != nil {
		t.Fatal(err)
	}
	feat := st.Get("FEAT-001")
	if feat == nil || !strings.Contains(feat.Body, "REQ-001") {
		t.Fatalf("draft should link REQ-001: %+v", feat)
	}
	if err := cmdTrace(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestImportAndExport(t *testing.T) {
	st := setupRepo(t)
	src := filepath.Join(st.Root, "notes.md")
	os.WriteFile(src, []byte("# Notes\n\nhello\n"), 0o644)
	if err := cmdImport(io.Discard, io.Discard, []string{src}); err != nil {
		t.Fatal(err)
	}
	if st.Get("DOC-001") == nil {
		t.Fatal("import failed")
	}
	out := filepath.Join(st.Root, "meta.json")
	if err := cmdExport(io.Discard, io.Discard, out); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(out)
	if !strings.Contains(string(data), "DOC-001") {
		t.Fatal("export missing spec")
	}
}

func TestImportPreservesFrontmatterKeys(t *testing.T) {
	st := setupRepo(t)
	src := filepath.Join(st.Root, "guide.md")
	os.WriteFile(src, []byte("---\ntitle: Style Guide\nstatus: proposed\ndepends_on: [PROJ-001]\nauthor: jane\n---\n# Guide\n\nbody\n"), 0o644)
	if err := cmdImport(io.Discard, io.Discard, []string{src}); err != nil {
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
	if err := cmdImport(io.Discard, io.Discard, []string{src2}); err != nil {
		t.Fatal(err)
	}
	if s := st.Get("DOC-002"); s == nil || s.Status() != "accepted" {
		t.Fatalf("import without status should default to accepted: %+v", s)
	}
}

func TestBootstrapAndRoadmapAndGraph(t *testing.T) {
	st := setupRepo(t)
	os.WriteFile(filepath.Join(st.Root, "go.mod"), []byte("module x\n"), 0o644)
	if err := cmdBootstrap(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if st.Get("PROJ-001") == nil {
		t.Fatal("bootstrap created no project spec")
	}
	if err := cmdRoadmap(io.Discard, io.Discard, filepath.Join(st.Root, "ROADMAP.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(st.Root, "ROADMAP.md")); err != nil {
		t.Fatal(err)
	}
	if err := cmdGraph(io.Discard, io.Discard, false); err != nil {
		t.Fatal(err)
	}
	if err := cmdGraph(io.Discard, io.Discard, true); err != nil {
		t.Fatal(err)
	}
	if err := cmdAnalyze(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestBootstrapSkipsGeneratedDirs(t *testing.T) {
	st := setupRepo(t)
	os.MkdirAll(filepath.Join(st.Root, "node_modules", "dep"), 0o755)
	os.WriteFile(filepath.Join(st.Root, "node_modules", "dep", "package.json"), []byte("{}"), 0o644)
	os.MkdirAll(filepath.Join(st.Root, "docs"), 0o755)
	os.WriteFile(filepath.Join(st.Root, "docs", "guide.md"), []byte("# Guide\n"), 0o644)
	os.WriteFile(filepath.Join(st.Root, "package.json"), []byte("{}"), 0o644)
	if err := cmdBootstrap(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	s := st.Get("PROJ-001")
	if s == nil {
		t.Fatal("bootstrap created no project spec")
	}
	if s.Status() != "implemented" {
		t.Fatalf("bootstrapped spec should be implemented, got %q", s.Status())
	}
	if strings.Contains(s.Body, "node_modules") {
		t.Fatalf("dependency dir leaked into spec:\n%s", s.Body)
	}
	if !strings.Contains(s.Body, "`package.json`") || !strings.Contains(s.Body, "docs/guide.md") {
		t.Fatalf("real files missing from spec:\n%s", s.Body)
	}
}

func TestAgentOversizedPromptFallsBackToStdin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	dir := t.TempDir()
	fake := filepath.Join(dir, "agent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > /dev/null\nprintf 'ok\\n'\n"), 0o755)
	ag := &agent{Name: "fake", Argv: []string{"sh", fake, "{prompt}"}}
	// bigger than one argv entry may legally be (128 KiB) → prompt must go
	// via stdin instead of failing with E2BIG
	out, err := ag.Run(strings.Repeat("x", 200*1024), dir, 30)
	if err != nil || out != "ok\n" {
		t.Fatalf("oversized prompt: out=%q err=%v", out, err)
	}
	// a small prompt still travels in argv; stdin is left empty for the script
	out, err = ag.Run("hello", dir, 30)
	if err != nil || out != "ok\n" {
		t.Fatalf("small prompt: out=%q err=%v", out, err)
	}

	// the same stdin fallback applies under a smaller limit (e.g. Windows'
	// 32767-char command-line cap): shrink maxArgBytes and confirm delivery
	// flips to stdin, then back to argv when the prompt fits again
	probe := filepath.Join(dir, "probe.sh")
	os.WriteFile(probe, []byte("#!/bin/sh\ncat > /dev/null\nif [ -z \"$1\" ]; then printf 'stdin\\n'; else printf 'argv\\n'; fi\n"), 0o755)
	ag = &agent{Name: "probe", Argv: []string{"sh", probe, "{prompt}"}}
	old := agentpkg.MaxArgBytes
	t.Cleanup(func() { agentpkg.MaxArgBytes = old })
	agentpkg.MaxArgBytes = 4
	if out, err = ag.Run("hello", dir, 30); err != nil || out != "stdin\n" {
		t.Fatalf("over-limit prompt: out=%q err=%v", out, err)
	}
	agentpkg.MaxArgBytes = 1024
	if out, err = ag.Run("hello", dir, 30); err != nil || out != "argv\n" {
		t.Fatalf("under-limit prompt: out=%q err=%v", out, err)
	}

	// {prompt-file} delivers via a temp file — the channel used by CLIs
	// that can't read a prompt from stdin (e.g. devin --print)
	ag = &agent{Name: "cat", Argv: []string{"cat", "{prompt-file}"}}
	if out, err = ag.Run("file-prompt", dir, 30); err != nil || out != "file-prompt" {
		t.Fatalf("prompt-file delivery: out=%q err=%v", out, err)
	}
}

// stdin can't carry the prompt for devin/aider/vibe — their adapters must
// keep a {prompt-file} channel; gemini must keep the flag fused to {prompt}
// so an oversized prompt degrades to stdin instead of a dangling -p.
func TestAdapterPromptChannels(t *testing.T) {
	for _, name := range []string{"devin", "aider", "vibe"} {
		found := false
		for _, arg := range knownAdapters[name] {
			found = found || strings.Contains(arg, "{prompt-file}")
		}
		if !found {
			t.Fatalf("adapter %s lost its {prompt-file} channel", name)
		}
	}
	if got := knownAdapters["gemini"]; len(got) != 2 || !strings.Contains(got[1], "={prompt}") {
		t.Fatalf("gemini prompt must stay fused to its flag: %v", got)
	}
}

// Freehand's documented headless stdin mode is `-p -`. Keeping no prompt
// placeholder in the adapter makes spec deliver every prompt on stdin.
func TestFreehandAdapterUsesHeadlessStdin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake freehand")
	}
	argv := knownAdapters["freehand"]
	if len(argv) != 3 || argv[0] != "freehand" || argv[1] != "-p" || argv[2] != "-" {
		t.Fatalf("freehand adapter argv = %v", argv)
	}
	for _, arg := range argv {
		if strings.Contains(arg, "{prompt}") || strings.Contains(arg, "{prompt-file}") {
			t.Fatalf("freehand adapter must use stdin, not prompt substitution: %v", argv)
		}
	}
	if _, err := resolveAgent(Config{Agent: "nosuchagent"}); err == nil || !strings.Contains(err.Error(), "freehand") {
		t.Fatalf("unknown-agent error should name freehand: %v", err)
	}

	bin := t.TempDir()
	fake := filepath.Join(bin, "freehand")
	script := "#!/bin/sh\n[ \"$1\" = -p ] && [ \"$2\" = - ] || exit 2\ncat\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	ag, err := resolveAgent(Config{Agent: "freehand"})
	if err != nil || ag == nil {
		t.Fatalf("resolve freehand: %v", err)
	}
	out, err := ag.Run("prompt on stdin", t.TempDir(), 10)
	if err != nil || out != "prompt on stdin" {
		t.Fatalf("freehand stdin delivery: out=%q err=%v", out, err)
	}
}

func TestFreehandAdapterDocumentedInConfigAndHelp(t *testing.T) {
	for name, text := range map[string]string{
		"usage":           usage,
		"global template": globalConfigTemplate,
		"repo template":   repoConfigTemplate,
	} {
		if !strings.Contains(text, "freehand") {
			t.Fatalf("%s does not document freehand", name)
		}
	}
	found := false
	for _, k := range configKeys {
		if k.Name == "agent" {
			found = strings.Contains(k.Doc, "freehand")
		}
	}
	if !found {
		t.Fatal("agent config key does not document freehand")
	}
}

func TestList(t *testing.T) {
	st := setupRepo(t)
	if _, err := st.Create("feature", "Alpha", "# Alpha\n", nil); err != nil {
		t.Fatal(err)
	}
	arch, err := st.Create("adr", "Old decision", "# Old\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	arch.Meta["status"] = []string{"deprecated"}
	if _, err := st.Archive(arch); err != nil {
		t.Fatal(err)
	}
	newIdea(t, st, "loose thought", nil)
	var buf bytes.Buffer
	if err := cmdList(&buf, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "FEAT-001") || !strings.Contains(out, "Alpha") ||
		!strings.Contains(out, "specs/features/FEAT-001-alpha.md") {
		t.Fatalf("listing missing spec or path:\n%s", out)
	}
	if strings.Contains(out, "IDEA-") {
		t.Fatalf("ideas listed by spec ls (they belong to spec inbox):\n%s", out)
	}
	if strings.Contains(out, "ADR-001") {
		t.Fatalf("archived spec listed by default:\n%s", out)
	}
	buf.Reset()
	if err := cmdList(&buf, io.Discard, []string{"--all"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "ADR-001") || !strings.Contains(buf.String(), "(archived)") {
		t.Fatalf("--all did not list archived spec:\n%s", buf.String())
	}
	if strings.Contains(buf.String(), "IDEA-") {
		t.Fatalf("ideas listed by spec ls --all:\n%s", buf.String())
	}
	buf.Reset()
	if err := cmdList(&buf, io.Discard, []string{"--paths"}); err != nil {
		t.Fatal(err)
	}
	got := strings.TrimSpace(buf.String())
	if got != "specs/features/FEAT-001-alpha.md" {
		t.Fatalf("--paths output: %q", got)
	}
}

func TestConfigParsing(t *testing.T) {
	st := setupRepo(t)
	cfg := loadConfig(st.Root)
	if cfg.Agent != "none" || cfg.AgentTimeout != 3600 {
		t.Fatalf("defaults: %+v", cfg)
	}
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"),
		[]byte("agent: none\nagent_timeout: 42\npre_apply_skills: [one, two]\npre_accept_skills: [three]\n"), 0o644)
	cfg = loadConfig(st.Root)
	if cfg.Agent != "none" || cfg.AgentTimeout != 42 {
		t.Fatalf("parsed: %+v", cfg)
	}
	if len(cfg.PreApplySkills) != 2 || cfg.PreApplySkills[0] != "one" || cfg.PreApplySkills[1] != "two" {
		t.Fatalf("pre_apply_skills not parsed: %+v", cfg)
	}
	if len(cfg.PreAcceptSkills) != 1 || cfg.PreAcceptSkills[0] != "three" {
		t.Fatalf("pre_accept_skills not parsed: %+v", cfg)
	}
}

func TestBodyFromAgentOutput(t *testing.T) {
	withFM := "---\nid: X\n---\n\n# T\n\nbody\n"
	if got := bodyFromAgentOutput(withFM); !strings.Contains(got, "# T") || strings.Contains(got, "---") {
		t.Fatalf("frontmatter not stripped: %q", got)
	}
	fenced := "```markdown\n# T\n\nbody\n```\n"
	if got := bodyFromAgentOutput(fenced); strings.Contains(got, "```") {
		t.Fatalf("fence not stripped: %q", got)
	}
	prose := "I'll explore the repository first.\n\nLet me check.\n\n# Real Spec\n\nbody\n"
	if got := bodyFromAgentOutput(prose); strings.HasPrefix(got, "I'll") || !strings.HasPrefix(got, "# Real Spec") {
		t.Fatalf("preamble not stripped: %q", got)
	}
	glued := "I'll explore the repository first.# Real Spec\n\nbody\n"
	if got := bodyFromAgentOutput(glued); !strings.HasPrefix(got, "# Real Spec") {
		t.Fatalf("glued preamble not stripped: %q", got)
	}
}

func TestSkillDocFromAgentOutput(t *testing.T) {
	doc := "---\nname: tidy\ndescription: tidies\n---\n\n# Tidy\n\nbody\n"
	if got := skillDocFromAgentOutput(doc); got != strings.TrimSpace(doc) {
		t.Fatalf("clean doc changed: %q", got)
	}
	wrapped := "Here's the improved skill:\n```markdown\n" + doc + "```\n"
	if got := skillDocFromAgentOutput(wrapped); got != strings.TrimSpace(doc) {
		t.Fatalf("narration/fence not stripped: %q", got)
	}
	// a doc ending in its own fenced block keeps it — the fences balance
	endsFenced := "---\nname: x\ndescription: d\n---\n\n# X\n\n```sh\nspec check\n```\n"
	if got := skillDocFromAgentOutput(endsFenced); got != strings.TrimSpace(endsFenced) {
		t.Fatalf("trailing code block eaten: %q", got)
	}
}

func TestAgentDraftAndRefine(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := setupRepo(t)
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > /dev/null\nprintf '# Agent Spec\\n\\n## Summary\\n\\nAI content.\\n\\n## Design\\n\\nD.\\n\\n## Acceptance Criteria\\n\\n- [ ] x\\n'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+"\n"), 0o644)
	if ag, err := resolveAgent(loadConfig(st.Root)); err != nil || ag == nil {
		t.Fatalf("agent_cmd not resolved: %v", err)
	}
	if err := cmdDraftFeature(io.Discard, io.Discard, "agent feature"); err != nil {
		t.Fatal(err)
	}
	feat := st.Get("FEAT-001")
	if feat == nil || !strings.Contains(feat.Body, "AI content") {
		t.Fatalf("agent body not used: %+v", feat)
	}
	if err := cmdRefine(io.Discard, io.Discard, "FEAT-001"); err != nil {
		t.Fatal(err)
	}
	if st.Get("FEAT-001").Meta["id"][0] != "FEAT-001" {
		t.Fatal("refine clobbered frontmatter")
	}
}

func TestStatusGroupsFinished(t *testing.T) {
	st := setupRepo(t)
	body := "# x\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n"
	st.Create("feature", "a", body, map[string][]string{"status": {"implemented"}})
	st.Create("feature", "b", body, map[string][]string{"status": {"accepted"}})
	st.Create("feature", "c", body, map[string][]string{"status": {"deprecated"}})
	var buf bytes.Buffer
	if err := cmdStatus(&buf, io.Discard); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	// implemented is live (ADR-003): listed with active work, before "finished"
	acc, impl, fin, dep := strings.Index(out, "accepted"), strings.Index(out, "implemented"), strings.Index(out, "finished:"), strings.Index(out, "deprecated")
	if acc < 0 || impl < 0 || fin < 0 || dep < 0 || !(acc < fin && impl < fin && fin < dep) {
		t.Fatalf("accepted and implemented should precede the finished group (deprecated):\n%s", out)
	}
}

// FEAT-035: ps = the in-flight queue alone; status stays the dashboard.
func TestStatusPs(t *testing.T) {
	st := setupRepo(t)
	body := "# x\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n"
	st.Create("feature", "active", body, map[string][]string{"status": {"accepted"}})
	st.Create("feature", "shipped", body, map[string][]string{"status": {"implemented"}})
	// records settle at accepted — only pending ones are in flight
	adr := "# x\n\n## Context\n\nc\n\n## Decision\n\nd\n\n## Consequences\n\nq\n"
	st.Create("adr", "settled-decision", adr, map[string][]string{"status": {"accepted"}})
	st.Create("adr", "pending-decision", adr, map[string][]string{"status": {"proposed"}})
	st.Create("imported", "imported-doc", body, map[string][]string{"status": {"accepted"}})
	var buf bytes.Buffer
	if code := run([]string{"ps"}, &buf, io.Discard); code != 0 {
		t.Fatalf("spec ps: exit %d", code)
	}
	out := buf.String()
	if strings.Contains(out, "Specs:") || !strings.Contains(out, "In flight:") {
		t.Fatalf("ps should print the queue, not the dashboard:\n%s", out)
	}
	if !strings.Contains(out, "active") || strings.Contains(out, "shipped") {
		t.Fatalf("in-flight should list accepted, not implemented:\n%s", out)
	}
	if !strings.Contains(out, "pending-decision") {
		t.Fatalf("a proposed ADR is still in flight:\n%s", out)
	}
	if strings.Contains(out, "settled-decision") || strings.Contains(out, "imported-doc") {
		t.Fatalf("accepted records are settled, not in flight:\n%s", out)
	}
	// status itself stays queue-free
	buf.Reset()
	if code := run([]string{"status"}, &buf, io.Discard); code != 0 {
		t.Fatal(code)
	}
	if strings.Contains(buf.String(), "In flight") {
		t.Fatalf("status should not show in-flight:\n%s", buf.String())
	}
	// empty queue
	setupRepo(t)
	buf.Reset()
	if code := run([]string{"ps"}, &buf, io.Discard); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(buf.String(), "In flight: none") {
		t.Fatalf("empty queue should print none:\n%s", buf.String())
	}
}

func TestValidateTypeMismatch(t *testing.T) {
	st := setupRepo(t)
	adr := "# x\n\n## Context\n\nc\n\n## Decision\n\nd\n\n## Consequences\n\nq\n"
	// type adr, but FEAT id in specs/features → both checks fire
	os.MkdirAll(filepath.Join(st.Root, specDir, "features"), 0o755)
	os.WriteFile(filepath.Join(st.Root, specDir, "features", "FEAT-001-x.md"),
		[]byte("---\nid: FEAT-001\ntype: adr\nstatus: draft\n---\n"+adr), 0o644)
	var buf bytes.Buffer
	if err := cmdValidate(&buf, io.Discard); err == nil {
		t.Fatal("expected validation failure")
	}
	out := buf.String()
	if !strings.Contains(out, "doesn't match id prefix") || !strings.Contains(out, "doesn't match directory") {
		t.Fatalf("missing mismatch errors:\n%s", out)
	}
	// correct id but wrong directory → only the directory check fires
	os.Remove(filepath.Join(st.Root, specDir, "features", "FEAT-001-x.md"))
	os.WriteFile(filepath.Join(st.Root, specDir, "features", "ADR-001-x.md"),
		[]byte("---\nid: ADR-001\ntype: adr\nstatus: draft\n---\n"+adr), 0o644)
	buf.Reset()
	cmdValidate(&buf, io.Discard)
	if out := buf.String(); strings.Contains(out, "id prefix") || !strings.Contains(out, "want specs/adr") {
		t.Fatalf("wrong mismatch errors:\n%s", out)
	}
	// nested dir under the right type dir is fine
	os.Remove(filepath.Join(st.Root, specDir, "features", "ADR-001-x.md"))
	os.MkdirAll(filepath.Join(st.Root, specDir, "adr", "infra"), 0o755)
	os.WriteFile(filepath.Join(st.Root, specDir, "adr", "infra", "ADR-001-x.md"),
		[]byte("---\nid: ADR-001\ntype: adr\nstatus: draft\n---\n"+adr), 0o644)
	if err := cmdValidate(io.Discard, io.Discard); err != nil {
		t.Fatalf("nested adr should validate: %v", err)
	}
}

func TestExtractTypeSuggestion(t *testing.T) {
	out := "# Spec\n\nbody\n\nSPEC-TYPE-SUGGESTION: adr: records a decision between two options\n"
	rest, typ, reason := extractTypeSuggestion(out, "feature")
	if typ != "adr" || reason != "records a decision between two options" || strings.Contains(rest, "SPEC-TYPE") {
		t.Fatalf("got %q %q rest=%q", typ, reason, rest)
	}
	// same type, unknown type, or no marker → no suggestion, marker still stripped
	for _, in := range []string{
		"# S\n\nSPEC-TYPE-SUGGESTION: feature: fits\n",
		"# S\n\nSPEC-TYPE-SUGGESTION: bug: nope\n",
		"# S\n\nbody\n",
	} {
		rest, typ, _ := extractTypeSuggestion(in, "feature")
		if typ != "" || strings.Contains(rest, "SPEC-TYPE") {
			t.Fatalf("%q: got %q rest=%q", in, typ, rest)
		}
	}
}

func TestRefineWarnsOnTypeMismatch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := setupRepo(t)
	cmdNew(io.Discard, io.Discard, "feature", "pick a db")
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > /dev/null\nprintf '# Pick a db\\n\\n## Summary\\n\\nS.\\n\\n## Design\\n\\nD.\\n\\n## Acceptance Criteria\\n\\n- [ ] x\\n\\nSPEC-TYPE-SUGGESTION: adr: chooses Postgres over SQLite\\n'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"), []byte("agent_cmd: sh "+fake+"\n"), 0o644)
	var errBuf bytes.Buffer
	if err := cmdRefine(io.Discard, &errBuf, "FEAT-001"); err != nil {
		t.Fatal(err)
	}
	if w := errBuf.String(); !strings.Contains(w, "agent suggests adr") || !strings.Contains(w, "Postgres") {
		t.Fatalf("missing type warning: %q", w)
	}
	s := st.Get("FEAT-001")
	if s.Type() != "feature" || strings.Contains(s.Body, "SPEC-TYPE") {
		t.Fatalf("type changed or marker saved: %s %q", s.Type(), s.Body)
	}
}

func TestGlobalConfigMerge(t *testing.T) {
	st := setupRepo(t)
	// global config sets web_port + agent_cmd; repo overrides agent_cmd only
	gdir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "spec")
	if err := os.MkdirAll(gdir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(gdir, "config.yml"),
		[]byte("web_port: 9999\nagent_cmd: globalcmd {prompt}\n"), 0o644)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"),
		[]byte("agent_cmd: repocmd {prompt}\n"), 0o644)
	cfg := loadConfig(st.Root)
	if cfg.WebPort != 9999 {
		t.Fatalf("global web_port not applied: %+v", cfg)
	}
	if cfg.AgentCmd != "repocmd {prompt}" {
		t.Fatalf("repo should override global agent_cmd: %+v", cfg)
	}
}

func TestConfigInitRegenerate(t *testing.T) {
	st := setupRepo(t)
	cfgPath := filepath.Join(st.Root, configDir, "config.yml")
	// config already exists (from spec init) — plain init must refuse
	if err := cmdConfig(io.Discard, io.Discard, []string{"init", "repo"}); err == nil {
		t.Fatal("expected refusal to overwrite existing config")
	}
	// --force regenerates; new file must document every supported key
	if err := cmdConfig(io.Discard, io.Discard, []string{"init", "repo", "--force"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(cfgPath)
	for _, key := range []string{"agent:", "agent_cmd:", "agent_timeout:",
		"web_host:", "web_port:", "statuses:", "verify:", "pre_apply_skills:", "pre_accept_skills:", "editor:"} {
		if !strings.Contains(string(data), key) {
			t.Fatalf("regenerated config missing key %q", key)
		}
	}
	// user edits survive until --force
	os.WriteFile(cfgPath, []byte("agent_timeout: 42\n"), 0o644)
	if err := cmdConfig(io.Discard, io.Discard, []string{"init", "repo"}); err == nil {
		t.Fatal("expected refusal without --force")
	}
	if cfg := loadConfig(st.Root); cfg.AgentTimeout != 42 {
		t.Fatalf("config clobbered without --force: %+v", cfg)
	}
}

func TestConfigStringShowsAllKeys(t *testing.T) {
	setupRepo(t)
	var buf bytes.Buffer
	if err := cmdConfig(&buf, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"verify:", "pre_apply_skills:", "pre_accept_skills:", "editor:"} {
		if !strings.Contains(buf.String(), key) {
			t.Fatalf("spec config output missing %q: %s", key, buf.String())
		}
	}
}

func TestInlineCommentStripping(t *testing.T) {
	st := setupRepo(t)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"),
		[]byte("agent: devin  # claude | gemini | amp\nweb_port: 8471 # web port\n"), 0o644)
	cfg := loadConfig(st.Root)
	if cfg.Agent != "devin" || cfg.WebPort != 8471 {
		t.Fatalf("inline comments not stripped: %+v", cfg)
	}
	os.WriteFile(factsPath(st.Root), []byte("domain: exemplo.pt # prod domain\n"), 0o644)
	if got := factsMap(loadFacts(st.Root))["domain"]; got != "exemplo.pt" {
		t.Fatalf("fact inline comment: %q", got)
	}
}

func TestMissingAgentErrors(t *testing.T) {
	st := setupRepo(t)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"), []byte("agent: nosuchtool\n"), 0o644)
	if _, err := resolveAgent(loadConfig(st.Root)); err == nil {
		t.Fatal("expected error for unknown agent")
	}
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"), []byte("agent: claude\n"), 0o644)
	if _, err := resolveAgent(loadConfig(st.Root)); err == nil {
		t.Skip("claude is installed; can't test missing binary")
	}
}

func TestRefineBadAgentOutputDumpsToStderr(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := setupRepo(t)
	cmdNew(io.Discard, io.Discard, "feature", "x")
	fake := filepath.Join(st.Root, "badagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > /dev/null\necho 'sorry I cannot help with that'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+"\n"), 0o644)
	var outBuf, errBuf bytes.Buffer
	err := cmdRefine(&outBuf, &errBuf, "FEAT-001")
	if err == nil {
		t.Fatal("expected refine to fail on garbage agent output")
	}
	if !strings.Contains(errBuf.String(), "sorry I cannot help") {
		t.Fatalf("agent output not dumped to stderr: %q", errBuf.String())
	}
	if !strings.Contains(outBuf.String(), "Refining FEAT-001") {
		t.Fatalf("missing start announcement: %q", outBuf.String())
	}
}

func TestRefineInjectsPatternIndex(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := setupRepo(t)
	cmdNew(io.Discard, io.Discard, "feature", "accrual timing")
	writeFile(t, st, ".spec/patterns/README.md", "# Patterns\n\n- [Accrual decoupled](accrual.md) — measurement tables never write behind a consumer flag\n")
	promptPath := filepath.Join(st.Root, "prompt.txt")
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > "+promptPath+"\nprintf '# T\\n\\n## Summary\\n\\nS.\\n\\n## Design\\n\\nD.\\n\\n## Acceptance Criteria\\n\\n- [ ] x\\n'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+"\n"), 0o644)
	if err := cmdRefine(io.Discard, io.Discard, "FEAT-001"); err != nil {
		t.Fatal(err)
	}
	prompt, err := os.ReadFile(promptPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Project pattern index", "accrual.md", "align the spec's requirements and design"} {
		if !strings.Contains(string(prompt), want) {
			t.Fatalf("refine prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestRefineOmitsPatternIndexWhenAbsent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := setupRepo(t)
	cmdNew(io.Discard, io.Discard, "feature", "x")
	promptPath := filepath.Join(st.Root, "prompt.txt")
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > "+promptPath+"\nprintf '# T\\n\\n## Summary\\n\\nS.\\n\\n## Design\\n\\nD.\\n\\n## Acceptance Criteria\\n\\n- [ ] x\\n'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+"\n"), 0o644)
	if err := cmdRefine(io.Discard, io.Discard, "FEAT-001"); err != nil {
		t.Fatal(err)
	}
	prompt, err := os.ReadFile(promptPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(prompt), "pattern index") {
		t.Fatalf("refine prompt mentions patterns with no index file:\n%s", prompt)
	}
}

func TestApplyPromptIncludesVerify(t *testing.T) {
	st := setupRepo(t)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"),
		[]byte("verify: [go test ./..., spec validate]\n"), 0o644)
	s, err := st.Create("feature", "x", "# x\n\n## Summary\n\ns\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	meta := s.Meta
	meta["status"] = []string{"accepted"}
	os.WriteFile(s.Path, []byte(dumpFrontmatter(meta, s.Body)), 0o644)
	var buf bytes.Buffer
	if err := cmdApply(strings.NewReader(""), &buf, io.Discard, nil, applyOpts{Print: true}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "unit tests") || !strings.Contains(out, "go test ./...") {
		t.Fatalf("verify/test instructions missing from apply prompt:\n%s", out)
	}
}

// ADR-003: agents must keep other specs accurate, and archived specs are
// flagged as history in the prompt's spec list.
func TestApplyPromptKeepsSpecsCurrent(t *testing.T) {
	st := setupRepo(t)
	featureWithStatus(t, st, "target", "accepted")
	old := featureWithStatus(t, st, "old", "deprecated")
	if err := cmdArchive(io.Discard, []string{old}); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := cmdApply(strings.NewReader(""), &buf, io.Discard, []string{"FEAT-001"}, applyOpts{Print: true}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"update that spec's text in the same change",
		"Do not change other specs' status",
		"list any other specs you updated",
		old + " (feature, deprecated, archived — history, may be outdated)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("apply prompt missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Do not edit the spec files under specs/") {
		t.Fatal("old no-edit rule still in the prompt")
	}
}

func TestRefineWithoutAgentFails(t *testing.T) {
	st := setupRepo(t)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"), []byte("agent: none\n"), 0o644)
	cmdNew(io.Discard, io.Discard, "feature", "x")
	if err := cmdRefine(io.Discard, io.Discard, "FEAT-001"); err == nil {
		t.Fatal("expected error with agent: none")
	}
}

func TestToUTF8(t *testing.T) {
	// UTF-16LE with BOM
	u16le := append([]byte{0xFF, 0xFE}, []byte("#\x00 \x00t\x00i\x00t\x00l\x00e\x00")...)
	if got := toUTF8(u16le); got != "# title" {
		t.Fatalf("UTF-16LE BOM: %q", got)
	}
	// UTF-16BE with BOM
	u16be := append([]byte{0xFE, 0xFF}, []byte("\x00#\x00 \x00t\x00i\x00t\x00l\x00e\x00")...)
	if got := toUTF8(u16be); got != "# title" {
		t.Fatalf("UTF-16BE BOM: %q", got)
	}
	// UTF-16LE without BOM
	if got := toUTF8([]byte("H\x00i\x00 \x00t\x00h\x00e\x00r\x00e\x00")); got != "Hi there" {
		t.Fatalf("UTF-16LE no BOM: %q", got)
	}
	// UTF-8 passthrough
	if got := toUTF8([]byte("# Título\n")); got != "# Título\n" {
		t.Fatalf("UTF-8 passthrough: %q", got)
	}
}

func TestFacts(t *testing.T) {
	st := setupRepo(t)
	// list on empty file
	var buf bytes.Buffer
	if err := cmdFact(&buf, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "No facts") {
		t.Fatalf("expected empty facts notice, got %q", buf.String())
	}
	// set + get
	if err := cmdFact(io.Discard, io.Discard, []string{"set", "domain", "exemplo.pt"}); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := cmdFact(&buf, io.Discard, []string{"get", "domain"}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(buf.String()) != "exemplo.pt" {
		t.Fatalf("get: %q", buf.String())
	}
	// overwrite preserves file
	if err := cmdFact(io.Discard, io.Discard, []string{"set", "domain", "novo.pt"}); err != nil {
		t.Fatal(err)
	}
	if v := factsMap(loadFacts(st.Root))["domain"]; v != "novo.pt" {
		t.Fatalf("set overwrite: %q", v)
	}
	// substitution at create time
	if _, err := st.Create("feature", "sub test", "# t\n\n## Summary\n\nDomain: {fact:domain}\n", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(st.Get("FEAT-001").Body, "Domain: novo.pt") {
		t.Fatalf("substitution failed: %q", st.Get("FEAT-001").Body)
	}
	// check: undefined reference fails
	st.Create("feature", "bad ref", "# t\n\n## Summary\n\n{fact:missing}\n", nil)
	buf.Reset()
	if err := cmdCheck(&buf, io.Discard); err == nil {
		t.Fatal("check should fail on undefined fact reference")
	}
	if !strings.Contains(buf.String(), "{fact:missing}") {
		t.Fatalf("check output: %q", buf.String())
	}
	// unset
	if err := cmdFact(io.Discard, io.Discard, []string{"unset", "domain"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := factsMap(loadFacts(st.Root))["domain"]; ok {
		t.Fatal("unset failed")
	}
	if err := cmdFact(io.Discard, io.Discard, []string{"unset", "domain"}); err == nil {
		t.Fatal("unset of missing key should error")
	}
}

func TestSlugify(t *testing.T) {
	if got := slugify("Hello, World! 2"); got != "hello-world-2" {
		t.Fatal(got)
	}
	if got := slugify("!!!"); got != "untitled" {
		t.Fatal(got)
	}
}

// FEAT-040: spec accept is the proposed/draft → accepted approval step.
func TestSpecAccept(t *testing.T) {
	st := setupRepo(t)
	body := "# x\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n"
	mk := func(title, status string) string {
		s, err := st.Create("feature", title, body, map[string][]string{"status": {status}})
		if err != nil {
			t.Fatal(err)
		}
		return s.ID()
	}
	draft, proposed, done := mk("a-draft", "draft"), mk("a-proposed", "proposed"), mk("a-done", "implemented")
	idea, _ := st.Create("idea", "an-idea", "# x\n", nil)

	var out bytes.Buffer
	if err := cmdAccept(&out, io.Discard, []string{draft, proposed}); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	for _, id := range []string{draft, proposed} {
		if got := st.Get(id).Status(); got != "accepted" {
			t.Fatalf("%s not accepted: %s", id, got)
		}
	}

	// per-id refusals → non-zero, others still processed
	out.Reset()
	if err := cmdAccept(&out, io.Discard, []string{"FEAT-999", done, idea.ID()}); err == nil {
		t.Fatalf("want failure on refused ids:\n%s", out.String())
	}
	s := out.String()
	for _, want := range []string{"no such spec", "can't accept a finished", "an idea"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing refusal %q:\n%s", want, s)
		}
	}

	// already accepted → note, not failure
	out.Reset()
	if err := cmdAccept(&out, io.Discard, []string{draft}); err != nil || !strings.Contains(out.String(), "already accepted") {
		t.Fatalf("already-accepted should be a no-op note: %v\n%s", err, out.String())
	}
}

func TestStructuredConfigSetWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := setStructuredAgentConfigValue(path, "agents.implementation.model", "gpt-6.2-sol"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	want := "agents:\n  implementation:\n    model: gpt-6.2-sol\n"
	if string(got) != want {
		t.Fatalf("new block:\n%s", got)
	}

	original := `# head
agents:
  design:
    # keep me
    effort: medium # trailing
  implementation:
    timeout: 30
web_port: 8080
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := setStructuredAgentConfigValue(path, "agents.design.effort", "high"); err != nil {
		t.Fatal(err)
	}
	if err := setStructuredAgentConfigValue(path, "agents.implementation.model", "gpt-6.2-sol"); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path)
	text := string(got)
	for _, part := range []string{"# head", "# keep me", "effort: high # trailing", "timeout: 30", "model: gpt-6.2-sol", "web_port: 8080"} {
		if !strings.Contains(text, part) {
			t.Fatalf("missing %q:\n%s", part, text)
		}
	}
	if strings.Contains(text, "effort: medium") {
		t.Fatalf("old value remained:\n%s", text)
	}
	if err := setStructuredAgentConfigValue(path, "agents.design.effort", "not valid"); err == nil {
		t.Fatal("whitespace value accepted")
	}
	if err := setStructuredAgentConfigValue(path, "agents.design.cmd", "x"); err == nil {
		t.Fatal("unsupported field accepted")
	}
	if err := setStructuredAgentConfigValue(path, "agents.design.effort", "null"); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path)
	if !strings.Contains(string(got), "effort: null") {
		t.Fatalf("null reset not written:\n%s", got)
	}
	malformed := "agents:\n  audit:\n    model: bad\n"
	if err := os.WriteFile(path, []byte(malformed), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := setStructuredAgentConfigValue(path, "agents.design.model", "gpt"); err == nil {
		t.Fatal("malformed structured config accepted")
	}
	got, _ = os.ReadFile(path)
	if string(got) != malformed {
		t.Fatalf("malformed file modified:\n%s", got)
	}
}

func TestCmdConfigSetTargets(t *testing.T) {
	st := setupRepo(t)
	var out bytes.Buffer
	if err := cmdConfig(&out, io.Discard, []string{"set", "agents.design.model", "gpt-6.1-terra"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(st.Root, configDir, "config.yml"))
	if !strings.Contains(string(data), "model: gpt-6.1-terra") {
		t.Fatalf("repo target not written:\n%s", data)
	}
	if err := cmdConfig(&out, io.Discard, []string{"set", "agents.base.effort", "low", "global"}); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(globalConfigPath())
	if !strings.Contains(string(data), "effort: low") {
		t.Fatalf("global target not written:\n%s", data)
	}
}

func TestCheckWarnsForUnknownFreehandModel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake freehand")
	}
	bin := quietPATH(t)
	writeFakeFreehandModels(t, bin)
	st := setupRepo(t)
	writeFile(t, st, ".spec/config.yml", `agent: freehand
agents:
  implementation:
    model: typo-model
`)
	var out bytes.Buffer
	if err := cmdCheckScoped(&out, io.Discard, checkRepo); err != nil {
		t.Fatalf("unknown catalog model should warn, not fail: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "agents.implementation.model") || !strings.Contains(out.String(), "typo-model") {
		t.Fatalf("missing catalog warning:\n%s", out.String())
	}
}

func TestCheckDoesNotValidateClaudeModels(t *testing.T) {
	writeFakeClaude(t, `printf '%s\n' "$*" >> "$CLAUDE_CALLS"
exit 42
`)
	st := setupRepo(t)
	calls := filepath.Join(t.TempDir(), "calls")
	t.Setenv("CLAUDE_CALLS", calls)
	writeFile(t, st, ".spec/config.yml", `agent: claude
agents:
  implementation:
    model: typo-model
`)
	var out, errs bytes.Buffer
	if err := cmdCheckScoped(&out, &errs, checkRepo); err != nil {
		t.Fatalf("check must accept an opaque Claude model: %v\n%s\n%s", err, &out, &errs)
	}
	if text := out.String(); strings.Contains(text, "model catalog") || strings.Contains(text, "typo-model") || errs.Len() != 0 {
		t.Fatalf("check must be silent about Claude models:\n%s\n%s", text, &errs)
	}
	if data, err := os.ReadFile(calls); !os.IsNotExist(err) {
		t.Fatalf("check must not run Claude: calls = %q, err = %v", data, err)
	}
}
