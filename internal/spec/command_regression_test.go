package spec_test

import (
	"github.com/blindly/spec/internal/spec"
	"strings"
	"testing"
)

func TestFrontmatterRoundTrip(t *testing.T) {
	meta := map[string][]string{
		"id":         {"FEAT-001"},
		"depends_on": {"PROJ-001", "FEAT-002"},
	}
	text := spec.DumpFrontmatter(meta, "# Hello\n\nbody\n")
	got, body := spec.ParseFrontmatter(text)
	if got["id"][0] != "FEAT-001" || len(got["depends_on"]) != 2 || got["depends_on"][1] != "FEAT-002" {
		t.Fatalf("bad meta: %v", got)
	}
	if !strings.Contains(body, "# Hello") {
		t.Fatalf("bad body: %q", body)
	}
}

func TestFrontmatterRewriteIsStable(t *testing.T) {
	text := spec.DumpFrontmatter(map[string][]string{"id": {"X-1"}}, "# Title\n\nbody\n")
	for i := 0; i < 3; i++ {
		meta, body := spec.ParseFrontmatter(text)
		if again := spec.DumpFrontmatter(meta, body); again != text {
			t.Fatalf("rewrite %d changed the file:\n%q\nvs\n%q", i, text, again)
		}
	}
}

func TestFrontmatterNoHeader(t *testing.T) {
	meta, body := spec.ParseFrontmatter("# Just markdown\n")
	if len(meta) != 0 || body != "# Just markdown\n" {
		t.Fatalf("expected passthrough, got %v %q", meta, body)
	}
}
