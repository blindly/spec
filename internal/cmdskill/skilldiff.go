package cmdskill

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/skills"
	"github.com/blindly/spec/internal/spec"
)

type diffOp = skills.DiffOp

// cmdSkillDiff answers "what would --force discard": per target dir it
// diffs the installed copy against the resolved source. --library
// instead diffs .spec/skills/<name> against the library entry — the
// pre-push question.
func cmdSkillDiff(st spec.Store, cfg config.Config, targets []string, name string, library bool, globalScope bool, out io.Writer) error {
	if library {
		repoDir := RepoSkillDir(st.Root, name)
		libDir := LibrarySkillDir(name)
		repoFiles, _ := SkillFiles(repoDir)
		libFiles, _ := SkillFiles(libDir)
		if repoFiles == nil {
			return fmt.Errorf("no repo skill %q", name)
		}
		if libFiles == nil {
			return fmt.Errorf("no library skill %q", name)
		}
		skills.DiffFileSets(out, repoDir, repoFiles, libDir, libFiles)
		return nil
	}
	src := ResolveSkill(st, cfg, name)
	if globalScope {
		src = ResolveGlobalSkill(name)
	}
	if src.Kind == "" {
		return fmt.Errorf("skill %q has no resolvable source", name)
	}
	srcFiles, err := SkillFilesForSource(src)
	if err != nil {
		return err
	}
	srcLabel := src.Dir
	if srcLabel == "" {
		srcLabel = "(embedded)"
	}
	for _, t := range targets {
		dst := JoinTarget(st.Root, t, name)
		status := SkillInstallStatus(st.Root, dst, src, srcFiles)
		if status == "current" || status == "missing" {
			fmt.Fprintf(out, "%-8s %s\n", status, dst)
			continue
		}
		// stale/copied/relink — diff the installed files against source.
		// A link to another source resolves to what it actually serves.
		var instFiles map[string][]byte
		if li, err := os.Lstat(dst); err == nil && li.Mode()&os.ModeSymlink != 0 {
			if p, err := filepath.EvalSymlinks(dst); err == nil {
				instFiles, _ = SkillFiles(p)
			}
		} else {
			instFiles, _ = SkillFiles(dst)
		}
		fmt.Fprintf(out, "%-8s %s (source: %s)\n", status, dst, srcLabel)
		if instFiles != nil && !skillFilesEqual(instFiles, srcFiles) {
			skills.DiffFileSets(out, dst, instFiles, srcLabel, srcFiles)
		}
	}
	return nil
}

// diffFileSets prints file-level adds/removes and a unified diff per
// file present on both sides but differing.
func diffFileSets(out io.Writer, aLabel string, a map[string][]byte, bLabel string, b map[string][]byte) {
	skills.DiffFileSets(out, aLabel, a, bLabel, b)
}

func isBinary(data []byte) bool {
	return skills.IsBinary(data)
}

// unifiedDiff renders a as removed ("-") and b as added ("+") with
// three lines of context, in the usual unified shape.
func unifiedDiff(aLabel, bLabel string, a, b []byte) string {
	return skills.UnifiedDiff(aLabel, bLabel, a, b)
}

// diffOps computes the line edit script from a to b: common prefix and
// suffix become context for free, the middle is solved with a small
// LCS (capped — pathological inputs degrade to a wholesale rewrite).
func diffOps(a, b []string) []diffOp {
	return skills.DiffOps(a, b)
}

func midOps(a, b []string) []diffOp {
	return skills.MidOps(a, b)
}
