package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// writeLibrarySkill creates a library skill at ~/.config/spec/skills/<name>/.
func writeLibrarySkill(t *testing.T, name string, files map[string]string) {
	t.Helper()
	dir := librarySkillDir(name)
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

func writeRepoSkill(t *testing.T, st Store, name string, files map[string]string) {
	t.Helper()
	dir := repoSkillDir(st.Root, name)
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

// materializeInstall replaces a linked install at dst with a real copy of
// its contents, so a test can diverge it from the source.
func materializeInstall(t *testing.T, dst string) {
	t.Helper()
	real, err := filepath.EvalSymlinks(dst)
	if err != nil {
		t.Fatalf("%s is not a link: %v", dst, err)
	}
	files, err := skillFiles(real)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dst); err != nil {
		t.Fatal(err)
	}
	if err := writeSkillFiles(dst, files); err != nil {
		t.Fatal(err)
	}
}

func simpleSkill(name, body string) map[string]string {
	return map[string]string{"SKILL.md": "---\nname: " + name + "\ndescription: test\n---\n\n" + body}
}

func TestSkillUseUnuse(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "review", simpleSkill("review", "Review carefully."))

	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"use", "review"}); err != nil {
		t.Fatal(err)
	}
	cfg := loadConfig(st.Root)
	if !contains(cfg.Skills, "review") {
		t.Fatal("skills: not written to config")
	}
	for _, target := range []string{".devin/skills", ".claude/skills"} {
		data, err := os.ReadFile(filepath.Join(st.Root, target, "review", "SKILL.md"))
		if err != nil || !strings.Contains(string(data), "Review carefully") {
			t.Fatalf("not installed at %s: %v", target, err)
		}
	}

	out.Reset()
	if err := cmdSkill(&out, io.Discard, []string{"unuse", "review"}); err != nil {
		t.Fatal(err)
	}
	cfg = loadConfig(st.Root)
	if contains(cfg.Skills, "review") {
		t.Fatal("skills: entry not removed")
	}
	for _, target := range []string{".devin/skills", ".claude/skills"} {
		if isDir(filepath.Join(st.Root, target, "review")) {
			t.Fatalf("installed copy left at %s", target)
		}
	}
}

func TestSkillUnuseProtectsModified(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "review", simpleSkill("review", "Review carefully."))
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "review"}); err != nil {
		t.Fatal(err)
	}
	materializeInstall(t, filepath.Join(st.Root, ".devin", "skills", "review"))
	installed := filepath.Join(st.Root, ".devin", "skills", "review", "SKILL.md")
	os.WriteFile(installed, []byte("local tweaks"), 0o644)

	if err := cmdSkill(io.Discard, io.Discard, []string{"unuse", "review"}); err == nil {
		t.Fatal("unuse should refuse to delete a modified copy")
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"unuse", "review", "--force"}); err != nil {
		t.Fatalf("unuse --force: %v", err)
	}
}

func TestSkillLocalShadowsLibrary(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "review", simpleSkill("review", "shared"))
	writeRepoSkill(t, st, "review", simpleSkill("review", "repo variant"))

	src := resolveSkill(st, loadConfig(st.Root), "review")
	if src.Kind != "repo" {
		t.Fatalf("repo copy should shadow, got %q", src.Kind)
	}
	var out, errs bytes.Buffer
	if err := cmdSkill(&out, &errs, []string{"use", "review"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errs.String(), "takes precedence") {
		t.Fatalf("want shadow warning on stderr, got %q", errs.String())
	}
	out.Reset()
	if err := cmdSkill(&out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "shadowed") {
		t.Fatalf("want shadowed state, got:\n%s", out.String())
	}
	// installed copies track the repo copy, not the library
	data, _ := os.ReadFile(filepath.Join(st.Root, ".devin", "skills", "review", "SKILL.md"))
	if !strings.Contains(string(data), "repo variant") {
		t.Fatal("installed copy should come from .spec/skills, not library")
	}
}

func TestSkillAdopt(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "review", simpleSkill("review", "shared"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "review"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"adopt", "review"}); err != nil {
		t.Fatal(err)
	}
	cfg := loadConfig(st.Root)
	if contains(cfg.Skills, "review") {
		t.Fatal("skills: entry should be dropped by adopt")
	}
	data, err := os.ReadFile(repoSkillDir(st.Root, "review") + "/SKILL.md")
	if err != nil || !strings.Contains(string(data), "shared") {
		t.Fatalf("adopt did not copy content: %v", err)
	}
	src := resolveSkill(st, cfg, "review")
	if src.Kind != "repo" {
		t.Fatalf("adopted skill should resolve repo, got %q", src.Kind)
	}
}

func TestSkillAdoptPreservesEdits(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "review", simpleSkill("review", "shared"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "review"}); err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(st.Root, ".devin", "skills", "review", "SKILL.md")
	os.WriteFile(installed, []byte("my edits"), 0o644)
	if err := cmdSkill(io.Discard, io.Discard, []string{"adopt", "review"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(repoSkillDir(st.Root, "review") + "/SKILL.md")
	if string(data) != "my edits" {
		t.Fatalf("adopt should preserve installed edits, got %q", data)
	}
}

func TestSkillPush(t *testing.T) {
	st := setupRepo(t)
	writeRepoSkill(t, st, "review", simpleSkill("review", "v1"))

	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"push", "review"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(librarySkillDir("review") + "/SKILL.md")
	if err != nil || !strings.Contains(string(data), "v1") {
		t.Fatal("push did not create library entry")
	}

	// identical: no-op
	out.Reset()
	if err := cmdSkill(&out, io.Discard, []string{"push", "review"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "in sync") {
		t.Fatalf("want in-sync, got %q", out.String())
	}

	// diverged library copy needs --force
	writeLibrarySkill(t, "review", simpleSkill("review", "other"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"push", "review"}); err == nil {
		t.Fatal("push should refuse to overwrite a differing library copy")
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"push", "review", "--force"}); err != nil {
		t.Fatalf("push --force: %v", err)
	}
	data, _ = os.ReadFile(librarySkillDir("review") + "/SKILL.md")
	if !strings.Contains(string(data), "v1") {
		t.Fatal("push --force did not overwrite")
	}
}

func TestSkillPushManagedRefused(t *testing.T) {
	setupRepo(t)
	writeLibrarySkill(t, "review", simpleSkill("review", "shared"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "review"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"push", "review"}); err == nil {
		t.Fatal("push of a managed skill should fail (adopt first)")
	}
}

func TestSkillSyncClobberProtection(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "review", simpleSkill("review", "v1"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "review"}); err != nil {
		t.Fatal(err)
	}
	materializeInstall(t, filepath.Join(st.Root, ".devin", "skills", "review"))
	installed := filepath.Join(st.Root, ".devin", "skills", "review", "SKILL.md")
	os.WriteFile(installed, []byte("hand edit"), 0o644)

	var out bytes.Buffer
	err := cmdSkill(&out, io.Discard, []string{"sync"})
	if err == nil {
		t.Fatal("sync should refuse to clobber a modified copy")
	}
	if !strings.Contains(out.String(), "inspect: spec skill diff review; overwrite: spec sync --force") {
		t.Fatalf("stale sync output should point at diff inspection before force:\n%s", out.String())
	}
	if data, _ := os.ReadFile(installed); string(data) != "hand edit" {
		t.Fatal("sync overwrote a modified copy")
	}
	out.Reset()
	if err := cmdSkill(&out, io.Discard, []string{"sync", "--force"}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(installed); !strings.Contains(string(data), "v1") {
		t.Fatal("sync --force did not restore source content")
	}
}

func TestSkillOrphaned(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "review", simpleSkill("review", "shared"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "review"}); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(librarySkillDir("review"))

	var out bytes.Buffer
	err := cmdSkill(&out, io.Discard, []string{"check"})
	if err == nil {
		t.Fatal("check should fail on an orphaned skill")
	}
	if !strings.Contains(out.String(), "orphaned") {
		t.Fatalf("want orphaned, got:\n%s", out.String())
	}
	// installed entry (now a dangling link) is reported, never deleted
	if _, err := os.Lstat(filepath.Join(st.Root, ".devin", "skills", "review")); err != nil {
		t.Fatal("orphaned installed copy was deleted")
	}
}

func TestSkillImport(t *testing.T) {
	st := setupRepo(t)
	ext := filepath.Join(st.Root, "ext", "thing")
	os.MkdirAll(ext, 0o755)
	os.WriteFile(filepath.Join(ext, "SKILL.md"), []byte("---\nname: thing\ndescription: x\n---\n\nbody"), 0o644)

	if err := cmdSkill(io.Discard, io.Discard, []string{"import", ext}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(repoSkillDir(st.Root, "thing") + "/SKILL.md"); !strings.Contains(string(data), "body") {
		t.Fatal("import did not copy the skill")
	}
	// imported skill is local and gets installed
	if !isDir(filepath.Join(st.Root, ".devin", "skills", "thing")) {
		t.Fatal("imported skill not installed to targets")
	}
}

func TestSkillTargets(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "review", simpleSkill("review", "shared"))
	if err := setConfigKey(st.Root, "agent", "claude"); err != nil {
		t.Fatal(err)
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "review"}); err != nil {
		t.Fatal(err)
	}
	if !isDir(filepath.Join(st.Root, ".claude", "skills", "review")) {
		t.Fatal("agent: claude should install to .claude/skills")
	}
	if isDir(filepath.Join(st.Root, ".devin", "skills", "review")) {
		t.Fatal("agent: claude should not install to .devin/skills")
	}
}

func TestSkillAvailableListed(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "unused", simpleSkill("unused", "x"))
	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	// bare 'spec skill' shows enabled + local, then points at the vault
	if !strings.Contains(got, "1 more in the library") {
		t.Fatalf("library hint missing:\n%s", got)
	}
	// the listing is self-describing without noise in healthy installs:
	// groups and descriptions, but no install-state legend
	if !strings.Contains(got, "enabled\n") || strings.Contains(got, "install state") || !strings.Contains(got, "Spec-driven") {
		t.Fatalf("missing sections/description, or unwanted legend:\n%s", got)
	}
	// 'spec skill library' is the vault view: entries with enablement
	out.Reset()
	if err := cmdSkillLibraryList(st, loadConfig(st.Root), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "unused") || !strings.Contains(out.String(), "not enabled") || !strings.Contains(out.String(), "test") {
		t.Fatalf("library skill not listed:\n%s", out.String())
	}
}

func TestSkillBuiltinAdopt(t *testing.T) {
	st := setupRepo(t)
	if err := cmdSkill(io.Discard, io.Discard, []string{"adopt", "spec"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(repoSkillDir(st.Root, "spec") + "/SKILL.md")
	if err != nil || string(data) != specSkillPayload() {
		t.Fatal("adopt spec did not fork the built-in skill")
	}
	src := resolveSkill(st, loadConfig(st.Root), "spec")
	if src.Kind != "repo" {
		t.Fatalf("adopted spec skill should resolve repo, got %q", src.Kind)
	}
}

func writeGlobalConfig(t *testing.T, contents string) {
	t.Helper()
	path := globalConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSkillGlobalRepoUnion(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "alpha", simpleSkill("alpha", "A"))
	writeLibrarySkill(t, "beta", simpleSkill("beta", "B"))
	writeGlobalConfig(t, "skills: [alpha]\n")

	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "beta"}); err != nil {
		t.Fatal(err)
	}
	cfg := loadConfig(st.Root)
	if !contains(cfg.Skills, "alpha") || !contains(cfg.Skills, "beta") {
		t.Fatalf("skills: should union global+repo, got %v", cfg.Skills)
	}
	repoSkills := configFileSkills(repoConfigPath(st.Root))
	if len(repoSkills) != 1 || repoSkills[0] != "beta" {
		t.Fatalf("repo skills: should hold only repo additions, got %v", repoSkills)
	}
	// scope separation: the global-baseline skill does NOT install into
	// repo targets — it lives in the user-level dirs; the harness sees
	// it via scope merging
	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "alpha") && !strings.Contains(out.String(), "library(global)") {
		t.Fatalf("alpha should be listed as library(global):\n%s", out.String())
	}
	for _, d := range []string{".devin", ".claude", ".agents"} {
		if isDir(filepath.Join(st.Root, d, "skills", "alpha")) {
			t.Fatalf("global-baseline skill must not install into repo target %s", d)
		}
	}
}

func TestSkillListProvenance(t *testing.T) {
	setupRepo(t)
	writeLibrarySkill(t, "alpha", simpleSkill("alpha", "A"))
	writeLibrarySkill(t, "beta", simpleSkill("beta", "B"))
	writeGlobalConfig(t, "skills: [alpha]\n")
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "beta"}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "alpha") || !strings.Contains(got, "library(global)") {
		t.Fatalf("alpha should be library(global):\n%s", got)
	}
	if !strings.Contains(got, "beta") || !strings.Contains(got, "library(repo)") {
		t.Fatalf("beta should be library(repo):\n%s", got)
	}
}

func TestSkillUseAlreadyGlobal(t *testing.T) {
	setupRepo(t)
	writeLibrarySkill(t, "alpha", simpleSkill("alpha", "A"))
	writeGlobalConfig(t, "skills: [alpha]\n")
	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"use", "alpha"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "global") {
		t.Fatalf("should report already enabled globally, got: %s", out.String())
	}
}

func TestSkillUnuseGlobalRefuses(t *testing.T) {
	setupRepo(t)
	writeGlobalConfig(t, "skills: [alpha]\n")
	err := cmdSkill(io.Discard, io.Discard, []string{"unuse", "alpha"})
	if err == nil || !strings.Contains(err.Error(), "--global") {
		t.Fatalf("unuse of global skill should point at --global, got %v", err)
	}
}

func TestSkillUseUnuseGlobal(t *testing.T) {
	setupRepo(t)
	setHome(t, t.TempDir()) // --global targets live under UserHomeDir
	writeLibrarySkill(t, "alpha", simpleSkill("alpha", "A"))
	writeGlobalConfig(t, "agent: claude\n")

	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"use", "alpha", "--global"}); err != nil {
		t.Fatal(err)
	}
	if !contains(configFileSkills(globalConfigPath()), "alpha") {
		t.Fatal("use --global did not write global skills:")
	}
	home, _ := os.UserHomeDir()
	if !isDir(filepath.Join(home, ".claude", "skills", "alpha")) {
		t.Fatal("use --global did not install to the user-level claude dir")
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"unuse", "alpha", "--global"}); err != nil {
		t.Fatal(err)
	}
	if contains(configFileSkills(globalConfigPath()), "alpha") {
		t.Fatal("unuse --global did not drop the global skills: entry")
	}
	if isDir(filepath.Join(home, ".claude", "skills", "alpha")) {
		t.Fatal("unuse --global did not remove the installed copy")
	}
}

func TestInitGitignoresSkillTargets(t *testing.T) {
	st := setupRepo(t)
	data, err := os.ReadFile(filepath.Join(st.Root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"/.devin/skills/", "/.claude/skills/"} {
		if !strings.Contains(string(data), e) {
			t.Fatalf(".gitignore missing %s:\n%s", e, data)
		}
	}
	// idempotent — init again must not duplicate the entries
	if err := cmdInit(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(filepath.Join(st.Root, ".gitignore"))
	if strings.Count(string(again), "/.devin/skills/") != 1 {
		t.Fatalf("init duplicated gitignore entries:\n%s", again)
	}
}

func TestSkillSyncGitignoresTargets(t *testing.T) {
	st := setupRepo(t)
	// a repo initialized before .gitignore seeding existed
	os.WriteFile(filepath.Join(st.Root, ".gitignore"), []byte("/spec\n"), 0o644)
	if err := cmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(st.Root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"/.devin/skills/", "/.claude/skills/"} {
		if !strings.Contains(string(data), e) {
			t.Fatalf("sync did not gitignore %s:\n%s", e, data)
		}
	}
	if !strings.Contains(string(data), "/spec\n") {
		t.Fatalf("sync clobbered existing .gitignore entries:\n%s", data)
	}
}

func TestSkillImportMovesRepoSource(t *testing.T) {
	st := setupRepo(t)
	dir := filepath.Join(st.Root, ".devin", "skills", "runbook")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("runbook body"), 0o644)

	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"import", "runbook"}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(repoSkillDir(st.Root, "runbook") + "/SKILL.md"); err != nil || string(data) != "runbook body" {
		t.Fatal("source not copied to .spec/skills")
	}
	// sync regenerated the installed copy from .spec/skills
	if data, err := os.ReadFile(filepath.Join(dir, "SKILL.md")); err != nil || string(data) != "runbook body" {
		t.Fatal("installed copy not regenerated by sync")
	}
	if !strings.Contains(out.String(), "Removed source") {
		t.Fatalf("in-repo source should be moved, not left:\n%s", out.String())
	}
}

func TestSkillImportKeepsHomeSource(t *testing.T) {
	st := setupRepo(t)
	home := t.TempDir()
	setHome(t, home)
	dir := filepath.Join(home, ".claude", "skills", "toolkit")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("toolkit body"), 0o644)

	if err := cmdSkill(io.Discard, io.Discard, []string{"import", "toolkit"}); err != nil {
		t.Fatal(err)
	}
	if !isDir(repoSkillDir(st.Root, "toolkit")) {
		t.Fatal("not imported to .spec/skills")
	}
	if !isDir(dir) {
		t.Fatal("home source must not be removed")
	}
}

func TestSkillImportAll(t *testing.T) {
	st := setupRepo(t)
	for _, p := range []string{
		filepath.Join(st.Root, ".devin", "skills", "one", "SKILL.md"),
		filepath.Join(st.Root, ".claude", "skills", "one", "SKILL.md"),
		filepath.Join(st.Root, ".claude", "skills", "two", "SKILL.md"),
	} {
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("body of "+filepath.Base(filepath.Dir(p))), 0o644)
	}
	// a managed name's generated copy is not foreign — must not be imported
	writeLibrarySkill(t, "managed", simpleSkill("managed", "m"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "managed"}); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"import"}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"one", "two"} {
		if !isDir(repoSkillDir(st.Root, n)) {
			t.Fatalf("%s not imported to .spec/skills", n)
		}
	}
	if isDir(repoSkillDir(st.Root, "managed")) {
		t.Fatal("generated copy of a managed skill was wrongly imported")
	}
	if !strings.Contains(out.String(), "one") || !strings.Contains(out.String(), "two") {
		t.Fatalf("expected both imports reported:\n%s", out.String())
	}
}

func TestSkillImportAllDivergingSkipped(t *testing.T) {
	st := setupRepo(t)
	d := filepath.Join(st.Root, ".devin", "skills", "fork")
	c := filepath.Join(st.Root, ".claude", "skills", "fork")
	os.MkdirAll(d, 0o755)
	os.MkdirAll(c, 0o755)
	os.WriteFile(filepath.Join(d, "SKILL.md"), []byte("devin version"), 0o644)
	os.WriteFile(filepath.Join(c, "SKILL.md"), []byte("claude version"), 0o644)

	var errOut bytes.Buffer
	if err := cmdSkill(io.Discard, &errOut, []string{"import"}); err != nil {
		t.Fatal(err)
	}
	if isDir(repoSkillDir(st.Root, "fork")) {
		t.Fatal("diverging copies must not be auto-imported")
	}
	if !strings.Contains(errOut.String(), "differ") {
		t.Fatalf("divergence should be reported:\n%s", errOut.String())
	}
}

func TestSkillImportFindsDevinPlatformUserDir(t *testing.T) {
	st := setupRepo(t)
	home := t.TempDir()
	setHome(t, home)
	xdg := filepath.Join(t.TempDir(), "xdg")
	appdata := filepath.Join(t.TempDir(), "appdata")
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("APPDATA", appdata)
	devinSkills := filepath.Join(xdg, "devin", "skills")
	if runtime.GOOS == "windows" {
		devinSkills = filepath.Join(appdata, "devin", "skills")
	}
	writeSkillAt(t, filepath.Join(devinSkills, "loose"), "loose body")

	if err := cmdSkill(io.Discard, io.Discard, []string{"import", "loose"}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(repoSkillDir(st.Root, "loose"), "SKILL.md")); string(data) != "loose body" {
		t.Fatal("import did not use Devin's platform user skill dir")
	}
}

func TestSkillImportLibraryOutsideRepo(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".xdg"))
	setHome(t, dir)
	old, _ := os.Getwd()
	os.Chdir(dir)
	t.Cleanup(func() { os.Chdir(old) })
	// no .spec here — mustStore would fail; --library must still work
	src := filepath.Join(dir, ".claude", "skills", "loose")
	os.MkdirAll(src, 0o755)
	os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("loose body"), 0o644)

	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"import", "loose", "--library"}); err != nil {
		t.Fatal(err)
	}
	if !isDir(librarySkillDir("loose")) {
		t.Fatal("not imported to the library")
	}
	if !isDir(src) {
		t.Fatal("home source must not be removed")
	}
}

func TestSkillRm(t *testing.T) {
	st := setupRepo(t)
	writeRepoSkill(t, st, "dead", simpleSkill("dead", "gone"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"rm", "dead"}); err != nil {
		t.Fatal(err)
	}
	if isDir(repoSkillDir(st.Root, "dead")) {
		t.Fatal(".spec/skills/dead still exists")
	}
	for _, target := range []string{".devin/skills", ".claude/skills"} {
		if isDir(filepath.Join(st.Root, target, "dead")) {
			t.Fatalf("installed copy left at %s", target)
		}
	}
}

func TestSkillLinkedInstalls(t *testing.T) {
	st := setupRepo(t)

	// repo skill → relative symlink into .spec/skills
	writeRepoSkill(t, st, "local", simpleSkill("local", "local v1"))
	// library skills → absolute symlinks into the library
	writeLibrarySkill(t, "shared", simpleSkill("shared", "shared v1"))
	writeLibrarySkill(t, "temp", simpleSkill("temp", "temp"))
	for _, n := range []string{"shared", "temp"} {
		if err := cmdSkill(io.Discard, io.Discard, []string{"use", n}); err != nil {
			t.Fatal(err)
		}
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}

	repoLink := filepath.Join(st.Root, ".devin", "skills", "local")
	tg, err := os.Readlink(repoLink)
	if err != nil {
		t.Fatalf("repo skill not linked: %v", err)
	}
	if filepath.IsAbs(tg) {
		t.Fatalf("repo skill link should be relative, got %s", tg)
	}
	libLink := filepath.Join(st.Root, ".devin", "skills", "shared")
	tg, err = os.Readlink(libLink)
	if err != nil {
		t.Fatalf("library skill not linked: %v", err)
	}
	if !filepath.IsAbs(tg) {
		t.Fatalf("library skill link should be absolute, got %s", tg)
	}
	if tg != librarySkillDir("shared") {
		t.Fatalf("library link → %s, want %s", tg, librarySkillDir("shared"))
	}

	// the managed global spec skill is not duplicated into repo targets
	specDst := filepath.Join(st.Root, ".devin", "skills", "spec")
	if _, err := os.Lstat(specDst); !os.IsNotExist(err) {
		t.Fatal("global spec skill should not install into repo targets")
	}

	// edits to sources are live through the links — no re-sync needed
	os.WriteFile(filepath.Join(repoSkillDir(st.Root, "local"), "SKILL.md"), []byte("local v2"), 0o644)
	os.WriteFile(filepath.Join(librarySkillDir("shared"), "SKILL.md"), []byte("shared v2"), 0o644)
	if data, _ := os.ReadFile(filepath.Join(repoLink, "SKILL.md")); string(data) != "local v2" {
		t.Fatal("repo link not live")
	}
	if data, _ := os.ReadFile(filepath.Join(libLink, "SKILL.md")); string(data) != "shared v2" {
		t.Fatal("library link not live")
	}
	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"check"}); err != nil {
		t.Fatalf("check should pass through current links: %v\n%s", err, out.String())
	}

	// adopt re-points the install from library link to relative repo link
	if err := cmdSkill(io.Discard, io.Discard, []string{"adopt", "shared"}); err != nil {
		t.Fatal(err)
	}
	tg, err = os.Readlink(libLink)
	if err != nil {
		t.Fatalf("adopted skill not linked: %v", err)
	}
	if filepath.IsAbs(tg) {
		t.Fatalf("adopted skill link should be relative, got %s", tg)
	}

	// unuse removes only the link — the library source stays
	tempLink := filepath.Join(st.Root, ".devin", "skills", "temp")
	if err := cmdSkill(io.Discard, io.Discard, []string{"unuse", "temp"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(tempLink); !os.IsNotExist(err) {
		t.Fatal("unuse left the link in place")
	}
	if !isDir(librarySkillDir("temp")) {
		t.Fatal("unuse deleted the library skill")
	}

	// rm removes links and the source — and only those
	if err := cmdSkill(io.Discard, io.Discard, []string{"rm", "local"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(repoLink); !os.IsNotExist(err) {
		t.Fatal("rm left the link in place")
	}
	if isDir(repoSkillDir(st.Root, "local")) {
		t.Fatal("rm did not remove the repo skill")
	}
}

func TestSkillSyncUpgradesLegacyCopies(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "shared", simpleSkill("shared", "v1"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "shared"}); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(st.Root, ".devin", "skills", "shared")

	// an equal-content copy upgrades to a link without --force
	materializeInstall(t, dst)
	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Readlink(dst); err != nil {
		t.Fatalf("equal copy was not upgraded to a link: %v", err)
	}

	// A still-copied install is content-current: check accepts the supported
	// fallback form, while summary output stays quiet about the copy.
	materializeInstall(t, dst)
	out.Reset()
	err := cmdSkill(&out, io.Discard, []string{"check"})
	if err != nil {
		t.Fatalf("check should accept a matching copied install: %v", err)
	}
	if strings.Contains(out.String(), ":copied") || strings.Contains(out.String(), "install state") {
		t.Fatalf("copied fallback should not add summary noise, got:\n%s", out.String())
	}
	sharedLine := ""
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "shared ") {
			sharedLine = line
		}
	}
	if !strings.Contains(sharedLine, " current") {
		t.Fatalf("copied fallback should render as current, got row %q in:\n%s", sharedLine, out.String())
	}

	// Detailed inspection retains the copy form, and actionable states still
	// explain the target-status vocabulary.
	out.Reset()
	if err := cmdSkill(&out, io.Discard, []string{"diff", "shared"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "copied") {
		t.Fatalf("diff should retain copied install detail, got:\n%s", out.String())
	}
	os.WriteFile(filepath.Join(dst, "SKILL.md"), []byte("hand edit"), 0o644)
	out.Reset()
	if err := cmdSkill(&out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), ".devin/skills:stale") || !strings.Contains(out.String(), "install state") {
		t.Fatalf("stale install should show target state and legend, got:\n%s", out.String())
	}
}

func TestSkillRmDifferingNeedsForce(t *testing.T) {
	st := setupRepo(t)
	writeRepoSkill(t, st, "dead", simpleSkill("dead", "v1"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	materializeInstall(t, filepath.Join(st.Root, ".devin", "skills", "dead"))
	installed := filepath.Join(st.Root, ".devin", "skills", "dead", "SKILL.md")
	os.WriteFile(installed, []byte("hand edit"), 0o644)
	if err := cmdSkill(io.Discard, io.Discard, []string{"rm", "dead"}); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("differing copy should need --force, got %v", err)
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"rm", "dead", "--force"}); err != nil {
		t.Fatal(err)
	}
	if isDir(repoSkillDir(st.Root, "dead")) {
		t.Fatal("rm --force did not remove the repo skill")
	}
}

func TestSkillRmManagedRefuses(t *testing.T) {
	setupRepo(t)
	writeLibrarySkill(t, "lib", simpleSkill("lib", "x"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "lib"}); err != nil {
		t.Fatal(err)
	}
	err := cmdSkill(io.Discard, io.Discard, []string{"rm", "lib"})
	if err == nil || !strings.Contains(err.Error(), "unuse") {
		t.Fatalf("rm on a managed skill should point at unuse, got %v", err)
	}
}

func TestSkillRmLibrary(t *testing.T) {
	setupRepo(t)
	writeLibrarySkill(t, "lib", simpleSkill("lib", "x"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"rm", "lib", "--library"}); err != nil {
		t.Fatal(err)
	}
	if isDir(librarySkillDir("lib")) {
		t.Fatal("library entry still exists")
	}
}

func TestSkillRefineKeepsFrontmatter(t *testing.T) {
	st := setupRepo(t)
	writeRepoSkill(t, st, "tidy", simpleSkill("tidy", "Old body."))
	fakeRefineAgent(t, st, "---\nname: tidy\ndescription: tidies things\n---\n\n# Tidy\n\nNew body.\n")
	var out, errs bytes.Buffer
	if err := cmdSkill(&out, &errs, []string{"refine", "tidy"}); err != nil {
		t.Fatalf("%v\n%s", err, errs.String())
	}
	want := "---\nname: tidy\ndescription: tidies things\n---\n\n# Tidy\n\nNew body.\n"
	data, err := os.ReadFile(filepath.Join(repoSkillDir(st.Root, "tidy"), "SKILL.md"))
	if err != nil || string(data) != want {
		t.Fatalf("refined skill (%v):\n%s", err, data)
	}
	// garbage output leaves the skill alone
	fakeRefineAgent(t, st, "I couldn't improve it.\n")
	if err := cmdSkill(&out, &errs, []string{"refine", "tidy"}); err == nil {
		t.Fatal("garbage output accepted")
	}
	data, _ = os.ReadFile(filepath.Join(repoSkillDir(st.Root, "tidy"), "SKILL.md"))
	if string(data) != want {
		t.Fatal("skill lost on bad output")
	}
}

func TestCheckSkillInstalls(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "shared", simpleSkill("shared", "v1"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "shared"}); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(st.Root, ".devin", "skills", "shared")

	var out bytes.Buffer
	if n := checkSkillInstalls(st, &out); n != 0 {
		t.Fatalf("current installs should pass, got %d:\n%s", n, out.String())
	}

	// equal-content copy: a supported fallback form, not a warning or problem
	materializeInstall(t, dst)
	out.Reset()
	if n := checkSkillInstalls(st, &out); n != 0 || strings.Contains(out.String(), "WARN") {
		t.Fatalf("copied install should pass quietly, got %d:\n%s", n, out.String())
	}

	// differing copy: FAIL stale
	os.WriteFile(filepath.Join(dst, "SKILL.md"), []byte("hand edit"), 0o644)
	out.Reset()
	if n := checkSkillInstalls(st, &out); n == 0 || !strings.Contains(out.String(), "FAIL") {
		t.Fatalf("stale copy should FAIL, got %d:\n%s", n, out.String())
	}
	if !strings.Contains(out.String(), "inspect: spec skill diff shared") {
		t.Fatalf("stale check output should point at diff inspection:\n%s", out.String())
	}

	// missing install: FAIL
	os.RemoveAll(dst)
	out.Reset()
	if n := checkSkillInstalls(st, &out); n == 0 || !strings.Contains(out.String(), "missing") {
		t.Fatalf("missing install should FAIL, got %d:\n%s", n, out.String())
	}

	// orphaned skills: entry: FAIL
	os.RemoveAll(librarySkillDir("shared"))
	out.Reset()
	if n := checkSkillInstalls(st, &out); n == 0 || !strings.Contains(out.String(), "no resolvable source") {
		t.Fatalf("orphaned skill should FAIL, got %d:\n%s", n, out.String())
	}
}

func TestSkillWhich(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "lib", simpleSkill("lib", "x"))
	writeRepoSkill(t, st, "own", simpleSkill("own", "y"))

	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"which", "lib"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "library (not enabled)") {
		t.Fatalf("want not-enabled library, got %q", out.String())
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "lib"}); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := cmdSkill(&out, io.Discard, []string{"which", "lib"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "library "+librarySkillDir("lib")) {
		t.Fatalf("want library source dir, got %q", out.String())
	}
	out.Reset()
	if err := cmdSkill(&out, io.Discard, []string{"which", "own"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "repo "+repoSkillDir(st.Root, "own")) {
		t.Fatalf("want repo source dir, got %q", out.String())
	}
	out.Reset()
	if err := cmdSkill(&out, io.Discard, []string{"which", "spec"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "library "+librarySkillDir("spec")) {
		t.Fatalf("want physical library source, got %q", out.String())
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"which", "nope"}); err == nil {
		t.Fatal("unknown name should error")
	}
	// orphaned skills: entry
	os.RemoveAll(librarySkillDir("lib"))
	out.Reset()
	if err := cmdSkill(&out, io.Discard, []string{"which", "lib"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "orphaned") {
		t.Fatalf("want orphaned, got %q", out.String())
	}
}

func TestSkillDiff(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "shared", simpleSkill("shared", "v1"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "shared"}); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(st.Root, ".devin", "skills", "shared")
	materializeInstall(t, dst)
	os.WriteFile(filepath.Join(dst, "SKILL.md"), []byte("hand edit"), 0o644)

	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"diff", "shared"}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "stale") || !strings.Contains(got, "-hand edit") || !strings.Contains(got, "@@") {
		t.Fatalf("want unified diff of installed vs source, got:\n%s", got)
	}
	if !strings.Contains(got, ".claude/skills/shared:current") && !strings.Contains(got, "current  "+filepath.Join(st.Root, ".claude")) {
		t.Fatalf("current install not reported:\n%s", got)
	}
}

func TestSkillDiffLibrary(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "lib", simpleSkill("lib", "shared"))
	writeRepoSkill(t, st, "lib", simpleSkill("lib", "forked"))

	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"diff", "lib", "--library"}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "-forked") || !strings.Contains(got, "+shared") {
		t.Fatalf("want repo-vs-library diff, got:\n%s", got)
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"diff", "nope", "--library"}); err == nil {
		t.Fatal("diff --library of missing skill should error")
	}
}

func TestUnifiedDiff(t *testing.T) {
	got := unifiedDiff("a", "b", []byte("one\ntwo\nthree\n"), []byte("one\nTWO\nthree\n"))
	for _, want := range []string{"--- a", "+++ b", "@@", "-two", "+TWO", " one", " three"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestSkillLint(t *testing.T) {
	st := setupRepo(t)
	writeLibrarySkill(t, "bad", map[string]string{
		"SKILL.md": "---\nname: wrong\n---\n\nbody",
	})
	writeLibrarySkill(t, "racadm-cli", map[string]string{
		"SKILL.md": "---\nname: RACADM CLI\ndescription: Remote access controller CLI guidance\n---\n\nbody",
	})
	os.MkdirAll(librarySkillDir("empty"), 0o755)

	// lint of non-enabled library entries is notes only — check still passes
	var out, errs bytes.Buffer
	if err := cmdSkill(&out, &errs, []string{"check"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errs.String(), "bad") || !strings.Contains(errs.String(), "description") {
		t.Fatalf("missing lint notes:\n%s", errs.String())
	}
	if !strings.Contains(errs.String(), "no SKILL.md") {
		t.Fatalf("empty library entry not linted:\n%s", errs.String())
	}
	if strings.Contains(errs.String(), "racadm-cli") {
		t.Fatalf("display name differing from directory should not lint:\n%s", errs.String())
	}

	// an enabled skill's lint surfaces in spec check as WARN
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "bad"}); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if n := checkSkillInstalls(st, &out); !strings.Contains(out.String(), "WARN") {
		t.Fatalf("enabled malformed skill should WARN, got %d:\n%s", n, out.String())
	}
}

func TestSkillRepoRegistry(t *testing.T) {
	st := setupRepo(t)
	abs, _ := filepath.Abs(st.Root)
	data, err := os.ReadFile(repoRegistryPath())
	if err != nil || !strings.Contains(string(data), abs) {
		t.Fatalf("init sync did not register repo: %v\n%s", err, data)
	}

	// another registered repo that enables the skill
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, configDir), 0o755)
	os.WriteFile(filepath.Join(other, configDir, "config.yml"), []byte("skills: [lib]\n"), 0o644)
	registerRepo(other)

	writeLibrarySkill(t, "lib", simpleSkill("lib", "x"))
	var errs bytes.Buffer
	if err := cmdSkill(io.Discard, &errs, []string{"rm", "lib", "--library"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errs.String(), other) {
		t.Fatalf("rm --library should name the enabled repo, got:\n%s", errs.String())
	}

	// stale entries are pruned
	os.RemoveAll(other)
	if contains(registeredRepos(), other) {
		t.Fatal("removed repo should be pruned from the registry read")
	}
}

func TestSkillPushNotesEnabledRepos(t *testing.T) {
	st := setupRepo(t)
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, configDir), 0o755)
	os.WriteFile(filepath.Join(other, configDir, "config.yml"), []byte("skills: [lib]\n"), 0o644)
	registerRepo(other)

	writeRepoSkill(t, st, "lib", simpleSkill("lib", "v1"))
	var errs bytes.Buffer
	if err := cmdSkill(io.Discard, &errs, []string{"push", "lib"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errs.String(), "1 registered repo") {
		t.Fatalf("push should note enabled repos, got:\n%s", errs.String())
	}
}

func TestSkillImportRepoRoot(t *testing.T) {
	st := setupRepo(t)
	other := t.TempDir()
	writeSkillAt(t, filepath.Join(other, configDir, "skills", "tool"), "tool body")

	if err := cmdSkill(io.Discard, io.Discard, []string{"import", other}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(repoSkillDir(st.Root, "tool") + "/SKILL.md"); string(data) != "tool body" {
		t.Fatal("repo-root import did not pick the single skill")
	}

	// several skills → name required, and doubles as a rename elsewhere
	other2 := t.TempDir()
	writeSkillAt(t, filepath.Join(other2, configDir, "skills", "one"), "1")
	writeSkillAt(t, filepath.Join(other2, configDir, "skills", "two"), "2")
	if err := cmdSkill(io.Discard, io.Discard, []string{"import", other2}); err == nil {
		t.Fatal("multi-skill repo root should require a name")
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"import", other2, "two"}); err != nil {
		t.Fatal(err)
	}
	if !isDir(repoSkillDir(st.Root, "two")) {
		t.Fatal("named skill not imported from repo root")
	}
}

func TestSkillImportGitURL(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	st := setupRepo(t)
	src := t.TempDir() + "/srcrepo"
	writeSkillAt(t, filepath.Join(src, configDir, "skills", "thing"), "git skill body")
	cmds := [][]string{
		{"git", "-C", src, "init", "-q"},
		{"git", "-C", src, "add", "."},
		{"git", "-C", src, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "x"},
	}
	for _, c := range cmds {
		if b, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", c, err, b)
		}
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"import", "file://" + src}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(repoSkillDir(st.Root, "thing") + "/SKILL.md"); string(data) != "git skill body" {
		t.Fatal("git URL import did not copy the skill")
	}
}

func TestSkillGlobalTargets(t *testing.T) {
	setupRepo(t)
	home := t.TempDir()
	setHome(t, home)
	writeLibrarySkill(t, "alpha", simpleSkill("alpha", "A"))
	writeGlobalConfig(t, "skills: [alpha]\nskill_global_targets: [~/xskills, "+filepath.Join(home, "abs-skills")+"]\n")

	if err := cmdSkill(io.Discard, io.Discard, []string{"sync", "--global"}); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{filepath.Join(home, "xskills"), filepath.Join(home, "abs-skills")} {
		if !isDir(filepath.Join(d, "alpha")) {
			t.Fatalf("skill_global_targets entry %s did not get the install", d)
		}
	}
	// the default agent dirs get nothing
	if isDir(filepath.Join(home, ".claude", "skills", "alpha")) {
		t.Fatal("skill_global_targets should replace the default dirs")
	}
}

func TestSkillWhichEnabledIn(t *testing.T) {
	setupRepo(t)
	writeLibrarySkill(t, "lib", simpleSkill("lib", "x"))
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, configDir), 0o755)
	os.WriteFile(filepath.Join(other, configDir, "config.yml"), []byte("skills: [lib]\n"), 0o644)
	registerRepo(other)
	writeGlobalConfig(t, "skills: [glib]\n")
	writeLibrarySkill(t, "glib", simpleSkill("glib", "y"))

	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "lib"}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"which", "lib"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "enabled in: this repo") || !strings.Contains(out.String(), other) {
		t.Fatalf("want enabled-in listing, got:\n%s", out.String())
	}
	out.Reset()
	if err := cmdSkill(&out, io.Discard, []string{"which", "glib"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "global skills:") {
		t.Fatalf("want global enablement, got:\n%s", out.String())
	}
}

func TestSkillCheckLocalDirs(t *testing.T) {
	st := setupRepo(t)
	os.MkdirAll(filepath.Join(st.Root, ".devin", "skills", "leftover"), 0o755)
	var out, errs bytes.Buffer
	if err := cmdSkill(&out, &errs, []string{"check"}); err != nil {
		t.Fatalf("local dirs are listed, not failures: %v", err)
	}
	if !strings.Contains(out.String(), "local") || !strings.Contains(out.String(), "leftover") {
		t.Fatalf("local dir not listed:\n%s", out.String())
	}
}

func TestSkillNewNoEdit(t *testing.T) {
	st := setupRepo(t)
	setTerminal(t, true) // --no-edit must skip the editor even when interactive
	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"new", "fresh", "--no-edit"}); err != nil {
		t.Fatal(err)
	}
	if !isDir(repoSkillDir(st.Root, "fresh")) {
		t.Fatal("--no-edit new did not scaffold")
	}
	if strings.Contains(out.String(), "Opening") {
		t.Fatalf("editor should not open:\n%s", out.String())
	}
	if !isDir(filepath.Join(st.Root, ".devin", "skills", "fresh")) {
		t.Fatal("new skill not installed")
	}
}

func TestSkillRegistryPruning(t *testing.T) {
	setupRepo(t)
	dead := t.TempDir()
	os.MkdirAll(filepath.Join(dead, configDir), 0o755)
	registerRepo(dead)
	os.RemoveAll(dead)

	live := t.TempDir()
	os.MkdirAll(filepath.Join(live, configDir), 0o755)
	registerRepo(live)
	data, _ := os.ReadFile(repoRegistryPath())
	if strings.Contains(string(data), dead) {
		t.Fatalf("dead entry not pruned on write:\n%s", data)
	}
	if !strings.Contains(string(data), live) {
		t.Fatalf("live entry missing:\n%s", data)
	}
}

func TestStatusAvailableCount(t *testing.T) {
	setupRepo(t)
	writeLibrarySkill(t, "spare", simpleSkill("spare", "x"))
	var out bytes.Buffer
	if err := cmdStatus(&out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "1 available") {
		t.Fatalf("status missing available count:\n%s", out.String())
	}
}

func TestStatusImplicitGlobalSpecSkill(t *testing.T) {
	setupRepo(t)
	var out bytes.Buffer
	if err := cmdStatus(&out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Skills: 3 managed, 0 local, 0 available\n") {
		t.Fatalf("expected all skill installs to be current:\n%s", out.String())
	}
}

func setupOverlappingRepoGlobalSkill(t *testing.T) (Store, string) {
	t.Helper()
	st := setupRepo(t)
	writeRepoSkill(t, st, "orbitskill", simpleSkill("orbitskill", "repo version"))
	writeLibrarySkill(t, "orbitskill", simpleSkill("orbitskill", "library version"))
	writeGlobalConfig(t, "agent: claude\nskills: [orbitskill]\n")
	if err := cmdSkillGlobal(io.Discard, io.Discard, "sync", "", false, true); err != nil {
		t.Fatal(err)
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	return st, home
}

func statusOutput(t *testing.T) string {
	t.Helper()
	var out bytes.Buffer
	if err := cmdStatus(&out, io.Discard); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestStatusOverlappingRepoGlobalSkillCurrent(t *testing.T) {
	setupOverlappingRepoGlobalSkill(t)
	out := statusOutput(t)
	if !strings.Contains(out, "Skills: 3 managed, 1 local, 0 available\n") {
		t.Fatalf("expected overlapping repo/global installs to be current:\n%s", out)
	}
}

func TestStatusOverlappingRepoGlobalSkillRepoScopeMissing(t *testing.T) {
	st, _ := setupOverlappingRepoGlobalSkill(t)
	if out := statusOutput(t); strings.Contains(out, "stale/missing") {
		t.Fatalf("setup should start current:\n%s", out)
	}
	if err := os.RemoveAll(filepath.Join(st.Root, ".claude", "skills", "orbitskill")); err != nil {
		t.Fatal(err)
	}
	out := statusOutput(t)
	if !strings.Contains(out, ", 1 stale/missing") {
		t.Fatalf("missing repo-scope install should count once:\n%s", out)
	}
}

func TestStatusOverlappingRepoGlobalSkillGlobalScopeStale(t *testing.T) {
	_, home := setupOverlappingRepoGlobalSkill(t)
	if out := statusOutput(t); strings.Contains(out, "stale/missing") {
		t.Fatalf("setup should start current:\n%s", out)
	}
	dst := filepath.Join(home, ".claude", "skills", "orbitskill")
	materializeInstall(t, dst)
	if err := os.WriteFile(filepath.Join(dst, "SKILL.md"), []byte("local global edit"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := statusOutput(t)
	if !strings.Contains(out, ", 1 stale/missing") {
		t.Fatalf("stale global-scope install should count once:\n%s", out)
	}
}

func writeSkillAt(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSkillSyncSeedsAgentPointers(t *testing.T) {
	st := setupRepo(t)
	// simulate a repo inited before the pointer templates existed
	os.Remove(filepath.Join(st.Root, "AGENTS.md"))
	os.WriteFile(filepath.Join(st.Root, "CLAUDE.md"), []byte("custom"), 0o644)

	if err := cmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(st.Root, "AGENTS.md"))
	if err != nil || !strings.Contains(string(data), "spec") {
		t.Fatalf("AGENTS.md not seeded: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(st.Root, "CLAUDE.md")); string(data) != "custom" {
		t.Fatal("sync overwrote a hand-edited CLAUDE.md")
	}
}

func TestSkillExternalTargetAbsoluteLink(t *testing.T) {
	// repo inside a parent dir so the external target stays in temp space
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, ".xdg"))
	setHome(t, filepath.Join(base, "home"))
	if err := cmdInit(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	st := Store{Root: root}
	writeRepoSkill(t, st, "local", simpleSkill("local", "v1"))

	var out bytes.Buffer
	targets := []string{filepath.Join("..", "ext")}
	if _, err := syncSkills(st, loadConfig(st.Root), targets, false, false, true, &out); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(base, "ext", "local")
	tg, err := os.Readlink(dst)
	if err != nil {
		t.Fatalf("external target not linked: %v", err)
	}
	if !filepath.IsAbs(tg) {
		t.Fatalf("external target should get an absolute link, got %s", tg)
	}
	if data, _ := os.ReadFile(filepath.Join(dst, "SKILL.md")); !strings.Contains(string(data), "v1") {
		t.Fatal("external link does not resolve to the source")
	}
}

// FEAT-044: 'spec skill library' shows enablement scope per vault entry.
func TestSkillLibraryEnablementLabels(t *testing.T) {
	st := setupRepo(t)
	setHome(t, t.TempDir())
	writeGlobalConfig(t, "skills: [b]\n")
	writeLibrarySkill(t, "a", simpleSkill("a", "A"))
	writeLibrarySkill(t, "b", simpleSkill("b", "B"))
	writeLibrarySkill(t, "c", simpleSkill("c", "C"))
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"), []byte("skills: [a]\n"), 0o644)

	var out bytes.Buffer
	if err := cmdSkillLibraryList(st, loadConfig(st.Root), &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for name, want := range map[string]string{"a": "enabled (repo)", "b": "enabled (global)", "c": "not enabled"} {
		line := ""
		for _, l := range strings.Split(got, "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), name+" ") {
				line = l
			}
		}
		if !strings.Contains(line, want) {
			t.Fatalf("%s: want %q in line, got %q\n%s", name, want, line, got)
		}
	}
}

// FEAT-045: targets are additive — agent dirs ∪ skill_agents dirs ∪ raw dirs.
func TestSkillTargetsAdditive(t *testing.T) {
	st := setupRepo(t)
	setHome(t, t.TempDir())
	writeGlobalConfig(t, "agent: codex\n")
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"),
		[]byte("skill_agents: [devin]\nskill_targets: [.weird/skills]\n"), 0o644)
	got := skillTargets(loadConfig(st.Root))
	want := []string{".agents/skills", ".devin/skills", ".weird/skills"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("additive targets = %v, want %v", got, want)
	}
}

// FEAT-045: repo skill_agents replaces the global list (override scope).
func TestSkillAgentsOverride(t *testing.T) {
	st := setupRepo(t)
	setHome(t, t.TempDir())
	writeGlobalConfig(t, "agent: codex\nskill_agents: [devin]\n")
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"),
		[]byte("skill_agents: [claude]\n"), 0o644)
	cfg := loadConfig(st.Root)
	if len(cfg.SkillAgents) != 1 || cfg.SkillAgents[0] != "claude" {
		t.Fatalf("repo skill_agents should override global, got %v", cfg.SkillAgents)
	}
	got := skillTargets(cfg)
	if !contains(got, ".agents/skills") || !contains(got, ".claude/skills") || contains(got, ".devin/skills") {
		t.Fatalf("targets should be codex+claude dirs, got %v", got)
	}
}

// FEAT-045: codex maps to .agents/skills at both levels.
func TestSkillCodexTargets(t *testing.T) {
	setupRepo(t)
	home := t.TempDir()
	setHome(t, home)
	writeGlobalConfig(t, "agent: codex\n")
	if got := skillTargets(loadConfig(".")); len(got) != 1 || got[0] != ".agents/skills" {
		t.Fatalf("agent: codex → repo targets %v", got)
	}
	got := skillGlobalTargets()
	if len(got) != 1 || got[0] != filepath.Join(home, ".agents", "skills") {
		t.Fatalf("agent: codex → global targets %v", got)
	}
}

func TestDevinGlobalSkillDirFor(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "home", "wk")
	xdg := filepath.Join(string(filepath.Separator), "xdg")
	appdata := filepath.Join(string(filepath.Separator), "appdata")
	env := func(values map[string]string) func(string) string {
		return func(key string) string { return values[key] }
	}
	tests := []struct {
		name string
		goos string
		env  map[string]string
		want string
	}{
		{"linux default", "linux", nil, filepath.Join(home, ".config", "devin", "skills")},
		{"linux xdg", "linux", map[string]string{"XDG_CONFIG_HOME": xdg}, filepath.Join(xdg, "devin", "skills")},
		{"macos xdg", "darwin", map[string]string{"XDG_CONFIG_HOME": xdg}, filepath.Join(xdg, "devin", "skills")},
		{"windows appdata", "windows", map[string]string{"APPDATA": appdata}, filepath.Join(appdata, "devin", "skills")},
		{"windows fallback", "windows", nil, filepath.Join(home, "AppData", "Roaming", "devin", "skills")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := devinGlobalSkillDirFor(tt.goos, home, env(tt.env)); got != tt.want {
				t.Fatalf("devinGlobalSkillDirFor() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestSkillDevinGlobalTargets(t *testing.T) {
	setupRepo(t)
	home := t.TempDir()
	setHome(t, home)
	xdg := filepath.Join(t.TempDir(), "xdg")
	appdata := filepath.Join(t.TempDir(), "appdata")
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("APPDATA", appdata)
	writeGlobalConfig(t, "agent: devin\n")

	got := skillGlobalTargets()
	want := filepath.Join(xdg, "devin", "skills")
	if runtime.GOOS == "windows" {
		want = filepath.Join(appdata, "devin", "skills")
	}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("agent: devin → global targets %v, want [%s]", got, want)
	}
}

// FEAT-071: freehand uses the shared repo skill dir but its own user dir.
func TestSkillFreehandTargets(t *testing.T) {
	setupRepo(t)
	home := t.TempDir()
	setHome(t, home)
	writeGlobalConfig(t, "agent: freehand\nskill_agents: [freehand]\n")
	cfg := loadConfig(".")
	if got := skillTargets(cfg); len(got) != 1 || got[0] != ".agents/skills" {
		t.Fatalf("agent: freehand → repo targets %v", got)
	}
	if u := unknownSkillAgents(cfg); len(u) != 0 {
		t.Fatalf("freehand should be a known skill agent: %v", u)
	}
	got := skillGlobalTargets()
	want := filepath.Join(home, ".freehand", "skills")
	if len(got) != 1 || got[0] != want {
		t.Fatalf("agent: freehand → global targets %v, want [%s]", got, want)
	}
}

// FEAT-094: cline uses the universal agents/skills dirs at both scopes.
func TestSkillClineTargets(t *testing.T) {
	setupRepo(t)
	home := t.TempDir()
	setHome(t, home)
	writeGlobalConfig(t, "agent: cline\nskill_agents: [cline]\n")
	cfg := loadConfig(".")
	if got := skillTargets(cfg); len(got) != 1 || got[0] != ".agents/skills" {
		t.Fatalf("agent: cline → repo targets %v", got)
	}
	if u := unknownSkillAgents(cfg); len(u) != 0 {
		t.Fatalf("cline should be a known skill agent: %v", u)
	}
	got := skillGlobalTargets()
	want := filepath.Join(home, ".agents", "skills")
	if len(got) != 1 || got[0] != want {
		t.Fatalf("agent: cline → global targets %v, want [%s]", got, want)
	}
}

// FEAT-045: a skill_agents entry with no known dir warns, doesn't fail.
func TestSkillAgentsUnknownWarns(t *testing.T) {
	st := setupRepo(t)
	setHome(t, t.TempDir())
	writeGlobalConfig(t, "agent: codex\nskill_agents: [bogus]\n")
	cfg := loadConfig(st.Root)
	if u := unknownSkillAgents(cfg); len(u) != 1 || u[0] != "bogus" {
		t.Fatalf("unknown agents = %v", u)
	}
	var out bytes.Buffer
	checkSkillInstalls(st, &out)
	if !strings.Contains(out.String(), `skill_agents entry "bogus"`) {
		t.Fatalf("check should warn about unknown skill agent:\n%s", out.String())
	}
}

// FEAT-045: prune reaches former targets — a spec-made link in a known
// agent dir that's no longer configured is still removed.
func TestSkillFormerTargetPruned(t *testing.T) {
	st := setupRepo(t)
	setHome(t, t.TempDir())
	writeGlobalConfig(t, "agent: codex\n") // targets: .agents/skills only
	writeLibrarySkill(t, "gone", simpleSkill("gone", "G"))
	// spec-made link stranded in .claude/skills (no longer a target)
	stray := filepath.Join(st.Root, ".claude", "skills", "gone")
	os.MkdirAll(filepath.Dir(stray), 0o755)
	os.Symlink(librarySkillDir("gone"), stray)
	if err := cmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(stray); !os.IsNotExist(err) {
		t.Fatal("stranded spec-made link in a former target was not pruned")
	}
}

// FEAT-052 / FEAT-077: global sync seeds the library source, preserves
// unverified changes, and installs spec only in user-level targets.
func TestSpecSkillGlobalManagedLibrary(t *testing.T) {
	dir := t.TempDir()
	setHome(t, filepath.Join(dir, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg"))
	writeGlobalConfig(t, "agent: claude\n")

	if err := cmdSkillGlobal(io.Discard, io.Discard, "sync", "", false, true); err != nil {
		t.Fatal(err)
	}
	libSkill := filepath.Join(librarySkillDir("spec"), "SKILL.md")
	data, err := os.ReadFile(libSkill)
	if err != nil || string(data) != specSkillPayload() {
		t.Fatalf("managed library copy not seeded: %v", err)
	}
	home, _ := os.UserHomeDir()
	globalInstall := filepath.Join(home, ".claude", "skills", "spec")
	data, err = os.ReadFile(filepath.Join(globalInstall, "SKILL.md"))
	if err != nil || string(data) != specSkillPayload() {
		t.Fatalf("global install not seeded: %v", err)
	}
	if tg, err := os.Readlink(globalInstall); err == nil && tg != librarySkillDir("spec") {
		t.Fatalf("global install links to %q, want %q", tg, librarySkillDir("spec"))
	}

	// An edited source no longer matches the inventory. Sync reports it
	// without clobbering it.
	if err := os.WriteFile(libSkill, []byte("local edit"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := cmdSkillGlobal(&out, io.Discard, "check", "", false, true); err == nil {
		t.Fatal("check should fail when the managed library copy differs")
	}
	if !strings.Contains(out.String(), "stale") {
		t.Fatalf("check should report stale managed library copy:\n%s", out.String())
	}
	if err := cmdSkillGlobal(io.Discard, io.Discard, "sync", "", false, true); err == nil {
		t.Fatal("sync should report the changed source")
	}
	data, _ = os.ReadFile(libSkill)
	if string(data) != "local edit" {
		t.Fatal("global sync overwrote an unverified source")
	}
}

// FEAT-052: before the physical copy is seeded, the embedded skill remains
// the bootstrap fallback. After seeding, resolution uses the library path.
func TestSpecSkillEmbeddedFallbackThenLibrary(t *testing.T) {
	dir := t.TempDir()
	setHome(t, filepath.Join(dir, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg"))
	st := Store{Root: dir}
	cfg := defaultConfig()

	src := resolveSkill(st, cfg, "spec")
	if src.Kind != "built-in" {
		t.Fatalf("unseeded spec resolution = %q, want built-in", src.Kind)
	}
	if err := cmdSkillGlobal(io.Discard, io.Discard, "sync", "", false, true); err != nil {
		t.Fatal(err)
	}
	src = resolveSkill(st, cfg, "spec")
	if src.Kind != "library" || src.Dir != librarySkillDir("spec") {
		t.Fatalf("seeded spec resolution = %#v, want library", src)
	}
}

// FEAT-052 / FEAT-077: repo sync preserves ambiguous old spec installs;
// a deliberate repo fork is installed after the collision is moved aside.
func TestSpecSkillRepoMigrationAndOverride(t *testing.T) {
	st := setupRepo(t)
	for _, target := range []string{".devin/skills", ".agents/skills"} {
		dst := filepath.Join(st.Root, target, "spec")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, "SKILL.md"), []byte("written by an older binary"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{".devin/skills", ".agents/skills"} {
		dst := filepath.Join(st.Root, target, "spec")
		if data, _ := os.ReadFile(filepath.Join(dst, "SKILL.md")); string(data) != "written by an older binary" {
			t.Fatalf("ambiguous repo spec install not preserved in %s", target)
		}
		if err := os.RemoveAll(dst); err != nil {
			t.Fatal(err)
		}
	}

	writeRepoSkill(t, st, "spec", simpleSkill("spec", "repo override"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	src := resolveSkill(st, loadConfig(st.Root), "spec")
	if src.Kind != "repo" {
		t.Fatalf("repo fork resolution = %q, want repo", src.Kind)
	}
	data, err := os.ReadFile(filepath.Join(st.Root, ".devin", "skills", "spec", "SKILL.md"))
	if err != nil || !strings.Contains(string(data), "repo override") {
		t.Fatalf("repo fork not installed in repo target: %v", err)
	}
}

// FEAT-070: spec-ready is embedded as a complete multi-file managed skill,
// seeded into the physical library, protected from unverified writes, and installed
// in user-level agent skill dirs with an executable hook.
func TestSpecReadyManagedGlobalDistribution(t *testing.T) {
	dir := t.TempDir()
	setHome(t, filepath.Join(dir, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg"))
	writeGlobalConfig(t, "agent: claude\n")

	embedded, err := embeddedSkillFiles("spec-ready")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"SKILL.md", "pre-invoke.py"} {
		if len(embedded[rel]) == 0 {
			t.Fatalf("embedded spec-ready payload missing %s", rel)
		}
	}
	if !strings.Contains(string(embedded["pre-invoke.py"]), "spec-ready gate failed") {
		t.Fatal("embedded pre-invoke.py does not contain the readiness hook")
	}

	if err := cmdSkillGlobal(io.Discard, io.Discard, "sync", "", false, true); err != nil {
		t.Fatal(err)
	}
	libHook := filepath.Join(librarySkillDir("spec-ready"), "pre-invoke.py")
	data, err := os.ReadFile(libHook)
	if err != nil || string(data) != string(embedded["pre-invoke.py"]) {
		t.Fatalf("managed spec-ready library hook not seeded: %v", err)
	}
	home, _ := os.UserHomeDir()
	globalHook := filepath.Join(home, ".claude", "skills", "spec-ready", "pre-invoke.py")
	data, err = os.ReadFile(globalHook)
	if err != nil || string(data) != string(embedded["pre-invoke.py"]) {
		t.Fatalf("global spec-ready hook not installed: %v", err)
	}
	for _, name := range managedGlobalSkillNames {
		if _, err := os.Stat(filepath.Join(librarySkillDir(name), "SKILL.md")); err != nil {
			t.Fatalf("managed library skill %s not seeded: %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(home, ".claude", "skills", name, "SKILL.md")); err != nil {
			t.Fatalf("managed global skill %s not installed: %v", name, err)
		}
	}
	if runtime.GOOS != "windows" {
		for _, path := range []string{libHook, globalHook} {
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm()&0o111 == 0 {
				t.Fatalf("%s is not executable: mode %v err %v", path, info.Mode(), err)
			}
		}
	}

	// Changes to the source are reported rather than overwritten.
	if err := os.WriteFile(libHook, []byte("local edit"), 0o644); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(librarySkillDir("spec-ready"), "obsolete.md")
	if err := os.WriteFile(extra, []byte("left behind by an older payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if status := managedSkillLibraryStatus("spec-ready"); status != "stale" {
		t.Fatalf("edited spec-ready library status = %s, want stale", status)
	}
	if err := cmdSkillGlobal(io.Discard, io.Discard, "sync", "", false, true); err == nil {
		t.Fatal("sync should report the changed source")
	}
	data, _ = os.ReadFile(libHook)
	if string(data) != "local edit" {
		t.Fatal("global sync overwrote an unverified source")
	}
	if err := os.RemoveAll(librarySkillDir("spec-ready")); err != nil {
		t.Fatal(err)
	}
	if err := cmdSkillGlobal(io.Discard, io.Discard, "sync", "", false, true); err != nil {
		t.Fatal(err)
	}

	// Copy fallback installs are exact generated mirrors too: payload files
	// removed upstream do not linger in the install.
	copyDst := filepath.Join(dir, "copy-install")
	if err := os.MkdirAll(copyDst, 0o755); err != nil {
		t.Fatal(err)
	}
	copyExtra := filepath.Join(copyDst, "obsolete.md")
	if err := os.WriteFile(copyExtra, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := installSkill(dir, copyDst, skillSource{Kind: "built-in", Name: "spec-ready"}, embedded); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(copyExtra); !os.IsNotExist(err) {
		t.Fatal("copy install did not remove a file absent from the embedded payload")
	}

	if runtime.GOOS != "windows" {
		if err := os.Chmod(libHook, 0o644); err != nil {
			t.Fatal(err)
		}
		if status := managedSkillLibraryStatus("spec-ready"); status != "stale" {
			t.Fatalf("non-executable spec-ready library status = %s, want stale", status)
		}
		if err := cmdSkillGlobal(io.Discard, io.Discard, "sync", "", false, true); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(libHook)
		if err != nil || info.Mode().Perm()&0o111 == 0 {
			t.Fatalf("sync did not restore the executable hook mode: %v", err)
		}
	}
}

// FEAT-070: redundant hand-written skills: entries for managed operational
// skills are inert — they neither enable repo-target installs nor change the
// user-level audit scope. Only .spec/skills/<name> forks are repo-owned.
func TestManagedSkillsIgnoreRedundantSkillsEntries(t *testing.T) {
	st := setupRepo(t)
	writeFile(t, st, ".spec/config.yml", "skills: [spec-ready]\n")
	if contains(repoSkillNames(st), "spec-ready") {
		t.Fatal("redundant skills: entry put managed spec-ready in the repo install set")
	}
	repoSet := stringSet(configFileSkills(repoConfigPath(st.Root)))
	if !skillUsesGlobalTargets(st, repoSet, map[string]bool{}, "spec-ready") {
		t.Fatal("redundant skills: entry changed managed spec-ready scope")
	}
	line, _, _ := skillStatusLine(st, loadConfig(st.Root), skillGlobalTargets(), "spec-ready", "global", 10, true)
	if !strings.Contains(line, "library(global)") {
		t.Fatalf("redundant skills: entry changed managed spec-ready listing scope: %q", line)
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(st.Root, ".devin", "skills", "spec-ready")); !os.IsNotExist(err) {
		t.Fatal("redundant skills: entry installed managed spec-ready into a repo target")
	}
}

// FEAT-070: default spec-ready installs are global-only. Obsolete generated
// repo-target copies of unknown ownership stay intact, while .spec/skills/spec-ready is an
// explicit repo override.
func TestSpecReadyRepoMigrationAndOverride(t *testing.T) {
	st := setupRepo(t)
	for _, target := range []string{".devin/skills", ".agents/skills"} {
		dst := filepath.Join(st.Root, target, "spec-ready")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, "SKILL.md"), []byte("written by an older binary"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{".devin/skills", ".agents/skills"} {
		dst := filepath.Join(st.Root, target, "spec-ready")
		if data, _ := os.ReadFile(filepath.Join(dst, "SKILL.md")); string(data) != "written by an older binary" {
			t.Fatalf("ambiguous repo spec-ready install not preserved in %s", target)
		}
		if err := os.RemoveAll(dst); err != nil {
			t.Fatal(err)
		}
	}

	writeRepoSkill(t, st, "spec-ready", simpleSkill("spec-ready", "repo override"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	src := resolveSkill(st, loadConfig(st.Root), "spec-ready")
	if src.Kind != "repo" {
		t.Fatalf("repo spec-ready fork resolution = %q, want repo", src.Kind)
	}
	data, err := os.ReadFile(filepath.Join(st.Root, ".devin", "skills", "spec-ready", "SKILL.md"))
	if err != nil || !strings.Contains(string(data), "repo override") {
		t.Fatalf("repo spec-ready fork not installed in repo target: %v", err)
	}
}

// FEAT-070: spec-ready is implicitly enabled at user level without a
// skills: entry and cannot be detached through ordinary enablement commands.
func TestSpecReadyImplicitGlobalEnablement(t *testing.T) {
	st := setupRepo(t)
	cfg := loadConfig(st.Root)
	if contains(configFileSkills(repoConfigPath(st.Root)), "spec-ready") {
		t.Fatal("spec-ready should not be added to repo skills:")
	}
	src := resolveSkill(st, cfg, "spec-ready")
	if src.Kind != "library" || src.Dir != librarySkillDir("spec-ready") {
		t.Fatalf("seeded spec-ready resolution = %#v, want library", src)
	}
	if _, err := os.Lstat(filepath.Join(st.Root, ".devin", "skills", "spec-ready")); !os.IsNotExist(err) {
		t.Fatal("default spec-ready installed into a repo target")
	}
	installed := false
	for _, target := range skillGlobalTargets() {
		if _, err := os.Stat(filepath.Join(target, "spec-ready", "SKILL.md")); err == nil {
			installed = true
		}
	}
	if !installed {
		t.Fatal("default spec-ready not installed in any user-level target")
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "spec-ready"}); err == nil {
		t.Fatal("use spec-ready should reject an implicitly enabled managed skill")
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"unuse", "spec-ready"}); err == nil {
		t.Fatal("unuse spec-ready should reject an implicitly enabled managed skill")
	}
}

// FEAT-085: patterns is embedded as a stable managed operational workflow
// skill, installed only at user level unless a repo deliberately forks it.
func TestPatternsManagedOperationalDistribution(t *testing.T) {
	st := setupRepo(t)
	embedded, err := embeddedSkillFiles("patterns")
	if err != nil {
		t.Fatal(err)
	}
	body := string(embedded["SKILL.md"])
	if body == "" || !strings.Contains(body, ".spec/patterns/README.md") ||
		!strings.Contains(body, "must not be edited") {
		t.Fatalf("embedded patterns payload does not describe the repo-indexed workflow")
	}
	if strings.Contains(body, "PWA/web app manifests") {
		t.Fatal("embedded patterns description still carries repo-specific trigger keywords")
	}

	if err := cmdSkillGlobal(io.Discard, io.Discard, "sync", "", false, true); err != nil {
		t.Fatal(err)
	}
	libraryData, err := os.ReadFile(filepath.Join(librarySkillDir("patterns"), "SKILL.md"))
	if err != nil || string(libraryData) != body {
		t.Fatalf("managed patterns library payload not seeded: %v", err)
	}
	installed := false
	for _, target := range skillGlobalTargets() {
		if data, err := os.ReadFile(filepath.Join(target, "patterns", "SKILL.md")); err == nil && string(data) == body {
			installed = true
		}
	}
	if !installed {
		t.Fatal("managed patterns skill not installed in any user-level target")
	}
	if _, err := os.Lstat(filepath.Join(st.Root, ".devin", "skills", "patterns")); !os.IsNotExist(err) {
		t.Fatal("managed patterns installed into a repo target without a repo fork")
	}
	src := resolveSkill(st, loadConfig(st.Root), "patterns")
	if src.Kind != "library" || src.Dir != librarySkillDir("patterns") {
		t.Fatalf("managed patterns resolution = %#v, want library", src)
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "patterns"}); err == nil {
		t.Fatal("use patterns should reject an implicitly enabled managed skill")
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"unuse", "patterns"}); err == nil {
		t.Fatal("unuse patterns should reject an implicitly enabled managed skill")
	}

	writeRepoSkill(t, st, "patterns", simpleSkill("patterns", "repo patterns override"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	src = resolveSkill(st, loadConfig(st.Root), "patterns")
	if src.Kind != "repo" {
		t.Fatalf("repo patterns fork resolution = %q, want repo", src.Kind)
	}
	data, err := os.ReadFile(filepath.Join(st.Root, ".devin", "skills", "patterns", "SKILL.md"))
	if err != nil || !strings.Contains(string(data), "repo patterns override") {
		t.Fatalf("repo patterns fork not installed in repo target: %v", err)
	}
}

// FEAT-085: a user-created patterns library predating the managed reservation
// is ambiguous state. Sync may report it, but must not overwrite it silently.
func TestPatternsPreexistingDivergentLibrarySourcePreserved(t *testing.T) {
	globalSkillTestHome(t)
	writeLibrarySkill(t, "patterns", simpleSkill("patterns", "user-owned patterns skill"))
	before := string(readSkillTestFile(t, filepath.Join(librarySkillDir("patterns"), "SKILL.md")))

	var out bytes.Buffer
	err := cmdSkillGlobal(&out, io.Discard, "sync", "", false, true)
	if err == nil {
		t.Fatalf("expected ambiguous patterns source to block sync:\n%s", out.String())
	}
	if !strings.Contains(out.String(), librarySkillDir("patterns")) || !strings.Contains(out.String(), "ambiguous ownership") {
		t.Fatalf("ambiguous patterns source not reported:\n%s", out.String())
	}
	if got := string(readSkillTestFile(t, filepath.Join(librarySkillDir("patterns"), "SKILL.md"))); got != before {
		t.Fatal("global sync overwrote a divergent pre-existing patterns source")
	}
}

// FEAT-052: the vault view lists spec exactly once, as globally enabled.
func TestSpecSkillLibraryListsSpecOnceGlobal(t *testing.T) {
	st := setupRepo(t)
	var out bytes.Buffer
	if err := cmdSkillLibraryList(st, loadConfig(st.Root), &out); err != nil {
		t.Fatal(err)
	}
	for _, name := range managedGlobalSkillNames {
		count := 0
		for _, line := range strings.Split(out.String(), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), name+" ") {
				count++
				if !strings.Contains(line, "enabled (global)") {
					t.Fatalf("%s row is not globally enabled: %q\n%s", name, line, out.String())
				}
			}
		}
		if count != 1 {
			t.Fatalf("%s rows = %d, want 1:\n%s", name, count, out.String())
		}
	}
}

// TASK-010: global sync installs library-source links for globally-enabled
// skills; check --global inside a repo with a same-named repo-owned skill
// must accept that state — the library is canonical at global scope, and
// repo shadowing applies only to repo-scope installs.
func TestGlobalSyncCheckAgreeForRepoShadowedSkill(t *testing.T) {
	st := setupRepo(t)
	writeRepoSkill(t, st, "orbitskill", simpleSkill("orbitskill", "repo version"))
	writeLibrarySkill(t, "orbitskill", simpleSkill("orbitskill", "library version"))
	writeGlobalConfig(t, "agent: claude\nskills: [orbitskill]\n")

	if err := cmdSkillGlobal(io.Discard, io.Discard, "sync", "", false, true); err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	dst := filepath.Join(home, ".claude", "skills", "orbitskill")
	tg, err := os.Readlink(dst)
	if err != nil {
		t.Fatalf("global install is not a symlink: %v", err)
	}
	if tg != librarySkillDir("orbitskill") {
		t.Fatalf("global install links to %q, want library %q", tg, librarySkillDir("orbitskill"))
	}

	// the loop: before the fix, check --global rejected exactly the state
	// sync --global just wrote (it expected a link to the repo-owned source)
	var out bytes.Buffer
	if err := cmdCheckScoped(&out, io.Discard, checkGlobal); err != nil {
		t.Fatalf("check --global rejects the state sync --global wrote: %v\n%s", err, out.String())
	}
}

// TASK-010: spec skill diff of a global-scope skill must examine the real
// absolute install paths — filepath.Join(root, abs) silently prepends the
// repo root in Go, producing <repo>/home/... nonsense paths.
func TestSkillDiffGlobalScopePaths(t *testing.T) {
	st := setupRepo(t)
	writeRepoSkill(t, st, "orbitskill", simpleSkill("orbitskill", "repo version"))
	writeLibrarySkill(t, "orbitskill", simpleSkill("orbitskill", "library version"))
	writeGlobalConfig(t, "agent: claude\nskills: [orbitskill]\n")
	if err := cmdSkillGlobal(io.Discard, io.Discard, "sync", "", false, true); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := cmdSkill(&out, io.Discard, []string{"diff", "orbitskill"}); err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	want := filepath.Join(home, ".claude", "skills", "orbitskill")
	if !strings.Contains(out.String(), want) {
		t.Fatalf("diff output missing correct target %s:\n%s", want, out.String())
	}
	if mangled := filepath.Join(st.Root, want); strings.Contains(out.String(), mangled) {
		t.Fatalf("diff output contains root-prepended mangled path %s:\n%s", mangled, out.String())
	}
	if !strings.Contains(out.String(), "current") {
		t.Fatalf("diff should report current for the installed state:\n%s", out.String())
	}
}

func TestSyncRefreshesManagedCreationGuide(t *testing.T) {
	st := setupRepo(t)
	before := "# Custom instructions\n\nPreserve this paragraph.\n"
	after := "\n\n## Release instructions\n\nPreserve these too."
	writeFile(t, st, "AGENTS.md", before)
	var out bytes.Buffer
	sync := func() {
		t.Helper()
		if err := cmdSync(&out, io.Discard, nil); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(st.Root, "AGENTS.md"))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}

	sync()
	if got := read(); got != before+"\n"+specGuideBlock || !strings.Contains(out.String(), "AGENTS.md") {
		t.Fatalf("guide was not appended or reported:\n%s\n%s", got, &out)
	}
	writeFile(t, st, "AGENTS.md", before+specGuideStart+"\nold guide\n"+specGuideEnd+after)
	sync()
	want := before + strings.TrimSuffix(specGuideBlock, "\n") + after
	if got := read(); got != want {
		t.Fatalf("refresh changed surrounding text:\n%s", got)
	}
	out.Reset()
	sync()
	if got := read(); got != want || strings.Contains(out.String(), "AGENTS.md") {
		t.Fatalf("unchanged guide was rewritten:\n%s\n%s", got, &out)
	}
}

func TestSyncAllRegisteredRepositories(t *testing.T) {
	st := setupRepo(t)
	bad := Store{Root: filepath.Join(t.TempDir(), "malformed repo")}
	good := Store{Root: filepath.Join(t.TempDir(), "other repo")}
	for _, repo := range []Store{bad, good} {
		writeFile(t, repo, ".spec/config.yml", "")
		registerRepo(repo.Root)
	}
	stale := filepath.Join(t.TempDir(), "removed repo")
	if err := os.MkdirAll(filepath.Join(stale, configDir), 0o755); err != nil {
		t.Fatal(err)
	}
	registerRepo(stale)
	if err := os.Remove(filepath.Join(stale, configDir)); err != nil {
		t.Fatal(err)
	}
	const malformed = "# Custom\n\n" + specGuideStart + "\n"
	writeFile(t, bad, "AGENTS.md", malformed)
	writeFile(t, good, "AGENTS.md", "# Existing instructions")
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(st.Root); err != nil {
			t.Error(err)
		}
	})

	var out, errOut bytes.Buffer
	err := cmdSync(&out, &errOut, []string{"--all-repos"})
	if err == nil || !strings.Contains(err.Error(), "1 of 3") ||
		!strings.Contains(errOut.String(), bad.Root) {
		t.Fatalf("expected one reported failure: %v\n%s", err, &errOut)
	}
	raw, err := os.ReadFile(filepath.Join(good.Root, "AGENTS.md"))
	if err != nil || string(raw) != "# Existing instructions\n\n"+specGuideBlock ||
		!strings.Contains(out.String(), filepath.Join(good.Root, "AGENTS.md")) {
		t.Fatalf("bulk sync did not update and report the next repo: %v\n%s\n%s", err, raw, &out)
	}
	if raw, err := os.ReadFile(filepath.Join(bad.Root, "AGENTS.md")); err != nil || string(raw) != malformed {
		t.Fatalf("malformed guide was changed: %v\n%s", err, raw)
	}
	if err := cmdSync(io.Discard, io.Discard, []string{"--all-repos", "--global"}); err == nil {
		t.Fatal("expected incompatible options to fail")
	}
}
