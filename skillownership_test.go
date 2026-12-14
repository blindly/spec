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
	for _, name := range []string{"spec-ready", "patterns"} {
		for _, form := range []string{"link", "copy"} {
			t.Run(name+"/"+form, func(t *testing.T) {
				target := globalSkillTestHome(t)
				dst := filepath.Join(target, name)
				if form == "link" {
					probe := filepath.Join(target, "probe")
					skillTestSymlink(t, "test", probe)
					if err := os.Remove(probe); err != nil {
						t.Fatal(err)
					}
				}
				runGlobalSkillTestSync(t, func(path string) bool { return path == dst && form == "copy" })
				inv, raw := readSkillTestInventory(t)
				if got := inv.Installs[dst]; got.Form != form || got.Scope != "global" || got.Name != name || got.Identity == "" {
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
				if inv.Installs[dst].Form != form || !contains(configFileSkills(globalConfigPath()), name) {
					t.Fatal("repair did not restore the recorded form and legacy enablement")
				}
			})
		}
	}
}

func TestNewManagedSkillMigrationAfterInventoryAdoptsExactInstall(t *testing.T) {
	for _, form := range []string{"link", "copy"} {
		t.Run(form, func(t *testing.T) {
			target := globalSkillTestHome(t)
			empty := skillInventory{Format: skillInventoryFormat, Sources: map[string]managedSkillProof{}, Installs: map[string]skillInstallProof{}}
			if err := saveSkillInventory(empty, nil); err != nil {
				t.Fatal(err)
			}
			files, err := embeddedSkillFiles("patterns")
			if err != nil {
				t.Fatal(err)
			}
			if err := writeSkillFiles(librarySkillDir("patterns"), files); err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(target, "patterns")
			if form == "link" {
				skillTestSymlink(t, librarySkillDir("patterns"), dst)
			} else if err := writeSkillFiles(dst, files); err != nil {
				t.Fatal(err)
			}
			before := skillTestLstat(t, dst)

			var out bytes.Buffer
			if err := cmdSkillGlobal(&out, io.Discard, "sync", "", false, true); err != nil {
				t.Fatalf("exact pre-existing patterns install should migrate: %v\n%s", err, &out)
			}
			inv, _ := readSkillTestInventory(t)
			if got := inv.Installs[dst]; got.Form != form || got.Name != "patterns" || got.Scope != "global" {
				t.Fatalf("patterns install was not adopted as %s: %+v", form, got)
			}
			if !os.SameFile(before, skillTestLstat(t, dst)) {
				t.Fatal("migration changed the form of an exact pre-existing install")
			}
		})
	}
}

func TestNewManagedSkillMigrationAfterInventoryRejectsDivergentInstall(t *testing.T) {
	for _, form := range []string{"link", "copy"} {
		t.Run(form, func(t *testing.T) {
			target := globalSkillTestHome(t)
			empty := skillInventory{Format: skillInventoryFormat, Sources: map[string]managedSkillProof{}, Installs: map[string]skillInstallProof{}}
			if err := saveSkillInventory(empty, nil); err != nil {
				t.Fatal(err)
			}
			files, err := embeddedSkillFiles("patterns")
			if err != nil {
				t.Fatal(err)
			}
			if err := writeSkillFiles(librarySkillDir("patterns"), files); err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(target, "patterns")
			if form == "link" {
				userOwned := filepath.Join(t.TempDir(), "user-patterns")
				writeSkillAt(t, userOwned, "user-owned patterns skill")
				skillTestSymlink(t, userOwned, dst)
			} else {
				writeSkillAt(t, dst, "user-owned patterns skill")
			}
			before := skillTestLstat(t, dst)

			var out bytes.Buffer
			err = cmdSkillGlobal(&out, io.Discard, "sync", "", false, true)
			if err == nil {
				t.Fatalf("divergent pre-existing patterns install should block sync:\n%s", &out)
			}
			if !strings.Contains(out.String(), dst) || !strings.Contains(out.String(), "ownership cannot be verified") {
				t.Fatalf("divergent install not reported as unverifiable:\n%s", &out)
			}
			inv, _ := readSkillTestInventory(t)
			if _, recorded := inv.Installs[dst]; recorded {
				t.Fatal("inventory claimed ownership of a divergent install")
			}
			if !os.SameFile(before, skillTestLstat(t, dst)) {
				t.Fatal("sync replaced or removed a divergent pre-existing install")
			}
		})
	}
}

func TestSkillOwnershipIgnoresIndependentLocalInstalls(t *testing.T) {
	globalSkillTestHome(t)
	writeGlobalConfig(t, "agent: codex\n")
	target := skillGlobalTargets()[0]
	home, _ := os.UserHomeDir()
	inactive := filepath.Join(home, agentGlobalSkillDirs["claude"], "guidelines")
	active := filepath.Join(target, "guidelines")
	writeLibrarySkill(t, "guidelines", map[string]string{"SKILL.md": "library payload"})
	// Even an exact library copy is local when spec has not enabled or recorded it.
	writeSkillAt(t, active, "library payload")
	writeSkillAt(t, inactive, "Claude-only guidance")
	beforeActive, beforeInactive := skillTestLstat(t, active), skillTestLstat(t, inactive)

	var out bytes.Buffer
	for i := 0; i < 2; i++ {
		if err := cmdSync(&out, io.Discard, []string{"--global", "--quiet"}); err != nil || out.Len() != 0 {
			t.Fatalf("global sync should ignore local installs: %v\n%s", err, &out)
		}
		if err := cmdCheckArgs(&out, io.Discard, []string{"--global"}); err != nil || strings.TrimSpace(out.String()) != "OK  check passed" {
			t.Fatalf("global check should ignore local installs: %v\n%s", err, &out)
		}
		out.Reset()
	}
	assertSkillTestAbsent(t, filepath.Join(filepath.Dir(inactive), "spec"))
	if err := cmdSkill(&out, io.Discard, []string{"use", "guidelines", "--global", "--quiet"}); err == nil ||
		!strings.Contains(out.String(), active+": unknown or unexpected install") || strings.Contains(out.String(), inactive) {
		t.Fatalf("enablement should report only the desired-path conflict: %v\n%s", err, &out)
	}
	out.Reset()
	if err := cmdCheckArgs(&out, io.Discard, []string{"--global"}); err == nil ||
		!strings.Contains(out.String(), active+": unknown or unexpected install") || strings.Contains(out.String(), inactive) {
		t.Fatalf("global check should report only the desired-path conflict: %v\n%s", err, &out)
	}
	inv, _ := readSkillTestInventory(t)
	for _, path := range []string{active, inactive} {
		if _, recorded := inv.Installs[path]; recorded {
			t.Fatalf("claimed ownership of %s", path)
		}
	}
	if !os.SameFile(beforeActive, skillTestLstat(t, active)) || !os.SameFile(beforeInactive, skillTestLstat(t, inactive)) ||
		string(readSkillTestFile(t, filepath.Join(active, "SKILL.md"))) != "library payload" ||
		string(readSkillTestFile(t, filepath.Join(inactive, "SKILL.md"))) != "Claude-only guidance" {
		t.Fatal("a local install was modified")
	}
}

func TestSkillOwnershipDoesNotResolveInactiveTarget(t *testing.T) {
	globalSkillTestHome(t)
	writeGlobalConfig(t, "agent: codex\n")
	home, _ := os.UserHomeDir()
	inactive := filepath.Join(home, agentGlobalSkillDirs["claude"])
	// Resolving this dangling target would produce a finding if it were active.
	skillTestSymlink(t, filepath.Join(home, "absent"), inactive)
	var out bytes.Buffer
	if err := cmdSync(&out, io.Discard, []string{"--global", "--quiet"}); err != nil || out.Len() != 0 {
		t.Fatalf("global sync inspected an inactive target: %v\n%s", err, &out)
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
	unknown := filepath.Join(custom, "untracked")
	skillTestSymlink(t, librarySkillDir("untracked"), unknown) // unrecorded exact library link in a former target
	before, _ := readSkillTestInventory(t)
	writeGlobalConfig(t, "skill_global_targets: ["+target+"]\nskills: [unrelated]\n")
	var out bytes.Buffer
	if err := cmdCheckArgs(&out, io.Discard, []string{"--global"}); err == nil {
		t.Fatal("check should report obsolete and changed installs in a former target")
	}
	for path, finding := range map[string]string{
		filepath.Join(custom, "old-link"): "obsolete verified managed install",
		filepath.Join(custom, "old-copy"): "obsolete verified managed install",
		changed:                           "stale or locally changed copy",
		redirected:                        "unknown or unexpected install",
	} {
		if !strings.Contains(out.String(), path+": "+finding) {
			t.Fatalf("missing finding for %s:\n%s", path, &out)
		}
		skillTestLstat(t, path) // check is read-only
	}
	if strings.Contains(out.String(), unknown) {
		t.Fatalf("check reported an unrecorded path:\n%s", &out)
	}
	out.Reset()
	if err := cmdSync(&out, io.Discard, []string{"--global", "--force", "--quiet"}); err == nil {
		t.Fatal("sync should report blocked cleanup")
	}
	inv, _ := readSkillTestInventory(t)
	for _, name := range []string{"old-link", "old-copy"} {
		dst := filepath.Join(custom, name)
		assertSkillTestAbsent(t, dst)
		if _, recorded := inv.Installs[dst]; recorded {
			t.Fatalf("obsolete install record kept for %s", dst)
		}
	}
	for _, dst := range []string{changed, redirected} {
		skillTestLstat(t, dst)
		if !strings.Contains(out.String(), dst) || inv.Installs[dst] != before.Installs[dst] {
			t.Fatalf("finding missing or inventory changed for %s:\n%s", dst, &out)
		}
	}
	if link, err := os.Readlink(unknown); err != nil || link != librarySkillDir("untracked") || strings.Contains(out.String(), unknown) {
		t.Fatalf("sync reported or changed an unrecorded path: %q, %v\n%s", link, err, &out)
	}
	if !strings.Contains(string(readSkillTestFile(t, filepath.Join(override, "SKILL.md"))), "repo override") ||
		!isDir(filepath.Join(target, "unrelated")) || string(readSkillTestFile(t, filepath.Join(changed, "SKILL.md"))) != "local edit" {
		t.Fatal("repo override or local edit changed, or unrelated install was blocked")
	}
}

func TestSkillOwnershipMigration(t *testing.T) {
	target := globalSkillTestHome(t)
	writeGlobalConfig(t, "agent: claude\nskills: [extra]\n")
	for _, name := range []string{"spec", "spec-ready", "patterns"} {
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
	local := filepath.Join(target, "local")
	writeLibrarySkill(t, "local", map[string]string{"SKILL.md": "matching but not enabled"})
	writeSkillAt(t, local, "matching but not enabled")
	beforeLocal := skillTestLstat(t, local)
	beforeLink, beforeCopy := skillTestLstat(t, link), skillTestLstat(t, copyPath)
	for i := 0; i < 2; i++ {
		var out bytes.Buffer
		if err := cmdSkillGlobal(&out, io.Discard, "sync", "", true, true); err == nil ||
			!strings.Contains(out.String(), conflict) || !strings.Contains(out.String(), "inspect") || strings.Contains(out.String(), local) {
			t.Fatalf("expected a finding only for the desired-path conflict: %v\n%s", err, &out)
		}
		inv, _ := readSkillTestInventory(t)
		if inv.Installs[link].Form != "link" || inv.Installs[copyPath].Form != "copy" ||
			inv.Installs[conflict].Scope != "" || inv.Installs[local].Scope != "" {
			t.Fatalf("wrong migration inventory: %+v", inv.Installs)
		}
		if !os.SameFile(beforeLink, skillTestLstat(t, link)) || !os.SameFile(beforeCopy, skillTestLstat(t, copyPath)) ||
			!os.SameFile(beforeLocal, skillTestLstat(t, local)) ||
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
	// Keep the updater's repository sync away from the development checkout.
	setupRepo(t)
	writeGlobalConfig(t, "agent: codex\n")
	target := skillGlobalTargets()[0]
	runGlobalSkillTestSync(t, func(string) bool { return true })
	home, _ := os.UserHomeDir()
	locals := map[string]string{
		filepath.Join(home, agentGlobalSkillDirs["claude"], "guidelines"): "Claude guidance",
		filepath.Join(target, "review"):                                   "unenabled review skill",
	}
	writeLibrarySkill(t, "review", map[string]string{"SKILL.md": "unenabled review skill"})
	for path, body := range locals {
		writeSkillAt(t, path, body)
	}
	var out, stderr bytes.Buffer
	for _, verbose := range []bool{false, false, true} {
		resyncAfterUpdate(bin, &out, &stderr, verbose)
		if stderr.Len() != 0 || (!verbose && out.Len() != 0) || strings.Contains(out.String(), "WARN") {
			t.Fatalf("update emitted a finding for local skills:\n%s\n%s", &out, &stderr)
		}
		for path, body := range locals {
			if strings.Contains(out.String(), path) || string(readSkillTestFile(t, filepath.Join(path, "SKILL.md"))) != body {
				t.Fatalf("update reported or changed %s:\n%s", path, &out)
			}
		}
		out.Reset()
	}
	dst := filepath.Join(target, "spec-ready")
	before := skillTestLstat(t, dst)
	data := []byte(`{"format":2}`)
	if err := os.WriteFile(skillInventoryPath(), data, 0o600); err != nil {
		t.Fatal(err)
	}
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
	inv.Sources[name] = managedSkillProof{Stamp: "9999.26.12-build-071111", Digest: embeddedSkillDigest(oldFiles)}
	if err := saveSkillInventory(inv, raw); err != nil {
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
	inv.Sources[name] = managedSkillProof{Stamp: "0.01.01-build-010000", Digest: embeddedSkillDigest(oldFiles)}
	if err := saveSkillInventory(inv, raw); err != nil {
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
	inv.Sources["future"] = managedSkillProof{Stamp: skillStamp(), Digest: digest}
	if err := saveSkillInventory(inv, raw); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(target, "future")
	before := skillTestLstat(t, dst)
	writeGlobalConfig(t, "agent: codex\n") // inactive target and no longer enabled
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
