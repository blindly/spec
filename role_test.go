package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdreview"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestRoleInDriftReviewPrompt(t *testing.T) {
	st, _, _ := repofixture.DriftedSpec(t)
	testutil.WriteFile(t, st, ".spec/role.md", "Senior Go engineer; minimal diffs.")
	promptFile := testutil.FakeReviewAgent(t, st, "VERDICT: accurate\nREASON: still accurate\n")
	var out bytes.Buffer
	if err := cmdreview.CmdDrift(strings.NewReader(""), &out, &out, []string{"--review"}); err != nil {
		t.Fatal(err)
	}
	prompt, err := os.ReadFile(promptFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(prompt), "Development role (follow this persona and these conventions):\nSenior Go engineer; minimal diffs.") {
		t.Fatal("role absent from drift review")
	}
}
