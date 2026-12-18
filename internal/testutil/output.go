package testutil

import (
	"strings"
	"testing"
)

func RoadmapSection(text, title string) string {
	marker := "\n## " + title + "\n"
	start := strings.Index(text, marker)
	if start < 0 {
		return ""
	}
	start += len(marker)
	end := strings.Index(text[start:], "\n## ")
	if end < 0 {
		return text[start:]
	}
	return text[start : start+end]
}

func WantText(t *testing.T, out string, fragments ...string) {
	t.Helper()
	for _, want := range fragments {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func RequireText(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, fragment := range want {
		if !strings.Contains(got, fragment) {
			t.Fatalf("missing %q in:\n%s", fragment, got)
		}
	}
}
