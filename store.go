package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	spec "github.com/blindly/spec/internal/spec"
)

const (
	specDir   = "specs"
	configDir = ".spec"
	// roleFileRel is the repo-relative role path as shown to users; slash
	// separators keep output identical on every platform.
	roleFileRel = configDir + "/role.md"
)

var prefixes = map[string]string{
	"project": "PROJ", "feature": "FEAT", "task": "TASK", "adr": "ADR", "imported": "DOC", "idea": "IDEA",
}

// validTypes are the types users can create with spec new / the web form.
var validTypes = map[string]bool{"project": true, "feature": true, "task": true, "adr": true, "idea": true}

// validTaskKinds classify executable work without changing its lifecycle.
var validTaskKinds = map[string]bool{
	"bug": true, "refactor": true, "migration": true, "investigation": true, "chore": true,
}

// specTypes are the typed objects an idea can be promoted to (and that
// refine may suggest).
var specTypes = map[string]bool{"project": true, "feature": true, "task": true, "adr": true}

// Spec is defined in internal/spec; this alias keeps existing package-main
// call sites (struct literals, .Field, .Sections, …) unchanged.
type Spec = spec.Spec

// slugify is retained for package-main callers; internal/spec owns the logic.
func slugify(title string) string { return spec.Slugify(title) }

func initialStatus(specType string) string { return spec.InitialStatus(specType) }

// archiveDirName is the subdirectory of specs/ holding archived specs, laid
// out like specs/ itself (archive/features/, archive/adr/, …).
const archiveDirName = "archive"

// markdownFence tracks the opening delimiter while scanning Markdown lines.
// internal/spec has its own copy for Spec.Sections; this one serves the
// package-main linters.
type markdownFence string

// contains reports whether the line is a fence delimiter or fenced content.
func (f *markdownFence) contains(line string) bool {
	line = strings.TrimSpace(line)
	if *f != "" {
		if strings.HasPrefix(line, string(*f)) && strings.Trim(line, string((*f)[0])) == "" {
			*f = ""
		}
		return true
	}
	if !strings.HasPrefix(line, "```") && !strings.HasPrefix(line, "~~~") {
		return false
	}
	delimiter := string(line[0])
	info := strings.TrimLeft(line, delimiter)
	if delimiter == "`" && strings.Contains(info, delimiter) {
		return false
	}
	*f = markdownFence(line[:len(line)-len(info)])
	return true
}

// replaceFile / writeFileAtomic live in internal/spec now; these wrappers
// keep package-main callers (update.go, config.go, …) unchanged.
func replaceFile(tmp, dst string) error { return spec.ReplaceFile(tmp, dst) }

func writeFileAtomic(path string, data []byte, perm os.FileMode) (err error) {
	return spec.WriteFileAtomic(path, data, perm)
}

// findRoot walks upward from dir looking for a .spec directory.
func findRoot(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if st, err := os.Stat(filepath.Join(dir, configDir)); err == nil && st.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("not in a spec-managed repository (run `spec init`)")
		}
		dir = parent
	}
}

// Store is defined in internal/spec; this alias keeps package-main call
// sites (Store{Root: …}, st.Get, st.Create, …) unchanged.
type Store = spec.Store

// Root-only shims for helpers now owned by internal/spec.
func copyMeta(m map[string][]string) map[string][]string { return spec.CopyMeta(m) }
func typeDir(specType string) string                     { return spec.TypeDir(specType) }

func init() {
	// Create resolves {fact:key}; the loader lives here because it reads
	// secrets and global config, which internal/spec must not depend on.
	spec.SubstituteFacts = substituteFacts
}
