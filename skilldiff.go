package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	skillpkg "github.com/blindly/spec/internal/skills"
)

type diffOp = skillpkg.DiffOp

// cmdSkillDiff answers "what would --force discard": per target dir it
// diffs the installed copy against the resolved source. --library
// instead diffs .spec/skills/<name> against the library entry — the
// pre-push question.
func cmdSkillDiff(st Store, cfg Config, targets []string, name string, library bool, globalScope bool, out io.Writer) error {
	if library {
		repoDir := repoSkillDir(st.Root, name)
		libDir := librarySkillDir(name)
		repoFiles, _ := skillFiles(repoDir)
		libFiles, _ := skillFiles(libDir)
		if repoFiles == nil {
			return fmt.Errorf("no repo skill %q", name)
		}
		if libFiles == nil {
			return fmt.Errorf("no library skill %q", name)
		}
		skillpkg.DiffFileSets(out, repoDir, repoFiles, libDir, libFiles)
		return nil
	}
	src := resolveSkill(st, cfg, name)
	if globalScope {
		src = resolveGlobalSkill(name)
	}
	if src.Kind == "" {
		return fmt.Errorf("skill %q has no resolvable source", name)
	}
	srcFiles, err := skillFilesForSource(src)
	if err != nil {
		return err
	}
	srcLabel := src.Dir
	if srcLabel == "" {
		srcLabel = "(embedded)"
	}
	for _, t := range targets {
		dst := joinTarget(st.Root, t, name)
		status := skillInstallStatus(st.Root, dst, src, srcFiles)
		if status == "current" || status == "missing" {
			fmt.Fprintf(out, "%-8s %s\n", status, dst)
			continue
		}
		// stale/copied/relink — diff the installed files against source.
		// A link to another source resolves to what it actually serves.
		var instFiles map[string][]byte
		if li, err := os.Lstat(dst); err == nil && li.Mode()&os.ModeSymlink != 0 {
			if p, err := filepath.EvalSymlinks(dst); err == nil {
				instFiles, _ = skillFiles(p)
			}
		} else {
			instFiles, _ = skillFiles(dst)
		}
		fmt.Fprintf(out, "%-8s %s (source: %s)\n", status, dst, srcLabel)
		if instFiles != nil && !skillFilesEqual(instFiles, srcFiles) {
			skillpkg.DiffFileSets(out, dst, instFiles, srcLabel, srcFiles)
		}
	}
	return nil
}

// diffFileSets prints file-level adds/removes and a unified diff per
// file present on both sides but differing.
func diffFileSets(out io.Writer, aLabel string, a map[string][]byte, bLabel string, b map[string][]byte) {
	skillpkg.DiffFileSets(out, aLabel, a, bLabel, b)
}

func isBinary(data []byte) bool {
	return skillpkg.IsBinary(data)
}

// unifiedDiff renders a as removed ("-") and b as added ("+") with
// three lines of context, in the usual unified shape.
func unifiedDiff(aLabel, bLabel string, a, b []byte) string {
	return skillpkg.UnifiedDiff(aLabel, bLabel, a, b)
}

// diffOps computes the line edit script from a to b: common prefix and
// suffix become context for free, the middle is solved with a small
// LCS (capped — pathological inputs degrade to a wholesale rewrite).
func diffOps(a, b []string) []diffOp {
	return skillpkg.DiffOps(a, b)
}

func midOps(a, b []string) []diffOp {
	return skillpkg.MidOps(a, b)
}
