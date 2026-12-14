package spec

import (
	"strings"
	"testing"
)

func TestFrontmatterRoundTrip(t *testing.T) {
	meta := map[string][]string{
		"id":         {"FEAT-001"},
		"depends_on": {"PROJ-001", "FEAT-002"},
	}
	text := DumpFrontmatter(meta, "# Hello\n\nbody\n")
	got, body := ParseFrontmatter(text)
	if got["id"][0] != "FEAT-001" || len(got["depends_on"]) != 2 || got["depends_on"][1] != "FEAT-002" {
		t.Fatalf("bad meta: %v", got)
	}
	if !strings.Contains(body, "# Hello") {
		t.Fatalf("bad body: %q", body)
	}
}

func TestFrontmatterRewriteIsStable(t *testing.T) {
	text := DumpFrontmatter(map[string][]string{"id": {"X-1"}}, "# Title\n\nbody\n")
	for i := 0; i < 3; i++ {
		meta, body := ParseFrontmatter(text)
		if again := DumpFrontmatter(meta, body); again != text {
			t.Fatalf("rewrite %d changed the file:\n%q\nvs\n%q", i, text, again)
		}
	}
}

func TestFrontmatterNoHeader(t *testing.T) {
	meta, body := ParseFrontmatter("# Just markdown\n")
	if len(meta) != 0 || body != "# Just markdown\n" {
		t.Fatalf("expected passthrough, got %v %q", meta, body)
	}
}

func TestToUTF8(t *testing.T) {
	u16le := append([]byte{0xFF, 0xFE}, []byte("#\x00 \x00t\x00i\x00t\x00l\x00e\x00")...)
	if got := ToUTF8(u16le); got != "# title" {
		t.Fatalf("UTF-16LE BOM: %q", got)
	}
	u16be := append([]byte{0xFE, 0xFF}, []byte("\x00#\x00 \x00t\x00i\x00t\x00l\x00e\x00")...)
	if got := ToUTF8(u16be); got != "# title" {
		t.Fatalf("UTF-16BE BOM: %q", got)
	}
	if got := ToUTF8([]byte("H\x00i\x00 \x00t\x00h\x00e\x00r\x00e\x00")); got != "Hi there" {
		t.Fatalf("UTF-16LE no BOM: %q", got)
	}
	if got := ToUTF8([]byte("# Título\n")); got != "# Título\n" {
		t.Fatalf("UTF-8 passthrough: %q", got)
	}
}
