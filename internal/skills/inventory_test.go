package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInspectTreeAndEmbeddedDigest(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "SKILL.md"), []byte("body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "nested", "run.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	files, digest, err := InspectTree(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files["SKILL.md"] == nil || digest == "" {
		t.Fatalf("files=%v digest=%q", files, digest)
	}
	if EmbeddedDigest(map[string][]byte{"SKILL.md": []byte("body\n")}) == "" {
		t.Fatal("empty embedded digest")
	}
}

func TestMeasureInstallAndPaths(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "skill")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "SKILL.md"), []byte("body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	proof, err := MeasureInstall(dst, "skill")
	if err != nil {
		t.Fatal(err)
	}
	if proof.Form != "copy" || proof.Identity == "" || proof.Scope != "global" {
		t.Fatalf("proof: %+v", proof)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(dst, link); err == nil {
		proof, err = MeasureInstall(link, "skill")
		if err != nil || proof.Form != "link" || !LinkUsesSource(link, proof.Identity, dst) {
			t.Fatalf("link proof: %+v err=%v", proof, err)
		}
	}
	if !Contains(root, dst) || Contains(dst, root) || !PathsOverlap(root, dst) {
		t.Fatal("path containment mismatch")
	}
	canonical, err := CanonicalDir(dst)
	if err != nil || canonical == "" {
		t.Fatalf("canonical: %q %v", canonical, err)
	}
}

func TestKnownLegacyDigest(t *testing.T) {
	if !KnownLegacyDigest("spec", "119d46d7bdc0b528758b94921a300e2964f7145c4ae71f4e0c1d065831b5a7e6") {
		t.Fatal("known legacy digest not recognized")
	}
	if KnownLegacyDigest("other", "119d46d7bdc0b528758b94921a300e2964f7145c4ae71f4e0c1d065831b5a7e6") {
		t.Fatal("known legacy digest accepted for wrong skill")
	}
}
