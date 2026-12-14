package skills

import (
	"os"
	"path/filepath"
	"strings"
)

// RegistryPath is the advisory list of known spec-managed repos — one
// absolute root per line, under the global config dir.
func RegistryPath(globalConfigPath string) string {
	if globalConfigPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(globalConfigPath), "repos")
}

// Register records root in the registry at path; best-effort and idempotent.
// Entries whose repo no longer holds configDir are pruned on write.
func Register(path, root, configDir string) {
	if path == "" {
		return
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return
	}
	raw, _ := os.ReadFile(path)
	var lines []string
	for _, l := range splitLines(string(raw)) {
		if isDir(filepath.Join(l, configDir)) {
			lines = append(lines, l)
		}
	}
	if !containsStr(lines, abs) {
		lines = append(lines, abs)
	}
	content := strings.Join(lines, "\n") + "\n"
	if string(raw) == content {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	os.WriteFile(path, []byte(content), 0o644)
}

// Registered returns the registry entries that still hold configDir — stale
// entries are silently pruned from the result.
func Registered(path, configDir string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range splitLines(string(data)) {
		if isDir(filepath.Join(line, configDir)) {
			out = append(out, line)
		}
	}
	return out
}

func splitLines(s string) []string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSuffix(line, "\r"); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
