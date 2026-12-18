package repoinfo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

func FileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}

// PkgJSON is package.json as an order-agnostic map — edits preserve
// unknown fields, key order follows encoding/json (sorted).
type PkgJSON map[string]any

func ReadPkg(root string) (PkgJSON, error) {
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return nil, fmt.Errorf("no package.json")
	}
	var pkg PkgJSON
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, fmt.Errorf("unreadable package.json: %w", err)
	}
	return pkg, nil
}

func (p PkgJSON) Write(root string) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "package.json"), append(data, '\n'), 0o644)
}

func (p PkgJSON) Scripts() map[string]any {
	if s, ok := p["scripts"].(map[string]any); ok {
		return s
	}
	return nil
}

func (p PkgJSON) Deps() []string {
	var out []string
	for _, k := range []string{"dependencies", "devDependencies"} {
		if d, ok := p[k].(map[string]any); ok {
			for name := range d {
				out = append(out, name)
			}
		}
	}
	sort.Strings(out)
	return out
}
