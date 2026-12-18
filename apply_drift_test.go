package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestApplyPromptListsStaleSpecs(t *testing.T) {
	st, s, _ := repofixture.DriftedSpec(t)
	testutil.FeatureWithStatus(t, st, "next", "accepted")
	var buf bytes.Buffer
	if err := cmdspec.CmdApply(strings.NewReader(""), &buf, io.Discard, []string{"FEAT-002"}, cmdspec.ApplyOpts{Print: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "may already be out of date") || !strings.Contains(buf.String(), s.ID()+" (app.go)") {
		t.Fatalf("apply prompt should list possibly-stale specs:\n%s", buf.String())
	}
}
