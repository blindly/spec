package repo

import (
	"encoding/json"
	"io"
	"path/filepath"
)

func WriteJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func RelSlash(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		rel = path
	}
	return filepath.ToSlash(rel)
}

func NonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
