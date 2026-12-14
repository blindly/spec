package config

import (
	"fmt"
	"os"
	"strings"

	spec "github.com/blindly/spec/internal/spec"
)

// ConfigValue is one key/value line in a flat config fragment.
type ConfigValue struct {
	Key   string
	Value string
}

// PresetDir returns the preset directory that sits beside the global config
// file (~/.config/spec/presets).
func PresetDir() string {
	path := GlobalConfigPath()
	if path == "" {
		return ""
	}
	return strings.TrimSuffix(path, "config.yml") + "presets"
}

// KnownConfigKey reports whether name is a config key presets may set.
func KnownConfigKey(name string) bool {
	for _, k := range ConfigKeys {
		if k.Name == name {
			return true
		}
	}
	return false
}

// UnionConfigKey reports whether name's list merges with the existing list
// instead of replacing it.
func UnionConfigKey(name string) bool {
	for _, k := range ConfigKeys {
		if k.Name == name {
			return k.Scope == "union"
		}
	}
	return false
}

// ParseConfigFragment reads a flat key: value fragment (the preset file
// format). Blank lines and comments are skipped; indented lines are rejected
// because a preset is deliberately flat.
func ParseConfigFragment(path string) ([]ConfigValue, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []ConfigValue
	seen := map[string]int{}
	for idx, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if indent, _ := configIndent(line); indent > 0 {
			return nil, fmt.Errorf("%s:%d: presets must be flat key: value lines", path, idx+1)
		}
		k, v, found := splitConfigLine(trimmed)
		if !found {
			return nil, fmt.Errorf("%s:%d: want key: value", path, idx+1)
		}
		if first, dup := seen[k]; dup {
			return nil, fmt.Errorf("%s:%d: duplicate key %q (first on line %d)", path, idx+1, k, first)
		}
		seen[k] = idx + 1
		out = append(out, ConfigValue{Key: k, Value: v})
	}
	return out, nil
}

// ApplyConfigValues writes key/value pairs into the config file at path,
// preserving unrelated lines and comments. Existing uncommented keys are
// skipped unless overwrite is set. Union keys (skills, lint_ignore,
// repo_aliases) merge with the existing list. header, when nonempty, is
// written once above newly appended keys. It returns the keys it wrote and
// the keys it skipped because they were already set.
func ApplyConfigValues(path string, vals []ConfigValue, overwrite bool, header string) (applied, skipped []string, err error) {
	data, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if strings.TrimSpace(string(data)) == "" {
		lines = []string{"version: 1"}
	}
	wroteHeader := false

	for _, val := range vals {
		idx, existing := findConfigLine(lines, val.Key)
		value := val.Value
		set := idx >= 0
		if set && UnionConfigKey(val.Key) {
			merged := UnionStrings(parseList(existing), parseList(value))
			if merged != nil {
				if len(merged) == len(parseList(existing)) {
					skipped = append(skipped, val.Key)
					continue
				}
				value = "[" + strings.Join(merged, ", ") + "]"
				set = false // union additions write even without --force
			}
		}
		if set && !overwrite {
			skipped = append(skipped, val.Key)
			continue
		}
		newLine := val.Key + ": " + value
		if idx >= 0 {
			lines[idx] = newLine
			// Drop an old indented block (notably a multiline verify:) so
			// the replacement does not leave stale continuation lines.
			for idx+1 < len(lines) {
				trimmed := strings.TrimSpace(lines[idx+1])
				indent, _ := configIndent(lines[idx+1])
				if trimmed == "" || indent == 0 {
					break
				}
				lines = append(lines[:idx+1], lines[idx+2:]...)
			}
		} else {
			if header != "" && !wroteHeader {
				lines = append(lines, "", "# "+header)
				wroteHeader = true
			}
			lines = append(lines, newLine)
		}
		applied = append(applied, val.Key)
	}
	if len(applied) == 0 {
		return nil, skipped, nil
	}
	return applied, skipped, spec.WriteFileAtomic(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// findConfigLine returns the index and value of the first uncommented line
// for key, ignoring comments. -1 means the key is unset.
func findConfigLine(lines []string, key string) (int, string) {
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if indent, _ := configIndent(line); indent > 0 {
			continue
		}
		k, v, found := splitConfigLine(trimmed)
		if found && k == key {
			return i, v
		}
	}
	return -1, ""
}
