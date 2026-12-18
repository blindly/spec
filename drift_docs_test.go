package main

import (
	"os"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmddoc"
	"github.com/blindly/spec/internal/cmdhelp"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
)

func TestDriftReviewAutoApplyDocs(t *testing.T) {
	for _, want := range []string{"drift_review", "--no-auto-apply"} {
		if !strings.Contains(cmddoc.CommandDocByName["drift"], want) {
			t.Fatalf("drift help missing %q", want)
		}
		if !strings.Contains(config.GlobalConfigTemplate, "drift_review") || !strings.Contains(config.RepoConfigTemplate, "drift_review") {
			t.Fatal("config templates missing drift_review")
		}
	}
	if !git.ContainsStr(cmdhelp.CompletionTable["drift"].Flags, "--no-auto-apply") {
		t.Fatal("drift completion missing --no-auto-apply")
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), "drift_review") {
		t.Fatal("README missing drift_review")
	}
}
