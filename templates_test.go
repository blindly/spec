package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestNewHelpDocumentsRepositoryTemplates(t *testing.T) {
	for _, args := range [][]string{{"help", "new"}, {"new", "--help"}} {
		var out bytes.Buffer
		if code := run(args, &out, io.Discard); code != 0 {
			t.Fatalf("%v exited %d", args, code)
		}
		for _, want := range []string{
			".spec/templates/<type>.md",
			"project, feature, task, or adr",
			"Ideas always use the built-in template",
			"{{.Title}}",
			"frontmatter",
		} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%v output missing %q:\n%s", args, want, out.String())
			}
		}
	}
}
