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

func globalSkillTestHome(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setHome(t, filepath.Join(dir, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg"))
	writeGlobalConfig(t, "agent: claude\n")
	return skillGlobalTargets()[0]
}

func readSkillTestFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func readSkillTestInventory(t *testing.T) (skillInventory, []byte) {
	t.Helper()
	inv, raw, err := loadSkillInventory()
	if err != nil || raw == nil {
		t.Fatalf("load inventory: %v (found=%t)", err, raw != nil)
	}
	return inv, raw
}

func skillTestLstat(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func skillTestSymlink(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(src, dst); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlinks unavailable: %v", err)
		}
		t.Fatal(err)
	}
}

func runGlobalSkillTestSync(t *testing.T, wantCopy func(dst string) bool) {
	t.Helper()
	var out bytes.Buffer
	n, err := reconcileGlobalSkills(&out, true, true, "", func(src, dst string) error {
		if wantCopy(dst) {
			return os.ErrPermission // exercise the real link-to-copy fallback
		}
		return os.Symlink(src, dst)
	})
	if err != nil || n != 0 {
		t.Fatalf("sync = (%d, %v)\n%s", n, err, &out)
	}
}

func assertSkillTestAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s: expected not to exist, got %v", path, err)
	}
}

func TestSkillLegacyPruningProtection(t *testing.T) {
	for _, form := range []string{"link", "copy"} {
		t.Run(form, func(t *testing.T) {
			target := globalSkillTestHome(t)
			dst := filepath.Join(target, "spec-ready")
			if form == "link" {
				probe := filepath.Join(target, "probe")
				skillTestSymlink(t, "test", probe)
				if err := os.Remove(probe); err != nil {
					t.Fatal(err)
				}
			}
			runGlobalSkillTestSync(t, func(path string) bool { return path == dst && form == "copy" })
			inv, raw := readSkillTestInventory(t)
			if got := inv.Installs[dst]; got.Form != form || got.Scope != "global" || got.Name != "spec-ready" || got.Identity == "" {
				t.Fatalf("install record: %+v", got)
			}
			original := skillTestLstat(t, dst)
			metadata := skillTestLstat(t, skillInventoryPath())
			prune := func(skills []string) {
				t.Helper()
				if err := preFEAT070PruneSkillTargets(Store{}, []string{target}, []string{target},
					stringSet(unionStrings([]string{"spec"}, skills)), true, io.Discard); err != nil {
					t.Fatal(err)
				}
			}
			// Exercise the resolved-set guard with the config the new sync wrote.
			prune(configFileSkills(globalConfigPath()))
			if !os.SameFile(original, skillTestLstat(t, dst)) {
				t.Fatal("legacy pruning replaced the protected install")
			}
			runGlobalSkillTestSync(t, func(string) bool { return false })
			if !os.SameFile(original, skillTestLstat(t, dst)) || !bytes.Equal(raw, readSkillTestFile(t, skillInventoryPath())) ||
				!os.SameFile(metadata, skillTestLstat(t, skillInventoryPath())) {
				t.Fatal("legacy pruning or repeated sync replaced an unchanged install or inventory")
			}
			// Negative control: without the compatibility entry the same old
			// code removes both forms. A compatible sync repairs that damage.
			writeGlobalConfig(t, "agent: claude\n")
			prune(configFileSkills(globalConfigPath()))
			assertSkillTestAbsent(t, dst)
			runGlobalSkillTestSync(t, func(string) bool { return false })
			inv, _ = readSkillTestInventory(t)
			if inv.Installs[dst].Form != form || !contains(configFileSkills(globalConfigPath()), "spec-ready") {
				t.Fatal("repair did not restore the recorded form and legacy enablement")
			}
		})
	}
}

func TestSkillOwnershipPrunesOnlyVerifiedGlobalInstalls(t *testing.T) {
	st := setupRepo(t)
	custom := filepath.Join(st.Root, "custom-target")
	target := filepath.Join(st.Root, "other-target")
	writeGlobalConfig(t, "skill_global_targets: ["+custom+"]\nskills: [old-link, old-copy, changed, redirected]\n")
	for _, name := range []string{"old-link", "old-copy", "changed", "redirected", "unrelated", "untracked"} {
		writeLibrarySkill(t, name, simpleSkill(name, "library"))
	}
	probe := filepath.Join(custom, "probe")
	skillTestSymlink(t, "probe-target", probe)
	if err := os.Remove(probe); err != nil {
		t.Fatal(err)
	}
	runGlobalSkillTestSync(t, func(path string) bool { return filepath.Base(path) == "old-copy" || filepath.Base(path) == "changed" })
	override := filepath.Join(st.Root, ".devin", "skills", "old-link")
	writeRepoSkill(t, st, "old-link", simpleSkill("old-link", "repo override"))
	if err := cmdSync(io.Discard, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	changed := filepath.Join(custom, "changed")
	writeSkillAt(t, changed, "local edit")
	redirected := filepath.Join(custom, "redirected")
	if err := os.Remove(redirected); err != nil {
		t.Fatal(err)
	}
	skillTestSymlink(t, librarySkillDir("unrelated"), redirected)
	unknown := filepath.Join(target, "untracked")
	skillTestSymlink(t, librarySkillDir("untracked"), unknown) // unrecorded exact library link
	writeGlobalConfig(t, "skill_global_targets: ["+target+"]\nskills: [unrelated]\n")
	var out bytes.Buffer
	if err := cmdSync(&out, io.Discard, []string{"--global", "--force", "--quiet"}); err == nil {
		t.Fatal("sync should report blocked cleanup")
	}
	for _, name := range []string{"old-link", "old-copy"} {
		assertSkillTestAbsent(t, filepath.Join(custom, name))
	}
	for _, dst := range []string{changed, redirected, unknown} {
		skillTestLstat(t, dst)
		if !strings.Contains(out.String(), dst) {
			t.Fatalf("finding missing path %s:\n%s", dst, &out)
		}
	}
	if !strings.Contains(string(readSkillTestFile(t, filepath.Join(override, "SKILL.md"))), "repo override") ||
		!isDir(filepath.Join(target, "unrelated")) || string(readSkillTestFile(t, filepath.Join(changed, "SKILL.md"))) != "local edit" {
		t.Fatal("repo override or local edit changed, or unrelated install was blocked")
	}
}

func TestSkillOwnershipMigration(t *testing.T) {
	target := globalSkillTestHome(t)
	writeGlobalConfig(t, "agent: claude\nskills: [extra]\n")
	for _, name := range []string{"spec", "spec-ready"} {
		files, err := embeddedSkillFiles(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeSkillFiles(librarySkillDir(name), files); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(target, "spec")
	skillTestSymlink(t, librarySkillDir("spec"), link)
	copyPath := filepath.Join(target, "spec-ready")
	files, _ := embeddedSkillFiles("spec-ready")
	if err := writeSkillFiles(copyPath, files); err != nil {
		t.Fatal(err)
	}
	conflict := filepath.Join(target, "extra")
	writeLibrarySkill(t, "extra", simpleSkill("extra", "from library"))
	writeSkillAt(t, conflict, "independent install")
	beforeLink, beforeCopy := skillTestLstat(t, link), skillTestLstat(t, copyPath)
	for i := 0; i < 2; i++ {
		var out bytes.Buffer
		if err := cmdSkillGlobal(&out, io.Discard, "sync", "", true, true); err == nil ||
			!strings.Contains(out.String(), conflict) || !strings.Contains(out.String(), "inspect") {
			t.Fatalf("ambiguous install not reported: %v\n%s", err, &out)
		}
		inv, _ := readSkillTestInventory(t)
		if inv.Installs[link].Form != "link" || inv.Installs[copyPath].Form != "copy" || inv.Installs[conflict].Scope != "" {
			t.Fatalf("wrong migration inventory: %+v", inv.Installs)
		}
		if !os.SameFile(beforeLink, skillTestLstat(t, link)) || !os.SameFile(beforeCopy, skillTestLstat(t, copyPath)) ||
			string(readSkillTestFile(t, filepath.Join(conflict, "SKILL.md"))) != "independent install" {
			t.Fatal("sync changed an install during migration")
		}
	}
}

func TestSkillOwnershipBlocksUnsupportedInventory(t *testing.T) {
	for reason, data := range map[string]string{
		"unsupported": `{"format":2,"unknown_future_records":{"spec-ready":true}}`,
		"malformed":   `{"format":1,`,
		"unrecognized": `{"format":1,"operational_sources":{},"installs":{"/example/name":{"scope":"global",` +
			`"name":"name","form":"future","identity":"opaque"}}}`,
	} {
		t.Run(reason, func(t *testing.T) {
			st := setupRepo(t)
			target := skillGlobalTargets()[0]
			source := filepath.Join(librarySkillDir("spec-ready"), "SKILL.md")
			dst := filepath.Join(target, "spec-ready")
			before := skillTestLstat(t, dst)
			writeSkillAt(t, librarySkillDir("spec-ready"), "different version")
			missing := filepath.Join(target, "spec")
			if err := os.RemoveAll(missing); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(skillInventoryPath(), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, operation := range [][]string{{"sync", "--global", "--force"}, {"skill", "update", "--global", "--force"}, {"check", "--global"}, {"check"}} {
				var out bytes.Buffer
				var err error
				switch operation[0] {
				case "sync":
					err = cmdSync(&out, io.Discard, operation[1:])
				case "skill":
					err = cmdSkill(&out, io.Discard, operation[1:])
				case "check":
					err = cmdCheckArgs(&out, io.Discard, operation[1:])
				}
				if err == nil || !strings.Contains(out.String(), reason) || !strings.Contains(out.String(), dst) ||
					!strings.Contains(out.String(), filepath.Dir(source)) || !strings.Contains(out.String(), skillInventoryPath()) {
					t.Fatalf("%v = %v\n%s", operation, err, &out)
				}
				if reason == "unsupported" && !strings.Contains(out.String(), "upgrade") {
					t.Fatal("unsupported format did not suggest an upgrade")
				}
			}
			var out bytes.Buffer
			if err := cmdCheckArgs(&out, io.Discard, []string{"--repo"}); err != nil || strings.Contains(out.String(), skillInventoryPath()) {
				t.Fatalf("repo check audited global state: %v\n%s", err, &out)
			}
			writeRepoSkill(t, st, "spec-ready", simpleSkill("spec-ready", "repo only"))
			if err := cmdSync(io.Discard, io.Discard, nil); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(readSkillTestFile(t, skillInventoryPath()), []byte(data)) || !os.SameFile(before, skillTestLstat(t, dst)) ||
				string(readSkillTestFile(t, source)) != "different version" || !isDir(filepath.Join(st.Root, ".claude", "skills", "spec-ready")) {
				t.Fatal("global state changed or independently understood repo work skipped")
			}
			assertSkillTestAbsent(t, missing)
		})
	}
}

func TestSkillOwnershipAuditAndDetach(t *testing.T) {
	setupRepo(t)
	writeLibrarySkill(t, "detach", simpleSkill("detach", "v1"))
	if err := cmdSkillGlobal(io.Discard, io.Discard, "use", "detach", false, true); err != nil {
		t.Fatal(err)
	}
	target := skillGlobalTargets()[0]
	dst := filepath.Join(target, "detach")
	if err := os.RemoveAll(dst); err != nil {
		t.Fatal(err)
	}
	writeSkillAt(t, dst, "local replacement")
	var out bytes.Buffer
	if err := cmdSkillGlobal(&out, io.Discard, "unuse", "detach", true, true); err == nil ||
		!strings.Contains(out.String(), dst) || strings.Contains(out.String(), "no longer managed") || !contains(configFileSkills(globalConfigPath()), "detach") {
		t.Fatalf("unsafe detach claimed success: %v\n%s", err, &out)
	}
	missing := filepath.Join(target, "spec-ready")
	if err := os.RemoveAll(missing); err != nil {
		t.Fatal(err)
	}
	_, raw := readSkillTestInventory(t)
	config := readSkillTestFile(t, globalConfigPath())
	for _, args := range [][]string{{"--global"}, {}} {
		out.Reset()
		if err := cmdCheckArgs(&out, io.Discard, args); err == nil || !strings.Contains(out.String(), missing+": missing") ||
			!strings.Contains(out.String(), "compatible binary to repair") || !strings.Contains(out.String(), dst) || !strings.Contains(out.String(), "inspect") {
			t.Fatalf("audit missing repair/ownership guidance: %v\n%s", err, &out)
		}
		assertSkillTestAbsent(t, missing)
		if !bytes.Equal(raw, readSkillTestFile(t, skillInventoryPath())) || !bytes.Equal(config, readSkillTestFile(t, globalConfigPath())) ||
			string(readSkillTestFile(t, filepath.Join(dst, "SKILL.md"))) != "local replacement" {
			t.Fatal("audit wrote files")
		}
	}
}

func TestSkillOwnershipPostUpdateResync(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "spec")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if data, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, data)
	}
	target := globalSkillTestHome(t)
	runGlobalSkillTestSync(t, func(string) bool { return true })
	dst := filepath.Join(target, "spec-ready")
	before := skillTestLstat(t, dst)
	data := []byte(`{"format":2}`)
	if err := os.WriteFile(skillInventoryPath(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	resyncAfterUpdate(bin, &out, &stderr, false)
	if !strings.Contains(out.String(), "unsupported skill metadata") || !strings.Contains(out.String(), dst) ||
		!strings.Contains(stderr.String(), "did not fully sync") || !bytes.Equal(readSkillTestFile(t, skillInventoryPath()), data) ||
		!os.SameFile(before, skillTestLstat(t, dst)) {
		t.Fatalf("update did not preserve or diagnose unsupported state:\n%s\n%s", &out, &stderr)
	}
}

func TestSkillOwnershipProtectsNewerPayloadAndRefreshesOlder(t *testing.T) {
	target := globalSkillTestHome(t)
	runGlobalSkillTestSync(t, func(string) bool { return true })
	inv, raw := readSkillTestInventory(t)
	const name = "spec-ready"
	src, dst := librarySkillDir(name), filepath.Join(target, name)
	oldFiles := map[string][]byte{"SKILL.md": []byte("versioned payload")}
	if err := writeSkillFiles(src, oldFiles); err != nil {
		t.Fatal(err)
	}
	if err := writeSkillFiles(dst, oldFiles); err != nil {
		t.Fatal(err)
	}
	proof, err := measureSkillInstall(dst, name)
	if err != nil {
		t.Fatal(err)
	}
	inv.Installs[dst] = proof
	inv.Sources[name] = managedSkillProof{"9999.26.12-build-071111", embeddedSkillDigest(oldFiles)}
	if err := inv.save(raw); err != nil {
		t.Fatal(err)
	}
	writeLibrarySkill(t, "other", simpleSkill("other", "works"))
	writeGlobalConfig(t, "agent: claude\nskills: [spec-ready, other]\n")
	var out bytes.Buffer
	if err := cmdSkillGlobal(&out, io.Discard, "update", "", true, true); err == nil || !strings.Contains(out.String(), "upgrade this binary") ||
		!strings.Contains(out.String(), dst) || !isDir(filepath.Join(target, "other")) {
		t.Fatalf("newer payload not isolated: %v\n%s", err, &out)
	}
	for _, dir := range []string{src, dst} {
		if got := readSkillTestFile(t, filepath.Join(dir, "SKILL.md")); !bytes.Equal(got, oldFiles["SKILL.md"]) {
			t.Fatalf("newer payload changed at %s", dir)
		}
	}
	inv, raw = readSkillTestInventory(t)
	inv.Sources[name] = managedSkillProof{"0.01.01-build-010000", embeddedSkillDigest(oldFiles)}
	if err := inv.save(raw); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := cmdCheckScoped(&out, io.Discard, checkGlobal); err == nil || !strings.Contains(out.String(), dst+": stale verified managed copy") {
		t.Fatalf("audit did not report a verified stale copy: %v\n%s", err, &out)
	}
	runGlobalSkillTestSync(t, func(string) bool { return false })
	embedded, _ := embeddedSkillFiles(name)
	inv, _ = readSkillTestInventory(t)
	if inv.Installs[dst].Form != "copy" || !bytes.Equal(readSkillTestFile(t, filepath.Join(dst, "SKILL.md")), embedded["SKILL.md"]) ||
		inv.Sources[name].Stamp != skillStamp() {
		t.Fatal("compatible newer sync did not refresh the unchanged old copy and source")
	}
}

func TestSkillOwnershipPreservesUnrecognizedOperationalSkill(t *testing.T) {
	target := globalSkillTestHome(t)
	writeGlobalConfig(t, "agent: claude\nskills: [future]\n")
	writeLibrarySkill(t, "future", simpleSkill("future", "new binary version"))
	runGlobalSkillTestSync(t, func(string) bool { return true })
	inv, raw := readSkillTestInventory(t)
	_, digest, err := inspectSkillTree(librarySkillDir("future"), false)
	if err != nil {
		t.Fatal(err)
	}
	inv.Sources["future"] = managedSkillProof{skillStamp(), digest}
	if err := inv.save(raw); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(target, "future")
	before := skillTestLstat(t, dst)
	writeGlobalConfig(t, "agent: claude\n") // not desired by this binary
	var out bytes.Buffer
	if err := cmdSkillGlobal(&out, io.Discard, "sync", "", true, true); err == nil ||
		!strings.Contains(out.String(), dst) || !strings.Contains(out.String(), "unrecognized operational skill") {
		t.Fatalf("unrecognized operational state not diagnosed: %v\n%s", err, &out)
	}
	got, _ := readSkillTestInventory(t)
	if got.Sources["future"] != inv.Sources["future"] || got.Installs[dst] != inv.Installs[dst] ||
		!os.SameFile(before, skillTestLstat(t, dst)) {
		t.Fatal("unrecognized operational state was changed")
	}
}

func TestSkillOwnershipRepoTargetCannotReplaceGlobalInstall(t *testing.T) {
	st := setupRepo(t)
	custom := filepath.Join(st.Root, "custom-global")
	writeGlobalConfig(t, "skill_global_targets: ["+custom+"]\n")
	runGlobalSkillTestSync(t, func(string) bool { return true })
	// Simulate a former custom global target. Scope must still be protected
	// by its record even when it is absent from global configuration.
	writeGlobalConfig(t, "agent: claude\n")
	writeFile(t, st, ".spec/config.yml", "skill_targets: [custom-global]\n")
	writeRepoSkill(t, st, "spec-ready", simpleSkill("spec-ready", "repo override"))
	before := skillTestLstat(t, filepath.Join(custom, "spec-ready"))
	var out bytes.Buffer
	if err := cmdSync(&out, io.Discard, []string{"--force"}); err == nil || !strings.Contains(out.String(), "overlaps user-level skill state") {
		t.Fatalf("scope collision not reported: %v\n%s", err, &out)
	}
	if !os.SameFile(before, skillTestLstat(t, filepath.Join(custom, "spec-ready"))) {
		t.Fatal("repo force sync replaced a formerly active user-level install")
	}
}
