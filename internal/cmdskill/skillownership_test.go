package cmdskill

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
)

func globalSkillTestHome(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	testutil.SetHome(t, filepath.Join(dir, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg"))
	testutil.WriteGlobalConfig(t, "agent: claude\n")
	return SkillGlobalTargets()[0]
}

// TASK-040: bytes matching the recorded digest prove spec owns the source,
// so refresh cannot depend on the writer stamp ordering against the running
// binary. Only a recorded *newer* stamp keeps protecting newer content;
// digests matching neither record stay ambiguous.
func TestManagedSkillSourceOwnershipStampCases(t *testing.T) {
	src := filepath.Join(t.TempDir(), "spec")
	content := testutil.SimpleSkill("spec", "spec-written but unstamped")
	files := map[string][]byte{"SKILL.md": []byte(content["SKILL.md"])}
	if err := WriteSkillFiles(src, files); err != nil {
		t.Fatal(err)
	}
	_, digest, err := inspectSkillTree(src, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name            string
		prior           managedSkillProof
		recorded        bool
		wantBlockedText string
	}{
		{"unversioned writer stamp refreshes", managedSkillProof{Stamp: "", Digest: digest}, true, ""},
		{"dev writer stamp refreshes", managedSkillProof{Stamp: "dev", Digest: digest}, true, ""},
		{"older writer stamp refreshes", managedSkillProof{Stamp: "1.26.01-build-010101", Digest: digest}, true, ""},
		{"newer writer stamp blocks as newer payload", managedSkillProof{Stamp: "9.99.99-build-999999", Digest: digest}, true, "upgrade this binary"},
		{"divergent recorded digest stays ambiguous", managedSkillProof{Stamp: "1.26.01-build-010101", Digest: strings.Repeat("0", 64)}, true, "ambiguous"},
		{"unrecorded divergent source stays ambiguous", managedSkillProof{Digest: digest}, false, "ambiguous"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, refresh, _, blocked, err := planManagedSkillSource("spec", src, digest, nil, tc.prior, tc.recorded, false)
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantBlockedText == "" {
				if blocked != "" || !refresh {
					t.Fatalf("blocked=%q refresh=%t, want unblocked refresh", blocked, refresh)
				}
				return
			}
			if !strings.Contains(blocked, tc.wantBlockedText) {
				t.Fatalf("blocked = %q, want substring %q", blocked, tc.wantBlockedText)
			}
		})
	}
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
	for _, name := range []string{"spec-ready", "patterns", "red-team"} {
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
					if err := preFEAT070PruneSkillTargets(spec.Store{}, []string{target}, []string{target},
						StringSet(config.UnionStrings([]string{"spec"}, skills)), true, io.Discard); err != nil {
						t.Fatal(err)
					}
				}
				// Exercise the resolved-set guard with the config the new sync wrote.
				prune(config.ConfigFileSkills(config.GlobalConfigPath()))
				if !os.SameFile(original, skillTestLstat(t, dst)) {
					t.Fatal("legacy pruning replaced the protected install")
				}
				runGlobalSkillTestSync(t, func(string) bool { return false })
				if !os.SameFile(original, skillTestLstat(t, dst)) || !bytes.Equal(raw, testutil.ReadSkillTestFile(t, skillInventoryPath())) ||
					!os.SameFile(metadata, skillTestLstat(t, skillInventoryPath())) {
					t.Fatal("legacy pruning or repeated sync replaced an unchanged install or inventory")
				}
				// Negative control: without the compatibility entry the same old
				// code removes both forms. A compatible sync repairs that damage.
				testutil.WriteGlobalConfig(t, "agent: claude\n")
				prune(config.ConfigFileSkills(config.GlobalConfigPath()))
				assertSkillTestAbsent(t, dst)
				runGlobalSkillTestSync(t, func(string) bool { return false })
				inv, _ = readSkillTestInventory(t)
				if inv.Installs[dst].Form != form || !contains(config.ConfigFileSkills(config.GlobalConfigPath()), name) {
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
			files, err := EmbeddedSkillFiles("patterns")
			if err != nil {
				t.Fatal(err)
			}
			if err := WriteSkillFiles(LibrarySkillDir("patterns"), files); err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(target, "patterns")
			if form == "link" {
				skillTestSymlink(t, LibrarySkillDir("patterns"), dst)
			} else if err := WriteSkillFiles(dst, files); err != nil {
				t.Fatal(err)
			}
			before := skillTestLstat(t, dst)

			var out bytes.Buffer
			if err := CmdSkillGlobal(&out, io.Discard, "sync", "", false, true); err != nil {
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
			files, err := EmbeddedSkillFiles("patterns")
			if err != nil {
				t.Fatal(err)
			}
			if err := WriteSkillFiles(LibrarySkillDir("patterns"), files); err != nil {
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
			err = CmdSkillGlobal(&out, io.Discard, "sync", "", false, true)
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

func TestSkillOwnershipDoesNotResolveInactiveTarget(t *testing.T) {
	globalSkillTestHome(t)
	// Keep notices about the bundled gates out of this ownership test.
	testutil.WriteGlobalConfig(t, "agent: codex\nlint_ignore: [dormant-skill-gate]\n")
	home, _ := os.UserHomeDir()
	inactive := filepath.Join(home, agentGlobalSkillDirs["claude"])
	// Resolving this dangling target would produce a finding if it were active.
	skillTestSymlink(t, filepath.Join(home, "absent"), inactive)
	var out bytes.Buffer
	if err := CmdSync(&out, io.Discard, []string{"--global", "--quiet"}); err != nil || out.Len() != 0 {
		t.Fatalf("global sync inspected an inactive target: %v\n%s", err, &out)
	}
}

func TestSkillOwnershipMigration(t *testing.T) {
	target := globalSkillTestHome(t)
	testutil.WriteGlobalConfig(t, "agent: claude\nskills: [extra]\n")
	for _, name := range []string{"spec", "spec-ready", "patterns", "red-team"} {
		files, err := EmbeddedSkillFiles(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := WriteSkillFiles(LibrarySkillDir(name), files); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(target, "spec")
	skillTestSymlink(t, LibrarySkillDir("spec"), link)
	copyPath := filepath.Join(target, "spec-ready")
	files, _ := EmbeddedSkillFiles("spec-ready")
	if err := WriteSkillFiles(copyPath, files); err != nil {
		t.Fatal(err)
	}
	conflict := filepath.Join(target, "extra")
	writeLibrarySkill(t, "extra", testutil.SimpleSkill("extra", "from library"))
	writeSkillAt(t, conflict, "independent install")
	local := filepath.Join(target, "local")
	writeLibrarySkill(t, "local", map[string]string{"SKILL.md": "matching but not enabled"})
	writeSkillAt(t, local, "matching but not enabled")
	beforeLocal := skillTestLstat(t, local)
	beforeLink, beforeCopy := skillTestLstat(t, link), skillTestLstat(t, copyPath)
	for i := 0; i < 2; i++ {
		var out bytes.Buffer
		if err := CmdSkillGlobal(&out, io.Discard, "sync", "", true, true); err == nil ||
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
			string(testutil.ReadSkillTestFile(t, filepath.Join(conflict, "SKILL.md"))) != "independent install" {
			t.Fatal("sync changed an install during migration")
		}
	}
}

func TestSkillOwnershipPreservesUnrecognizedOperationalSkill(t *testing.T) {
	target := globalSkillTestHome(t)
	testutil.WriteGlobalConfig(t, "agent: claude\nskills: [future]\n")
	writeLibrarySkill(t, "future", testutil.SimpleSkill("future", "new binary version"))
	runGlobalSkillTestSync(t, func(string) bool { return true })
	inv, raw := readSkillTestInventory(t)
	_, digest, err := inspectSkillTree(LibrarySkillDir("future"), false)
	if err != nil {
		t.Fatal(err)
	}
	inv.Sources["future"] = managedSkillProof{Stamp: skillStamp(), Digest: digest}
	if err := saveSkillInventory(inv, raw); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(target, "future")
	before := skillTestLstat(t, dst)
	testutil.WriteGlobalConfig(t, "agent: codex\n") // inactive target and no longer enabled
	var out bytes.Buffer
	if err := CmdSkillGlobal(&out, io.Discard, "sync", "", true, true); err == nil ||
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
	st := setup(t)
	custom := filepath.Join(st.Root, "custom-global")
	testutil.WriteGlobalConfig(t, "skill_global_targets: ["+custom+"]\n")
	runGlobalSkillTestSync(t, func(string) bool { return true })
	// Simulate a former custom global target. Scope must still be protected
	// by its record even when it is absent from global configuration.
	testutil.WriteGlobalConfig(t, "agent: claude\n")
	testutil.WriteFile(t, st, ".spec/config.yml", "skill_targets: [custom-global]\n")
	writeRepoSkill(t, st, "spec-ready", testutil.SimpleSkill("spec-ready", "repo override"))
	before := skillTestLstat(t, filepath.Join(custom, "spec-ready"))
	var out bytes.Buffer
	if err := CmdSync(&out, io.Discard, []string{"--force"}); err == nil || !strings.Contains(out.String(), "overlaps user-level skill state") {
		t.Fatalf("scope collision not reported: %v\n%s", err, &out)
	}
	if !os.SameFile(before, skillTestLstat(t, filepath.Join(custom, "spec-ready"))) {
		t.Fatal("repo force sync replaced a formerly active user-level install")
	}
}
