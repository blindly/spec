package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestCheckPersonaMissingFails(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.WriteFile(t, st, ".spec/config.yml", "version: 1\npersona: ghost\n")
	var out bytes.Buffer
	if code := run([]string{"check", "--repo"}, &out, io.Discard); code == 0 {
		t.Fatalf("missing persona must fail check, got 0:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "ghost") || !strings.Contains(out.String(), "personas/ghost.md") {
		t.Fatalf("want actionable missing-persona message, got:\n%s", out.String())
	}
}

func TestStatusShowsMissingPersona(t *testing.T) {
	st := repofixture.Setup(t)
	_ = st
	testutil.WriteFile(t, st, ".spec/config.yml", "version: 1\npersona: ghost\n")
	var out bytes.Buffer
	if code := run([]string{"status"}, &out, io.Discard); code != 0 {
		t.Fatal("status should not fail")
	}
	if !strings.Contains(out.String(), "MISSING") {
		t.Fatalf("status should flag the missing persona:\n%s", out.String())
	}
}
