package main

import (
	spec "github.com/blindly/spec/internal/spec"
)

// The frontmatter codec now lives in internal/spec. These thin wrappers keep
// the existing package-main call sites unchanged while the rest of the
// migration proceeds; new code should call internal/spec directly.

func toUTF8(data []byte) string { return spec.ToUTF8(data) }

func parseFrontmatter(text string) (map[string][]string, string) {
	return spec.ParseFrontmatter(text)
}

func metaGet(meta map[string][]string, key, fallback string) string {
	return spec.MetaGet(meta, key, fallback)
}

func dumpFrontmatter(meta map[string][]string, body string) string {
	return spec.DumpFrontmatter(meta, body)
}
