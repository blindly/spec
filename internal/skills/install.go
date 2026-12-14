package skills

import (
	"os"
	"path/filepath"
)

// LinkTarget returns the symlink target for installing srcDir at dst, or
// false when the kind must be copied (no source dir). repo skills link
// relatively when the install target is inside root; targets outside root
// get an absolute link — a ../ chain to an external dir breaks if either
// side moves. library skills link absolutely.
func LinkTarget(root, dst, srcDir, kind string) (string, bool) {
	if srcDir == "" {
		return "", false
	}
	absSrc, err := filepath.Abs(srcDir)
	if err != nil {
		return "", false
	}
	if kind != "repo" {
		return absSrc, true
	}
	absDstDir, err := filepath.Abs(filepath.Dir(dst))
	if err != nil {
		return "", false
	}
	absRoot, err := filepath.Abs(root)
	if err != nil || !Contains(absRoot, absDstDir) {
		return absSrc, true
	}
	rel, err := filepath.Rel(absDstDir, absSrc)
	if err != nil {
		return "", false
	}
	return rel, true
}

// InstallStatus reports the state at dst for the resolved source:
// "current" (right link, or matching copy for kinds that can't link),
// "missing", "relink" (link to another source), "copied" (real dir
// matching the source — a valid link fallback, upgradeable when linking
// works), or "stale" (differs).
func InstallStatus(root, dst, srcDir, kind string, srcFiles map[string][]byte) string {
	target, linkable := LinkTarget(root, dst, srcDir, kind)
	li, err := os.Lstat(dst)
	if err != nil {
		return "missing"
	}
	if linkable && li.Mode()&os.ModeSymlink != 0 {
		if t, _ := os.Readlink(dst); t == target {
			return "current"
		}
		return "relink"
	}
	installed, err := Files(dst)
	if err != nil || installed == nil {
		return "stale"
	}
	if FilesEqual(installed, srcFiles) {
		if !FilePermsCurrent(dst, srcFiles) {
			return "stale"
		}
		if linkable {
			return "copied"
		}
		return "current"
	}
	return "stale"
}

// Install materializes the install at dst: a symlink to the source dir
// when the kind links, else a file copy. Link failures (Windows
// privileges, cross-device) fall back to copy. Returns "linked" or
// "copied" — what was actually written.
func Install(root, dst, srcDir, kind string, srcFiles map[string][]byte) (string, error) {
	if target, ok := LinkTarget(root, dst, srcDir, kind); ok {
		if err := os.RemoveAll(dst); err != nil {
			return "", err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		if err := os.Symlink(target, dst); err == nil {
			return "linked", nil
		}
	}
	return "copied", WriteFiles(dst, srcFiles)
}
