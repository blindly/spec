package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBody(t *testing.T) {
	cases := []struct{ name, in, wantPrefix string }{
		{"frontmatter", "---\nid: FEAT-1\n---\n# T\n\nbody\n", "# T"},
		{"fenced", "```\n# T\n\nbody\n```\n", "# T"},
		{"prose", "I'll explore the repo.\n# Real Spec\n\nbody\n", "# Real Spec"},
		{"glued", "some narration first.# Real Spec\n\nbody\n", "# Real Spec"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Body(tc.in)
			if !strings.HasPrefix(got, tc.wantPrefix) {
				t.Fatalf("Body() = %q, want prefix %q", got, tc.wantPrefix)
			}
			if !strings.HasSuffix(got, "\n") {
				t.Fatalf("Body() missing trailing newline: %q", got)
			}
		})
	}
}

func TestSkillDoc(t *testing.T) {
	doc := "---\nname: demo\ndescription: x\n---\n# Demo\n"
	if got := SkillDoc(doc); got != strings.TrimSpace(doc) {
		t.Fatalf("plain SkillDoc() = %q", got)
	}
	wrapped := "Here is the skill:\n```\n" + doc + "```\n"
	if got := SkillDoc(wrapped); got != strings.TrimSpace(doc) {
		t.Fatalf("wrapped SkillDoc() = %q", got)
	}
}

func TestExtractTypeSuggestion(t *testing.T) {
	valid := map[string]bool{"adr": true, "feature": true}
	rest, typ, reason := ExtractTypeSuggestion("# Body\nSPEC-TYPE-SUGGESTION: adr: describes a decision\n", "feature", valid)
	if typ != "adr" || reason != "describes a decision" {
		t.Fatalf("suggestion = %q, %q", typ, reason)
	}
	if strings.Contains(rest, "SPEC-TYPE-SUGGESTION") {
		t.Fatalf("rest retained suggestion line: %q", rest)
	}
	if _, typ, _ := ExtractTypeSuggestion("SPEC-TYPE-SUGGESTION: unknown: x\n", "feature", valid); typ != "" {
		t.Fatalf("unknown type = %q", typ)
	}
	if _, typ, _ := ExtractTypeSuggestion("SPEC-TYPE-SUGGESTION: feature: x\n", "feature", valid); typ != "" {
		t.Fatalf("current type = %q", typ)
	}
}

func TestDocs(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "readme.md"), []byte("hello readme"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("agent rules"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ReadmeExcerpt(dir, 0); got != "hello readme" {
		t.Fatalf("ReadmeExcerpt() = %q", got)
	}
	if got := ReadmeExcerpt(dir, 5); got != "hello\n…" {
		t.Fatalf("truncated ReadmeExcerpt() = %q", got)
	}
	if got, name := AgentsExcerpt(dir); got != "agent rules" || name != "AGENTS.md" {
		t.Fatalf("AgentsExcerpt() = %q, %q", got, name)
	}
	if got, name := FindDoc(dir, "missing.md"); got != "" || name != "" {
		t.Fatalf("FindDoc(missing) = %q, %q", got, name)
	}
}
