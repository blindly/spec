package main

import (
	"bytes"
	"io"
	"testing"

	"github.com/blindly/spec/internal/cmdhelp"
	"github.com/blindly/spec/internal/testutil"
)

func TestSpecDiffHelpAndCompletion(t *testing.T) {
	for _, args := range [][]string{{"help", "diff"}, {"diff", "--help"}, {"help"}} {
		var out bytes.Buffer
		if code := run(args, &out, io.Discard); code != 0 {
			t.Fatalf("%v: failure %d", args, code)
		}
		testutil.WantText(t, out.String(), "spec diff [--staged|--base <ref>] [--patch] [--json]", "pre-commit orientation", "which covering specs changed", "unrelated spec update", "compacts long shared", "JSON retains complete ID arrays", "Read-only git diff")
	}
	testutil.WantText(t, cmdhelp.BashCompletion(), `diff) f="--staged --base --patch --json"`)
	testutil.WantText(t, cmdhelp.ZshCompletion(), "diff) compadd -- --staged --base --patch --json")
	for _, flag := range []string{"staged", "base", "patch", "json"} {
		testutil.WantText(t, cmdhelp.FishCompletion(), "'__fish_seen_subcommand_from diff' -l "+flag)
	}
}
