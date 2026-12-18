package main

import (
	"bytes"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestReviewFindingsNotPrefixedAsError(t *testing.T) {
	// run() must not print "error:" for the findings exit — findings are the
	// review's output, not a failure.
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st, _, _, _ := repofixture.ReviewRepo(t, "### low — app.go:1 — nit\nverdict: findings\n", "agent_cmd")
	testutil.WriteFile(t, st, "app.go", "package app // v2\n")
	var out, errs bytes.Buffer
	code := run([]string{"review"}, &out, &errs)
	if code != 1 {
		t.Fatalf("run exit = %d, want 1", code)
	}
	if strings.Contains(errs.String(), "error:") {
		t.Fatalf("findings reported as error:\n%s", errs.String())
	}
}
