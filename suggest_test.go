package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestSuggestCleanHelp(t *testing.T) {
	var out, errs bytes.Buffer
	if code := run([]string{"config", "suggest", "--help"}, &out, &errs); code != 0 {
		t.Fatalf("help exited %d: %s", code, &errs)
	}
	shown := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{"root package.json", "scripts.clean", "Makefile", "may delete files", "Review", "Applying configuration does not run cleanup"} {
		if !strings.Contains(shown, want) {
			t.Errorf("help missing %q", want)
		}
	}
}
