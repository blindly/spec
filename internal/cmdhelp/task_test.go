package cmdhelp

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/git"
)

func TestTaskCompletion(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish"} {
		var script bytes.Buffer
		err := CmdCompletion(&script, io.Discard, []string{shell})
		for _, types := range []string{"adr feature idea project task", "adr feature project task"} {
			if err != nil || !strings.Contains(script.String(), types) {
				t.Errorf("%s completion omitted %q: %v", shell, types, err)
			}
		}
	}
	for _, kind := range []string{"spec-type", "promotable-type"} {
		if !git.ContainsStr(CompleteCandidates(kind), "task") {
			t.Errorf("%s omitted task", kind)
		}
	}
	for _, kind := range []string{"bug", "refactor", "migration", "investigation", "chore"} {
		if !git.ContainsStr(CompleteCandidates("task-kind"), kind) {
			t.Errorf("task-kind omitted %s", kind)
		}
	}
	if git.ContainsStr(CompleteCandidates("promotable-type"), "idea") || git.ContainsStr(CompleteCandidates("promotable-type"), "imported") {
		t.Fatal("promotion completion offered an invalid type")
	}
}
