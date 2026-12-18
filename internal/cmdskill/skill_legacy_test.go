package cmdskill

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/blindly/spec/internal/spec"
)

// Pruning from 40a954b (the parent of FEAT-070), unchanged except for
// the function name. Global sync passes the active targets and a resolved
// set consisting of spec plus the entries in global skills:.
func preFEAT070PruneSkillTargets(st spec.Store, targets, scan []string, resolved map[string]bool, quiet bool, out io.Writer) error {
	inTarget := StringSet(targets)
	for _, t := range scan {
		tdir := targetDir(st.Root, t)
		entries, _ := os.ReadDir(tdir)
		for _, e := range entries {
			if !(e.IsDir() || e.Type()&os.ModeSymlink != 0) || (resolved[e.Name()] && inTarget[t]) {
				continue
			}
			dst := filepath.Join(tdir, e.Name())
			removable := false
			if e.Name() == "spec" && (!resolved[e.Name()] || !inTarget[t]) {
				// spec is a reserved operational skill. Before FEAT-052 its
				// global form was copied into every repo target; those installs
				// are generated output even when an older binary's bytes differ
				// from the current embedded skill. Repo customization belongs in
				// .spec/skills/spec, which keeps the name resolved and out of this branch.
				removable = true
			} else if e.Type()&os.ModeSymlink != 0 {
				removable = generatedLink(st, dst)
			} else {
				installed, _ := SkillFiles(dst)
				lib, _ := SkillFiles(LibrarySkillDir(e.Name()))
				removable = lib != nil && skillFilesEqual(installed, lib)
				if !removable && e.Name() == "spec" {
					// the built-in has no library dir — a copy equal to
					// the embedded source is likewise provable
					embedded, _ := SkillFiles("")
					removable = skillFilesEqual(installed, embedded)
				}
			}
			if !removable {
				if !quiet {
					fmt.Fprintf(out, "%-8s %s (local — not managed)\n", "local", dst)
				}
				continue
			}
			if err := os.RemoveAll(dst); err != nil {
				return err
			}
			fmt.Fprintf(out, "%-8s %s\n", "removed", dst)
		}
	}
	return nil
}

func generatedLink(st spec.Store, dst string) bool {
	t, err := os.Readlink(dst)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(t) {
		t = filepath.Join(filepath.Dir(dst), t)
	}
	t = filepath.Clean(t)
	for _, root := range []string{RepoSkillDir(st.Root, ""), skillLibraryDir()} {
		if root == "" {
			continue
		}
		if strings.HasPrefix(t, filepath.Clean(root)+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
