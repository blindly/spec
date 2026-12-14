package git

import (
	"reflect"
	"testing"
)

func TestPushArgv(t *testing.T) {
	for _, tc := range []struct {
		name    string
		command string
		ref     string
		force   bool
		want    []string
	}{
		{"default", "", "main", false, []string{"git", "push", "origin", "main"}},
		{"default force", "", "main", true, []string{"git", "push", "--force-with-lease", "origin", "main"}},
		{"branch template", "git push gitea {branch}", "dev", false, []string{"git", "push", "gitea", "dev"}},
		{"ref template", "git push {ref}", "v1", false, []string{"git", "push", "v1"}},
		{"force token", "git push {force} origin {branch}", "main", true, []string{"git", "push", "--force-with-lease", "origin", "main"}},
		{"force token dropped", "git push {force} origin {branch}", "main", false, []string{"git", "push", "origin", "main"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := PushArgv(tc.command, tc.ref, tc.force)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
	if _, err := PushArgv("sh push.sh", "main", true); err == nil {
		t.Fatal("force against a non-git command should error")
	}
}

func TestGateRemoteAndTarget(t *testing.T) {
	if got := GateRemote(""); got != "origin" {
		t.Errorf("default remote = %q", got)
	}
	if got := GateRemote("git push gitea {branch}"); got != "gitea" {
		t.Errorf("gitea remote = %q", got)
	}
	argv, _ := PushArgv("git push gitea main:refs/heads/deploy", "main", false)
	if target, ok := PushTarget(argv, "main", false); !ok || target != "refs/heads/deploy" {
		t.Errorf("target = %q ok=%v", target, ok)
	}
	if got := ShortRef("refs/heads/main"); got != "main" {
		t.Errorf("ShortRef = %q", got)
	}
}

func TestOutputLinesAndCoverage(t *testing.T) {
	if got := OutputLines("a\nb\r\n\n"); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("OutputLines = %v", got)
	}
	if outside, covered := CoveragePathFlags([]string{"specs/x.md", "a.go"}); !outside || !covered {
		t.Errorf("outside=%v covered=%v", outside, covered)
	}
	if outside, covered := CoveragePathFlags([]string{"specs/x.md", ".spec/config.yml"}); outside || !covered {
		t.Errorf("specs-only outside=%v covered=%v", outside, covered)
	}
}

func TestAttestation(t *testing.T) {
	for _, tc := range []struct {
		msg  string
		want bool
	}{
		{"fix: something\n\nbody", true},
		{"fix(scope): something", true},
		{"feat: something", false},
		{"refactor!: breaking", false},
		{"feat: x\n\nSpec-Exempt: generated", true},
		{"chore(deps)!: bump", false},
	} {
		if got := SpecExemptMessage(tc.msg); got != tc.want {
			t.Errorf("SpecExemptMessage(%q) = %v, want %v", tc.msg, got, tc.want)
		}
	}
}
