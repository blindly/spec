package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

// FEAT-117: spec audit runs the audit: list — non-gating health checks.
func TestAudit(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	commit("baseline")
	var out bytes.Buffer

	// unconfigured → friendly no-op
	if err := cmdAudit(&out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No audit commands") {
		t.Fatalf("want the unconfigured message:\n%s", out.String())
	}

	// clean run → PASS lines and exit 0
	writeFile(t, st, ".spec/config.yml", "audit: [git status, git version]\n")
	out.Reset()
	if err := cmdAudit(&out, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"PASS  git status", "PASS  git version", "Audit clean."} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q:\n%s", want, out.String())
		}
	}
}

// A command that runs and exits non-zero reports a finding (WARN).
func TestAuditFinding(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	commit("baseline")
	writeFile(t, st, ".spec/config.yml", "audit: [git badcommand, git status]\n")
	var out bytes.Buffer
	err := cmdAudit(&out, io.Discard)
	if err == nil {
		t.Fatal("a finding must exit non-zero")
	}
	if !strings.Contains(err.Error(), "finding") {
		t.Fatalf("error should count findings: %v", err)
	}
	// all commands run even after a finding
	if !strings.Contains(out.String(), "WARN  git badcommand") ||
		!strings.Contains(out.String(), "PASS  git status") {
		t.Fatalf("want WARN then PASS:\n%s", out.String())
	}
}

// A command that cannot start is a broken check (FAIL), not a finding.
func TestAuditBrokenCheck(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	commit("baseline")
	writeFile(t, st, ".spec/config.yml", "audit: [no-such-binary-hopefully]\n")
	var out bytes.Buffer
	err := cmdAudit(&out, io.Discard)
	if err == nil {
		t.Fatal("a broken check must exit non-zero")
	}
	if !strings.Contains(out.String(), "FAIL  no-such-binary-hopefully") {
		t.Fatalf("want FAIL line:\n%s", out.String())
	}
	if strings.Contains(err.Error(), "finding") && !strings.Contains(err.Error(), "could not run") {
		t.Fatalf("broken check should not be counted as a finding: %v", err)
	}
}

// audit is a default preset-save key but not risk-gated.
func TestAuditPresetKey(t *testing.T) {
	found := false
	for _, k := range presetKeys {
		if k == "audit" {
			found = true
		}
	}
	if !found {
		t.Fatal("audit missing from presetKeys")
	}
	if presetRiskyKeys["audit"] {
		t.Fatal("audit must not be risk-gated")
	}
}
