package repo

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/blindly/spec/internal/spec"
)

const (
	SpecDir   = "specs"
	ConfigDir = ".spec"
	// roleFileRel is the repo-relative role path as shown to users; slash
	// separators keep output identical on every platform.
	roleFileRel = ConfigDir + "/role.md"
)

var Prefixes = map[string]string{
	"project": "PROJ", "feature": "FEAT", "task": "TASK", "adr": "ADR", "imported": "DOC", "idea": "IDEA",
}

// ValidTypes are the types users can create with spec new / the web form.
var ValidTypes = map[string]bool{"project": true, "feature": true, "task": true, "adr": true, "idea": true}

// ValidTaskKinds classify executable work without changing its lifecycle.
var ValidTaskKinds = map[string]bool{
	"bug": true, "refactor": true, "migration": true, "investigation": true, "chore": true,
}

// SpecTypes are the typed objects an idea can be promoted to (and that
// refine may suggest).
var SpecTypes = map[string]bool{"project": true, "feature": true, "task": true, "adr": true}

// ArchiveDirName is the subdirectory of specs/ holding archived specs, laid
// out like specs/ itself (archive/features/, archive/adr/, …).
const ArchiveDirName = "archive"

// MarkdownFence tracks the opening delimiter while scanning Markdown lines.
// internal/spec has its own copy for Spec.Sections; this one serves the
// package-main linters.
type MarkdownFence string

// Contains reports whether the line is a fence delimiter or fenced content.
func (f *MarkdownFence) Contains(line string) bool {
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
	*f = MarkdownFence(line[:len(line)-len(info)])
	return true
}

// FindRoot walks upward from dir looking for a .spec directory.
func FindRoot(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if st, err := os.Stat(filepath.Join(dir, ConfigDir)); err == nil && st.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("not in a spec-managed repository (run `spec init`)")
		}
		dir = parent
	}
}

func init() {
	// Create resolves {fact:key}; the loader lives here because it reads
	// secrets and global config, which internal/spec must not depend on.
	spec.SubstituteFacts = SubstituteFacts
}
