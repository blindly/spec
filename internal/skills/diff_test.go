package skills

import (
	"bytes"
	"strings"
	"testing"
)

func TestUnifiedDiffAndDispatch(t *testing.T) {
	got := UnifiedDiff("a", "b", []byte("one\ntwo\nthree\n"), []byte("one\nTWO\nthree\n"))
	for _, want := range []string{"--- a", "+++ b", "-two", "+TWO", " one", " three"} {
		if !strings.Contains(got, want) {
			t.Fatalf("diff missing %q:\n%s", want, got)
		}
	}
}

func TestDiffFileSets(t *testing.T) {
	var out bytes.Buffer
	DiffFileSets(&out, "installed", map[string][]byte{
		"same":  []byte("x\n"),
		"onlyA": []byte("a\n"),
		"edit":  []byte("old\n"),
	}, "source", map[string][]byte{
		"same":  []byte("x\n"),
		"onlyB": []byte("b\n"),
		"edit":  []byte("new\n"),
	})
	for _, want := range []string{"only in installed: onlyA", "only in source: onlyB", "-old", "+new"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("diff missing %q:\n%s", want, out.String())
		}
	}
}

func TestTrailingNewlineAndLCS(t *testing.T) {
	got := UnifiedDiff("a", "b", []byte("same\n"), []byte("same\nextra\n"))
	if !strings.Contains(got, "+extra") {
		t.Fatalf("added line not rendered: %q", got)
	}
	ops := DiffOps([]string{"a", "b", "c"}, []string{"a", "x", "c"})
	if len(ops) != 4 || ops[1].Kind != '-' || ops[2].Kind != '+' {
		t.Fatalf("ops: %+v", ops)
	}
}
