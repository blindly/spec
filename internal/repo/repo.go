package repo

import (
	"path/filepath"
	"regexp"

	"github.com/blindly/spec/internal/spec"
)

func RelPath(st spec.Store, path string) string {
	if rel, err := filepath.Rel(st.Root, path); err == nil {
		return filepath.ToSlash(rel)
	}
	return path
}

func MustStore() (spec.Store, error) {
	root, err := FindRoot(".")
	if err != nil {
		return spec.Store{}, err
	}
	return spec.Store{Root: root}, nil
}

var ReqPattern = regexp.MustCompile(`REQ-\d+`)
