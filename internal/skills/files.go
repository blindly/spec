package skills

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/blindly/spec/internal/spec"
)

// Files returns a skill's contents keyed by slash-relative path. A missing
// dir is (nil, nil), not an error.
func Files(dir string) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = data
		return nil
	})
	if os.IsNotExist(err) {
		return nil, nil
	}
	return files, err
}

// FilesEqual reports whether two skill file sets have identical paths and
// contents.
func FilesEqual(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !bytes.Equal(b[k], v) {
			return false
		}
	}
	return true
}

// WriteFiles replaces dir's contents with files.
func WriteFiles(dir string, files map[string][]byte) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return WriteTree(dir, files)
}

// WriteTree writes files under dir without removing existing contents.
func WriteTree(dir string, files map[string][]byte) error {
	for rel, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := spec.WriteFileAtomic(p, data, FilePerm(rel)); err != nil {
			return err
		}
	}
	return nil
}

// FilePerm is the install mode for one skill file. Python hooks are
// executable so they can be invoked directly as well as through a Python
// interpreter.
func FilePerm(rel string) os.FileMode {
	if strings.HasSuffix(rel, ".py") {
		return 0o755
	}
	return 0o644
}

// RepairFilePerms restores generated executable bits without touching file
// contents. It reports whether any mode changed.
func RepairFilePerms(dir string, files map[string][]byte) (bool, error) {
	if runtime.GOOS == "windows" {
		return false, nil
	}
	changed := false
	for rel := range files {
		if !strings.HasSuffix(rel, ".py") {
			continue
		}
		p := filepath.Join(dir, filepath.FromSlash(rel))
		info, err := os.Stat(p)
		if err != nil {
			return changed, err
		}
		if info.Mode().Perm()&0o111 == 0 {
			if err := os.Chmod(p, FilePerm(rel)); err != nil {
				return changed, err
			}
			changed = true
		}
	}
	return changed, nil
}

// FilePermsCurrent reports whether Python hook files in dir are executable.
// Missing files are content problems handled elsewhere; modes of non-hook
// files are user data, not generated state.
func FilePermsCurrent(dir string, files map[string][]byte) bool {
	if runtime.GOOS == "windows" {
		return true
	}
	for rel := range files {
		if !strings.HasSuffix(rel, ".py") {
			continue
		}
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil || info.Mode().Perm()&0o111 == 0 {
			return false
		}
	}
	return true
}

// DirNames lists dir's immediate subdirectory names, sorted.
func DirNames(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

// TargetDir resolves a target dir against the repo root — absolute targets
// (the ~/ global dirs) are used as-is.
func TargetDir(root, target string) string {
	if filepath.IsAbs(target) {
		return target
	}
	return filepath.Join(root, target)
}

// JoinTarget joins a target dir with a skill name under the root.
func JoinTarget(root, target, name string) string {
	return filepath.Join(TargetDir(root, target), name)
}
