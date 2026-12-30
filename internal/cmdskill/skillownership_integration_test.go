package cmdskill_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/cmdupdate"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestSkillOwnershipIgnoresIndependentLocalInstalls(t *testing.T) {
	cmdskill.TestAccessGlobalSkillTestHome(t)
	// Keep notices about the bundled gates out of this ownership test.
	testutil.WriteGlobalConfig(t, "agent: codex\nlint_ignore: [dormant-skill-gate]\n")
	target := cmdskill.SkillGlobalTargets()[0]
	home, _ := os.UserHomeDir()
	inactive := filepath.Join(home, cmdskill.TestAccessAgentGlobalSkillDirs["claude"], "guidelines")
	active := filepath.Join(target, "guidelines")
	repofixture.WriteLibrarySkill(t, "guidelines", map[string]string{"SKILL.md": "library payload"})
	// Even an exact library copy is local when spec has not enabled or recorded it.
	cmdskill.TestAccessWriteSkillAt(t, active, "library payload")
	cmdskill.TestAccessWriteSkillAt(t, inactive, "Claude-only guidance")
	beforeActive, beforeInactive := cmdskill.TestAccessSkillTestLstat(t, active), cmdskill.TestAccessSkillTestLstat(t, inactive)

	var out bytes.Buffer
	for i := 0; i < 2; i++ {
		if err := cmdskill.CmdSync(&out, io.Discard, []string{"--global", "--quiet"}); err != nil || out.Len() != 0 {
			t.Fatalf("global sync should ignore local installs: %v\n%s", err, &out)
		}
		if err := cmdcheck.CmdCheckArgs(&out, io.Discard, []string{"--global"}); err != nil || strings.TrimSpace(out.String()) != "OK  check passed" {
			t.Fatalf("global check should ignore local installs: %v\n%s", err, &out)
		}
		out.Reset()
	}
	cmdskill.TestAccessAssertSkillTestAbsent(t, filepath.Join(filepath.Dir(inactive), "spec"))
	if err := cmdskill.CmdSkill(&out, io.Discard, []string{"use", "guidelines", "--global", "--quiet"}); err == nil ||
		!strings.Contains(out.String(), active+": unknown or unexpected install") || strings.Contains(out.String(), inactive) {
		t.Fatalf("enablement should report only the desired-path conflict: %v\n%s", err, &out)
	}
	out.Reset()
	if err := cmdcheck.CmdCheckArgs(&out, io.Discard, []string{"--global"}); err == nil ||
		!strings.Contains(out.String(), active+": unknown or unexpected install") || strings.Contains(out.String(), inactive) {
		t.Fatalf("global check should report only the desired-path conflict: %v\n%s", err, &out)
	}
	inv, _ := cmdskill.TestAccessReadSkillTestInventory(t)
	for _, path := range []string{active, inactive} {
		if _, recorded := inv.Installs[path]; recorded {
			t.Fatalf("claimed ownership of %s", path)
		}
	}
	if !os.SameFile(beforeActive, cmdskill.TestAccessSkillTestLstat(t, active)) || !os.SameFile(beforeInactive, cmdskill.TestAccessSkillTestLstat(t, inactive)) ||
		string(testutil.ReadSkillTestFile(t, filepath.Join(active, "SKILL.md"))) != "library payload" ||
		string(testutil.ReadSkillTestFile(t, filepath.Join(inactive, "SKILL.md"))) != "Claude-only guidance" {
		t.Fatal("a local install was modified")
	}
}

func TestSkillOwnershipPrunesOnlyVerifiedGlobalInstalls(t *testing.T) {
	st := repofixture.Setup(t)
	custom := filepath.Join(st.Root, "custom-target")
	target := filepath.Join(st.Root, "other-target")
	testutil.WriteGlobalConfig(t, "skill_global_targets: ["+custom+"]\nskills: [old-link, old-copy, changed, redirected]\n")
	for _, name := range []string{"old-link", "old-copy", "changed", "redirected", "unrelated", "untracked"} {
		repofixture.WriteLibrarySkill(t, name, testutil.SimpleSkill(name, "library"))
	}
	probe := filepath.Join(custom, "probe")
	cmdskill.TestAccessSkillTestSymlink(t, "probe-target", probe)
	if err := os.Remove(probe); err != nil {
		t.Fatal(err)
	}
	cmdskill.TestAccessRunGlobalSkillTestSync(t, func(path string) bool { return filepath.Base(path) == "old-copy" || filepath.Base(path) == "changed" })
	override := filepath.Join(st.Root, ".devin", "skills", "old-link")
	repofixture.WriteRepoSkill(t, st, "old-link", testutil.SimpleSkill("old-link", "repo override"))
	if err := cmdskill.CmdSync(io.Discard, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	changed := filepath.Join(custom, "changed")
	cmdskill.TestAccessWriteSkillAt(t, changed, "local edit")
	redirected := filepath.Join(custom, "redirected")
	if err := os.Remove(redirected); err != nil {
		t.Fatal(err)
	}
	cmdskill.TestAccessSkillTestSymlink(t, cmdskill.LibrarySkillDir("unrelated"), redirected)
	unknown := filepath.Join(custom, "untracked")
	cmdskill.TestAccessSkillTestSymlink(t, cmdskill.LibrarySkillDir("untracked"), unknown) // unrecorded exact library link in a former target
	before, _ := cmdskill.TestAccessReadSkillTestInventory(t)
	testutil.WriteGlobalConfig(t, "skill_global_targets: ["+target+"]\nskills: [unrelated]\n")
	var out bytes.Buffer
	if err := cmdcheck.CmdCheckArgs(&out, io.Discard, []string{"--global"}); err == nil {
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
		cmdskill.TestAccessSkillTestLstat(t, path) // check is read-only
	}
	if strings.Contains(out.String(), unknown) {
		t.Fatalf("check reported an unrecorded path:\n%s", &out)
	}
	out.Reset()
	if err := cmdskill.CmdSync(&out, io.Discard, []string{"--global", "--force", "--quiet"}); err == nil {
		t.Fatal("sync should report blocked cleanup")
	}
	inv, _ := cmdskill.TestAccessReadSkillTestInventory(t)
	for _, name := range []string{"old-link", "old-copy"} {
		dst := filepath.Join(custom, name)
		cmdskill.TestAccessAssertSkillTestAbsent(t, dst)
		if _, recorded := inv.Installs[dst]; recorded {
			t.Fatalf("obsolete install record kept for %s", dst)
		}
	}
	for _, dst := range []string{changed, redirected} {
		cmdskill.TestAccessSkillTestLstat(t, dst)
		if !strings.Contains(out.String(), dst) || inv.Installs[dst] != before.Installs[dst] {
			t.Fatalf("finding missing or inventory changed for %s:\n%s", dst, &out)
		}
	}
	if link, err := os.Readlink(unknown); err != nil || link != cmdskill.LibrarySkillDir("untracked") || strings.Contains(out.String(), unknown) {
		t.Fatalf("sync reported or changed an unrecorded path: %q, %v\n%s", link, err, &out)
	}
	if !strings.Contains(string(testutil.ReadSkillTestFile(t, filepath.Join(override, "SKILL.md"))), "repo override") ||
		!cmdskill.IsDir(filepath.Join(target, "unrelated")) || string(testutil.ReadSkillTestFile(t, filepath.Join(changed, "SKILL.md"))) != "local edit" {
		t.Fatal("repo override or local edit changed, or unrelated install was blocked")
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
			st := repofixture.Setup(t)
			target := cmdskill.SkillGlobalTargets()[0]
			source := filepath.Join(cmdskill.LibrarySkillDir("spec-ready"), "SKILL.md")
			dst := filepath.Join(target, "spec-ready")
			before := cmdskill.TestAccessSkillTestLstat(t, dst)
			cmdskill.TestAccessWriteSkillAt(t, cmdskill.LibrarySkillDir("spec-ready"), "different version")
			missing := filepath.Join(target, "spec")
			if err := os.RemoveAll(missing); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(cmdskill.TestAccessSkillInventoryPath(), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, operation := range [][]string{{"sync", "--global", "--force"}, {"skill", "update", "--global", "--force"}, {"check", "--global"}, {"check"}} {
				var out bytes.Buffer
				var err error
				switch operation[0] {
				case "sync":
					err = cmdskill.CmdSync(&out, io.Discard, operation[1:])
				case "skill":
					err = cmdskill.CmdSkill(&out, io.Discard, operation[1:])
				case "check":
					err = cmdcheck.CmdCheckArgs(&out, io.Discard, operation[1:])
				}
				if err == nil || !strings.Contains(out.String(), reason) || !strings.Contains(out.String(), dst) ||
					!strings.Contains(out.String(), filepath.Dir(source)) || !strings.Contains(out.String(), cmdskill.TestAccessSkillInventoryPath()) {
					t.Fatalf("%v = %v\n%s", operation, err, &out)
				}
				if reason == "unsupported" && !strings.Contains(out.String(), "upgrade") {
					t.Fatal("unsupported format did not suggest an upgrade")
				}
			}
			var out bytes.Buffer
			if err := cmdcheck.CmdCheckArgs(&out, io.Discard, []string{"--repo"}); err != nil || strings.Contains(out.String(), cmdskill.TestAccessSkillInventoryPath()) {
				t.Fatalf("repo check audited global state: %v\n%s", err, &out)
			}
			repofixture.WriteRepoSkill(t, st, "spec-ready", testutil.SimpleSkill("spec-ready", "repo only"))
			if err := cmdskill.CmdSync(io.Discard, io.Discard, nil); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(testutil.ReadSkillTestFile(t, cmdskill.TestAccessSkillInventoryPath()), []byte(data)) || !os.SameFile(before, cmdskill.TestAccessSkillTestLstat(t, dst)) ||
				string(testutil.ReadSkillTestFile(t, source)) != "different version" || !cmdskill.IsDir(filepath.Join(st.Root, ".claude", "skills", "spec-ready")) {
				t.Fatal("global state changed or independently understood repo work skipped")
			}
			cmdskill.TestAccessAssertSkillTestAbsent(t, missing)
		})
	}
}

func TestSkillOwnershipAuditAndDetach(t *testing.T) {
	repofixture.Setup(t)
	repofixture.WriteLibrarySkill(t, "detach", testutil.SimpleSkill("detach", "v1"))
	if err := cmdskill.CmdSkillGlobal(io.Discard, io.Discard, "use", "detach", false, true); err != nil {
		t.Fatal(err)
	}
	target := cmdskill.SkillGlobalTargets()[0]
	dst := filepath.Join(target, "detach")
	if err := os.RemoveAll(dst); err != nil {
		t.Fatal(err)
	}
	cmdskill.TestAccessWriteSkillAt(t, dst, "local replacement")
	var out bytes.Buffer
	if err := cmdskill.CmdSkillGlobal(&out, io.Discard, "unuse", "detach", true, true); err == nil ||
		!strings.Contains(out.String(), dst) || strings.Contains(out.String(), "no longer managed") || !cmdskill.TestAccessContains(config.ConfigFileSkills(config.GlobalConfigPath()), "detach") {
		t.Fatalf("unsafe detach claimed success: %v\n%s", err, &out)
	}
	missing := filepath.Join(target, "spec-ready")
	if err := os.RemoveAll(missing); err != nil {
		t.Fatal(err)
	}
	_, raw := cmdskill.TestAccessReadSkillTestInventory(t)
	initialConfig := testutil.ReadSkillTestFile(t, config.GlobalConfigPath())
	for _, args := range [][]string{{"--global"}, {}} {
		out.Reset()
		if err := cmdcheck.CmdCheckArgs(&out, io.Discard, args); err == nil || !strings.Contains(out.String(), missing+": missing") ||
			!strings.Contains(out.String(), "compatible binary to repair") || !strings.Contains(out.String(), dst) || !strings.Contains(out.String(), "inspect") {
			t.Fatalf("audit missing repair/ownership guidance: %v\n%s", err, &out)
		}
		cmdskill.TestAccessAssertSkillTestAbsent(t, missing)
		if !bytes.Equal(raw, testutil.ReadSkillTestFile(t, cmdskill.TestAccessSkillInventoryPath())) || !bytes.Equal(initialConfig, testutil.ReadSkillTestFile(t, config.GlobalConfigPath())) ||
			string(testutil.ReadSkillTestFile(t, filepath.Join(dst, "SKILL.md"))) != "local replacement" {
			t.Fatal("audit wrote files")
		}
	}
}

func TestSkillOwnershipPostUpdateResync(t *testing.T) {
	bin := testutil.BuildSpec(t)
	// Keep the updater's repository sync away from the development checkout.
	repofixture.Setup(t)
	// Keep notices about the bundled gates out of this ownership test.
	testutil.WriteGlobalConfig(t, "agent: codex\nlint_ignore: [dormant-skill-gate]\n")
	target := cmdskill.SkillGlobalTargets()[0]
	cmdskill.TestAccessRunGlobalSkillTestSync(t, func(string) bool { return true })
	home, _ := os.UserHomeDir()
	locals := map[string]string{
		filepath.Join(home, cmdskill.TestAccessAgentGlobalSkillDirs["claude"], "guidelines"): "Claude guidance",
		filepath.Join(target, "review"): "unenabled review skill",
	}
	repofixture.WriteLibrarySkill(t, "review", map[string]string{"SKILL.md": "unenabled review skill"})
	for path, body := range locals {
		cmdskill.TestAccessWriteSkillAt(t, path, body)
	}
	var out, stderr bytes.Buffer
	for _, verbose := range []bool{false, false, true} {
		cmdupdate.ResyncAfterUpdate(bin, &out, &stderr, verbose)
		if stderr.Len() != 0 || (!verbose && out.Len() != 0) || strings.Contains(out.String(), "WARN") {
			t.Fatalf("update emitted a finding for local skills:\n%s\n%s", &out, &stderr)
		}
		for path, body := range locals {
			if strings.Contains(out.String(), path) || string(testutil.ReadSkillTestFile(t, filepath.Join(path, "SKILL.md"))) != body {
				t.Fatalf("update reported or changed %s:\n%s", path, &out)
			}
		}
		out.Reset()
	}
	dst := filepath.Join(target, "spec-ready")
	before := cmdskill.TestAccessSkillTestLstat(t, dst)
	data := []byte(`{"format":2}`)
	if err := os.WriteFile(cmdskill.TestAccessSkillInventoryPath(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	cmdupdate.ResyncAfterUpdate(bin, &out, &stderr, false)
	if !strings.Contains(out.String(), "unsupported skill metadata") || !strings.Contains(out.String(), dst) ||
		!strings.Contains(stderr.String(), "did not fully sync") || !bytes.Equal(testutil.ReadSkillTestFile(t, cmdskill.TestAccessSkillInventoryPath()), data) ||
		!os.SameFile(before, cmdskill.TestAccessSkillTestLstat(t, dst)) {
		t.Fatalf("update did not preserve or diagnose unsupported state:\n%s\n%s", &out, &stderr)
	}
}

func TestSkillOwnershipProtectsNewerPayloadAndRefreshesOlder(t *testing.T) {
	target := cmdskill.TestAccessGlobalSkillTestHome(t)
	cmdskill.TestAccessRunGlobalSkillTestSync(t, func(string) bool { return true })
	inv, raw := cmdskill.TestAccessReadSkillTestInventory(t)
	const name = "spec-ready"
	src, dst := cmdskill.LibrarySkillDir(name), filepath.Join(target, name)
	oldFiles := map[string][]byte{"SKILL.md": []byte("versioned payload")}
	if err := cmdskill.WriteSkillFiles(src, oldFiles); err != nil {
		t.Fatal(err)
	}
	if err := cmdskill.WriteSkillFiles(dst, oldFiles); err != nil {
		t.Fatal(err)
	}
	proof, err := cmdskill.TestAccessMeasureSkillInstall(dst, name)
	if err != nil {
		t.Fatal(err)
	}
	inv.Installs[dst] = proof
	inv.Sources[name] = cmdskill.TestAccessManagedSkillProof{Stamp: "9999.26.12-build-071111", Digest: cmdskill.TestAccessEmbeddedSkillDigest(oldFiles)}
	if err := cmdskill.TestAccessSaveSkillInventory(inv, raw); err != nil {
		t.Fatal(err)
	}
	repofixture.WriteLibrarySkill(t, "other", testutil.SimpleSkill("other", "works"))
	testutil.WriteGlobalConfig(t, "agent: claude\nskills: [spec-ready, other]\n")
	var out bytes.Buffer
	if err := cmdskill.CmdSkillGlobal(&out, io.Discard, "update", "", true, true); err == nil || !strings.Contains(out.String(), "upgrade this binary") ||
		!strings.Contains(out.String(), dst) || !cmdskill.IsDir(filepath.Join(target, "other")) {
		t.Fatalf("newer payload not isolated: %v\n%s", err, &out)
	}
	for _, dir := range []string{src, dst} {
		if got := testutil.ReadSkillTestFile(t, filepath.Join(dir, "SKILL.md")); !bytes.Equal(got, oldFiles["SKILL.md"]) {
			t.Fatalf("newer payload changed at %s", dir)
		}
	}
	inv, raw = cmdskill.TestAccessReadSkillTestInventory(t)
	inv.Sources[name] = cmdskill.TestAccessManagedSkillProof{Stamp: "0.01.01-build-010000", Digest: cmdskill.TestAccessEmbeddedSkillDigest(oldFiles)}
	if err := cmdskill.TestAccessSaveSkillInventory(inv, raw); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := cmdcheck.CmdCheckScoped(&out, io.Discard, repo.CheckGlobal); err == nil || !strings.Contains(out.String(), dst+": stale verified managed copy") {
		t.Fatalf("audit did not report a verified stale copy: %v\n%s", err, &out)
	}
	cmdskill.TestAccessRunGlobalSkillTestSync(t, func(string) bool { return false })
	embedded, _ := cmdskill.EmbeddedSkillFiles(name)
	inv, _ = cmdskill.TestAccessReadSkillTestInventory(t)
	if inv.Installs[dst].Form != "copy" || !bytes.Equal(testutil.ReadSkillTestFile(t, filepath.Join(dst, "SKILL.md")), embedded["SKILL.md"]) ||
		inv.Sources[name].Stamp != cmdskill.TestAccessSkillStamp() {
		t.Fatal("compatible newer sync did not refresh the unchanged old copy and source")
	}
}
