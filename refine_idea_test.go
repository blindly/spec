package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestInboxRefineHelp(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"inbox", "refine", "--help"}, &out, &errOut); code != 0 {
		t.Fatalf("help exit %d: %s", code, errOut.String())
	}
	text := out.String()
	for _, want := range []string{"spec inbox refine", "raw active inbox idea", "already-refined", "discarded, archived, and deferred", "exits nonzero"} {
		if !strings.Contains(text, want) {
			t.Fatalf("help missing %q:\n%s", want, text)
		}
	}
}
