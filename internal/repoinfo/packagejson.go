package repoinfo

import (
	"strings"
)

// RepoPMPinned reports the repo's pinned node package manager, or "" when
// nothing indicates one (plain npm default needs no normalization).
func RepoPMPinned(root string) string {
	if pkg, err := ReadPkg(root); err == nil {
		if pm, _ := pkg["packageManager"].(string); pm != "" {
			name, _, _ := strings.Cut(pm, "@")
			return name
		}
	}
	if inferred := InferPM(root); !strings.HasPrefix(inferred, "unknown") {
		name, _, _ := strings.Cut(inferred, " ")
		return name
	}
	return ""
}
