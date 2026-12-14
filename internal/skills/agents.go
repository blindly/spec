package skills

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
)

// AgentSkillDirs maps agent names to their repo-level skill dir; agents not
// listed have no known skill-dir convention.
var AgentSkillDirs = map[string]string{
	"claude":   ".claude/skills",
	"devin":    ".devin/skills",
	"codex":    ".agents/skills",
	"freehand": ".agents/skills",
	"cline":    ".agents/skills",
}

// AgentGlobalSkillDirs maps agent names to their user-level skill dir
// relative to the home directory. Devin is resolved separately because its
// config home is platform-specific.
var AgentGlobalSkillDirs = map[string]string{
	"claude":   ".claude/skills",
	"codex":    filepath.Join(".agents", "skills"),
	"freehand": filepath.Join(".freehand", "skills"),
	"cline":    filepath.Join(".agents", "skills"),
}

// DefaultSkillTargets is the standard target set used when no agent or
// target configuration is present.
var DefaultSkillTargets = []string{".agents/skills", ".devin/skills", ".claude/skills"}

// DevinConfigDirFor resolves Devin's user config directory. Devin follows
// XDG on Linux/macOS and %APPDATA% on Windows.
func DevinConfigDirFor(goos, home string, getenv func(string) string) string {
	if goos == "windows" {
		if appdata := getenv("APPDATA"); appdata != "" {
			return filepath.Join(appdata, "devin")
		}
		return filepath.Join(home, "AppData", "Roaming", "devin")
	}
	if xdg := getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "devin")
	}
	return filepath.Join(home, ".config", "devin")
}

// DevinGlobalSkillDirFor resolves Devin's user-level skill dir.
func DevinGlobalSkillDirFor(goos, home string, getenv func(string) string) string {
	return filepath.Join(DevinConfigDirFor(goos, home, getenv), "skills")
}

// DevinGlobalSkillDir resolves Devin's user-level skill dir for this host.
func DevinGlobalSkillDir(home string) string {
	return DevinGlobalSkillDirFor(runtime.GOOS, home, os.Getenv)
}

// AgentGlobalSkillDir returns the absolute user-level skill dir for name.
func AgentGlobalSkillDir(name, home string) (string, bool) {
	if name == "devin" {
		return DevinGlobalSkillDir(home), true
	}
	if d, ok := AgentGlobalSkillDirs[name]; ok {
		return filepath.Join(home, d), true
	}
	return "", false
}

// KnownAgentGlobalSkillDir reports whether name has a known global dir.
func KnownAgentGlobalSkillDir(name string) bool {
	if name == "devin" {
		return true
	}
	_, ok := AgentGlobalSkillDirs[name]
	return ok
}

// AgentGlobalSkillDirsFor returns absolute user-level skill dirs for the
// named agents — deduped, skipping names spec doesn't know.
func AgentGlobalSkillDirsFor(home string, names ...string) []string {
	var dirs []string
	for _, n := range names {
		if d, ok := AgentGlobalSkillDir(n, home); ok && !containsStr(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// AllAgentGlobalSkillDirs returns every known user-level target, including
// Devin's platform-specific dir, for scanning former targets.
func AllAgentGlobalSkillDirs(home string) []string {
	var dirs []string
	for _, d := range MapValues(AgentGlobalSkillDirs) {
		dirs = append(dirs, filepath.Join(home, d))
	}
	dirs = append(dirs, DevinGlobalSkillDir(home))
	sort.Strings(dirs)
	return dirs
}

// AgentSkillDirsFor returns the skill dirs each named agent maps to —
// deduped, skipping names spec doesn't know.
func AgentSkillDirsFor(m map[string]string, names ...string) []string {
	var dirs []string
	for _, n := range names {
		if d, ok := m[n]; ok && !containsStr(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// MapValues returns m's values, sorted, for deterministic scans.
func MapValues(m map[string]string) []string {
	var out []string
	for _, d := range m {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
