package main

import (
	"bytes"
	"io"
	"testing"

	"github.com/blindly/spec/internal/testutil"
)

func TestVerifyHelp(t *testing.T) {
	for _, args := range [][]string{{"verify", "--help"}, {"help", "verify"}} {
		var out bytes.Buffer
		if code := run(args, &out, io.Discard); code != 0 {
			t.Fatalf("%v: exit %d", args, code)
		}
		testutil.RequireText(t, out.String(), "spec verify <id>", "spec verify --changed", "covers:", "command:", "paths:", "no mapped match", "interim feedback", "full gate", "commit --verify")
	}
}
