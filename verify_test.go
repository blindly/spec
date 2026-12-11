package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func runVerifyCLI(args ...string) (int, string, string) {
	var out, errs bytes.Buffer
	code := run(append([]string{"verify"}, args...), &out, &errs)
	return code, out.String(), errs.String()
}

func verifyTestChecks(t *testing.T, st Store, config string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses shell check fixture")
	}
	writeFile(t, st, ".spec/config.yml", config)
	writeFile(t, st, "check.sh", "printf '%s\\n' \"$1\" >> checks-ran\nprintf 'stdout:%s\\n' \"$1\"\nprintf 'stderr:%s\\n' \"$1\" >&2\ntest \"$1\" != fail\n")
}

func assertVerifyRan(t *testing.T, st Store, want string) {
	t.Helper()
	path := filepath.Join(st.Root, "checks-ran")
	got, err := os.ReadFile(path)
	if want == "" && os.IsNotExist(err) {
		return
	}
	if err != nil || string(got) != want {
		t.Fatalf("checks ran in order %q, want %q (%v)", got, want, err)
	}
}

func requireVerifyOutput(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, fragment := range want {
		if !strings.Contains(got, fragment) {
			t.Fatalf("missing %q in:\n%s", fragment, got)
		}
	}
}

func TestVerifyFullStringAndMixedConfig(t *testing.T) {
	for _, tc := range []struct{ name, config string }{
		{"legacy", "verify: [sh check.sh 'first check', sh check.sh second, sh check.sh third]\n"},
		{"block", `verify:
  - sh check.sh 'first check'
  - command: sh check.sh second
    paths: ["src/**"]
  - paths:
      - web/**
      - "web?/**"
    command: "sh check.sh third"
`},
		{"flow", `verify: [sh check.sh 'first check', {command: sh check.sh second, paths: ["src/**"]}, {paths: ["web/**", "web?/**"], command: "sh check.sh third"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := setupRepo(t)
			verifyTestChecks(t, st, tc.config)
			code, out, errs := runVerifyCLI()
			if code != 0 || strings.Contains(out, "Skipped:") {
				t.Fatalf("verify exit %d:\n%s\n%s", code, out, errs)
			}
			assertVerifyRan(t, st, "first check\nsecond\nthird\n")
			requireVerifyOutput(t, out, "Verification mode: full", "Selected: sh check.sh second", "stdout:second", "All checks passed.")
			requireVerifyOutput(t, errs, "stderr:second")
		})
	}
}

const verifyMixedConfig = `verify:
  - command: sh check.sh parser
    paths: [internal/parser/**]
  - sh check.sh common
  - command: sh check.sh web
    paths: [internal/web/**, web/**]
`

func TestVerifySpecSelectionAndFallback(t *testing.T) {
	for _, tc := range []struct {
		name        string
		covers      []string
		wantRun     string
		wantMessage string
	}{
		{"specific file", []string{"web/main.js"}, "common\nweb\n", "Full verification is still needed"},
		{"overlapping glob", []string{"internal/pa?ser/*_test.go"}, "parser\ncommon\n", "Full verification is still needed"},
		{"covers directory", []string{"internal/parser/"}, "parser\ncommon\n", "Full verification is still needed"},
		{"unsupported overlap syntax", []string{"internal/[pw]*/file.go"}, "parser\ncommon\nweb\n", "Full verification is still needed"},
		{"missing coverage", nil, "parser\ncommon\nweb\n", "has no covers: paths"},
		{"blank coverage", []string{`""`}, "parser\ncommon\nweb\n", "has no covers: paths"},
		{"no mapped match", []string{"README.md"}, "parser\ncommon\nweb\n", "no mapped check matches"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := setupRepo(t)
			verifyTestChecks(t, st, verifyMixedConfig)
			s := liveFeature(t, st, "selection", tc.covers...)
			code, out, errs := runVerifyCLI(s.ID())
			if code != 0 {
				t.Fatalf("verify exit %d:\n%s\n%s", code, out, errs)
			}
			assertVerifyRan(t, st, tc.wantRun)
			requireVerifyOutput(t, out, "Verification mode: targeted", s.ID()+" covers:", "Selected: sh check.sh common", tc.wantMessage)
			if tc.wantMessage != "Full verification is still needed" {
				requireVerifyOutput(t, out, "warning:", "Fallback ran all configured checks.")
				if strings.Contains(out, "Full verification is still needed") {
					t.Fatalf("fallback ran every check:\n%s", out)
				}
			}
			if !strings.Contains(tc.wantRun, "web") {
				requireVerifyOutput(t, out, "Skipped:  sh check.sh web")
			}
		})
	}
}

func TestVerifyUnmappedOnlyFallsBack(t *testing.T) {
	st := setupRepo(t)
	verifyTestChecks(t, st, "verify: [sh check.sh common]\n")
	s := liveFeature(t, st, "selection", "main.go")
	code, out, errs := runVerifyCLI(s.ID())
	if code != 0 {
		t.Fatalf("verify exit %d: %s", code, errs)
	}
	requireVerifyOutput(t, out, "warning: no mapped check matches", "Fallback ran all configured checks.")
	assertVerifyRan(t, st, "common\n")
}

func TestVerifyConfigPrecedence(t *testing.T) {
	st := setupRepo(t)
	global := Store{Root: filepath.Dir(globalConfigPath())}
	writeFile(t, global, "config.yml", verifyMixedConfig)
	for _, tc := range []struct{ repo, want string }{
		{"", "parser\ncommon\nweb"},
		{"verify: [sh check.sh local]\n", "local"},
		{"verify: []\n", ""},
	} {
		writeFile(t, st, ".spec/config.yml", tc.repo)
		cfg := loadConfig(st.Root)
		if cfg.verifyErr != nil {
			t.Fatal(cfg.verifyErr)
		}
		got := strings.Join(verifyCommands(cfg.Verify), "\n")
		want := strings.ReplaceAll(tc.want, "\n", "\nsh check.sh ")
		if want != "" {
			want = "sh check.sh " + want
		}
		if got != want {
			t.Fatalf("repo config %q: got %q, want %q", tc.repo, got, want)
		}
	}
	writeFile(t, st, ".spec/config.yml", "verify: [true]\n")
	writeFile(t, global, "config.yml", "verify: [{command: true}]\n")
	if code, _, errs := runVerifyCLI(); code != 0 {
		t.Fatalf("valid repo value must override global: %s", errs)
	}
}

func TestVerifyConfigRejectsMalformedChecks(t *testing.T) {
	st := setupRepo(t)
	for _, tc := range []struct{ name, config, want string }{
		{"not a list", "verify: true", "expected [...]"},
		{"empty string", `verify: [true, " "]`, "command must not be empty"},
		{"empty item", "verify: [true,, true]", "empty item"},
		{"empty object", "verify: [{}]", "command must not be empty"},
		{"missing paths", "verify:\n  - command: true", "nonempty paths list"},
		{"empty paths", "verify: [{command: true, paths: []}]", "nonempty paths list"},
		{"empty pattern", `verify: [{command: true, paths: [""]}]`, "invalid paths pattern"},
		{"scalar paths", "verify:\n  - command: true\n    paths: src/**", "expected [...]"},
		{"list command", "verify: [{command: [true], paths: [src/**]}]", "invalid check command"},
		{"mapping pattern", "verify: [{command: true, paths: [key: value]}]", "invalid paths pattern"},
		{"unknown field", "verify:\n  - command: true\n    path: [src/**]", `unknown check field "path"`},
		{"duplicate field", "verify: [{command: true, paths: [src/**], paths: [web/**]}]", `duplicate check field "paths"`},
		{"bad indentation", "verify:\n  - command: true\n     paths: [src/**]", "expected an indented"},
		{"bad quote", "verify: [{command: sh -c 'oops, paths: [src/**]}]", "unterminated quote"},
		{"invalid wildcard", "verify: [{command: true, paths: [src/**.go]}]", "invalid paths pattern"},
		{"invalid character class", `verify: [{command: true, paths: ["src/[x].go"]}]`, "invalid paths pattern"},
		{"parent component", "verify: [{command: true, paths: [src/../outside]}]", "invalid paths pattern"},
		{"absolute path", "verify: [{command: true, paths: [/root/**]}]", "repository-relative"},
		{"drive path", "verify: [{command: true, paths: [C:/root/**]}]", "repository-relative"},
		{"backslash", `verify: [{command: true, paths: ['src\file']}]`, "repository-relative"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeFile(t, st, ".spec/config.yml", tc.config+"\n")
			for _, args := range [][]string{nil, {"--changed"}} {
				code, out, errs := runVerifyCLI(args...)
				if code == 0 || strings.Contains(out, "passed") || strings.Contains(out, "Selected:") {
					t.Fatalf("invalid configuration exit %d:\n%s\n%s", code, out, errs)
				}
				requireVerifyOutput(t, errs, "config.yml:", "verify:", tc.want)
			}
		})
	}
}

func TestVerifyChecksAreNotCachedAndAttemptAllOnFailure(t *testing.T) {
	st := setupRepo(t)
	verifyTestChecks(t, st, `verify:
  - command: sh check.sh fail
    paths: [src/**]
  - sh check.sh after
  - command: sh check.sh skipped
    paths: [web/**]
`)
	s := liveFeature(t, st, "selection", "src/main.go")
	for i := 0; i < 2; i++ {
		code, out, errs := runVerifyCLI(s.ID())
		if code == 0 || strings.Contains(out, "checks passed") {
			t.Fatalf("failing check exit %d:\n%s\n%s", code, out, errs)
		}
		requireVerifyOutput(t, out, "FAIL  sh check.sh fail", "PASS  sh check.sh after", "Skipped:  sh check.sh skipped", "Full verification is still needed")
	}
	assertVerifyRan(t, st, "fail\nafter\nfail\nafter\n")
}

func TestVerifyChangedUnion(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	if runtime.GOOS == "windows" {
		t.Skip("newline in filename")
	}
	verifyTestChecks(t, st, `verify:
  - command: sh check.sh staged
    paths: [staged.txt]
  - command: sh check.sh unstaged
    paths: ["un staged.txt"]
  - command: sh check.sh deleted
    paths: [deleted.txt]
  - command: sh check.sh old
    paths: [old/**]
  - command: sh check.sh new
    paths: [new/**]
  - command: sh check.sh untracked
    paths: ["un?tracked.txt"]
  - command: sh check.sh ignored
    paths: [ignored.txt]
  - sh check.sh common
`)
	writeFile(t, st, ".gitignore", "ignored.txt\n")
	for _, name := range []string{"staged.txt", "un staged.txt", "deleted.txt", "old/rename\nme.txt", "same.txt"} {
		writeFile(t, st, name, "baseline\n")
	}
	commit("baseline")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = st.Root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s (%v)", args, out, err)
		}
	}
	writeFile(t, st, "staged.txt", "staged\n")
	writeFile(t, st, "same.txt", "staged\n")
	git("add", "--", "staged.txt", "same.txt")
	// Restoring a staged path's HEAD content does not cancel its inclusion.
	writeFile(t, st, "same.txt", "baseline\n")
	writeFile(t, st, "un staged.txt", "unstaged\n")
	if err := os.Remove(filepath.Join(st.Root, "deleted.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(st.Root, "new"), 0o755); err != nil {
		t.Fatal(err)
	}
	git("mv", "--", "old/rename\nme.txt", "new/rename with space.txt")
	writeFile(t, st, "un\ntracked.txt", "untracked\n")
	writeFile(t, st, "ignored.txt", "ignored\n")
	paths, err := verifyChangedPaths(st.Root)
	want := []string{"deleted.txt", "new/rename with space.txt", "old/rename\nme.txt", "same.txt", "staged.txt", "un\ntracked.txt", "un staged.txt"}
	if err != nil || !reflect.DeepEqual(paths, want) {
		t.Fatalf("changed paths: got %q, want %q: %v", paths, want, err)
	}
	// Discovery and command execution are independent of the invoking subdir.
	if err := os.Chdir(filepath.Join(st.Root, "new")); err != nil {
		t.Fatal(err)
	}
	code, out, errs := runVerifyCLI("--changed")
	if code != 0 {
		t.Fatalf("verify exit %d:\n%s\n%s", code, out, errs)
	}
	requireVerifyOutput(t, out, "Verification mode: targeted", "staged, unstaged, and untracked non-ignored changes", "Skipped:  sh check.sh ignored", "Full verification is still needed")
	assertVerifyRan(t, st, "staged\nunstaged\ndeleted\nold\nnew\nuntracked\ncommon\n")
}

func TestVerifyChangedEmptyFallsBack(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	verifyTestChecks(t, st, verifyMixedConfig)
	commit("baseline")
	code, out, errs := runVerifyCLI("--changed")
	if code != 0 {
		t.Fatalf("verify exit %d: %s", code, errs)
	}
	requireVerifyOutput(t, out, "warning: no changed paths found", "Fallback ran all configured checks.")
	assertVerifyRan(t, st, "parser\ncommon\nweb\n")
}

func TestVerifyErrorsAndEmptyConfiguration(t *testing.T) {
	st := setupRepo(t)
	writeFile(t, st, ".spec/config.yml", "verify: []\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"FEAT-999"}, "unknown spec"},
		{[]string{"--changed", "FEAT-001"}, "usage: spec verify"},
		{[]string{"FEAT-001", "--changed"}, "usage: spec verify"},
		{[]string{"--changed", "--changed"}, "usage: spec verify"},
		{[]string{"FEAT-001", "EXTRA"}, "usage: spec verify"},
		{[]string{"--typo"}, "usage: spec verify"},
		{[]string{"--changed"}, "fix the Git worktree or run full `spec verify`"},
	} {
		code, out, errs := runVerifyCLI(tc.args...)
		if code == 0 || strings.Contains(out, "passed") {
			t.Fatalf("verify %v exit %d:\n%s\n%s", tc.args, code, out, errs)
		}
		requireVerifyOutput(t, errs, tc.want)
	}
	code, out, errs := runVerifyCLI()
	if code != 0 || strings.Contains(out, "passed") {
		t.Fatalf("empty suite exit %d:\n%s\n%s", code, out, errs)
	}
	requireVerifyOutput(t, out, "No verify commands configured (set `verify: [cmd, ...]` in config).")
}

func TestVerifyGlobs(t *testing.T) {
	for _, tc := range []struct {
		a, b          string
		literal, want bool
	}{
		{"*.go", "main.go", true, true},
		{"*.go", "src/main.go", true, false},
		{"**/*.go", "main.go", true, true},
		{"**/*.go", "src/deep/file.go", true, true},
		{"src/**/file?.go", "src/fileé.go", true, true},
		{"src/**/file?.go", "src/deep/file.go", true, false},
		{"src/**/file?.go", "src/deep/file\n.go", true, true},
		{"other/main.go", "**/main.go", true, false},
		{"src/**/main.go", "src/**/other.go", false, false},
		{"src/**/main.go", "src/*/*.go", false, true},
		{"src/**/main.go", "**/src/main.go", false, true},
		{"src/**/main.go", "web/**", false, false},
		{"src/**/main.go", "src/main.go", false, true},
		{"src/a?c*", "src/*d", false, true},
		{"src/a?c", "src/*d", false, false},
	} {
		t.Run(tc.a+" vs "+tc.b, func(t *testing.T) {
			if got := verifyGlobsOverlap(strings.Split(tc.a, "/"), strings.Split(tc.b, "/"), tc.literal); got != tc.want {
				t.Fatalf("literal=%v: overlap %v, want %v", tc.literal, got, tc.want)
			}
		})
	}
}

func TestVerifyApplyRunsFullSuite(t *testing.T) {
	for _, noVerify := range []bool{false, true} {
		st := setupRepo(t)
		const config = `verify:
  - command: sh check.sh fail
    paths: [unrelated/**]
  - command: sh check.sh after
    paths: [different.go]
`
		verifyTestChecks(t, st, config)
		fakeApplyAgent(t, st, config)
		s, err := st.Create("feature", "apply", "# Apply\n\nConcrete feature text.\n", map[string][]string{"status": {"accepted"}, "covers": {"different.go"}})
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("FAKE_IMPLEMENT", s.ID())
		var out bytes.Buffer
		err = cmdApply(strings.NewReader(""), &out, io.Discard, []string{s.ID()}, applyOpts{NoVerify: noVerify, NoReview: true})
		if noVerify {
			if err != nil {
				t.Fatalf("apply --no-verify: %v\n%s", err, &out)
			}
			assertVerifyRan(t, st, "")
		} else {
			if err == nil {
				t.Fatalf("apply missed failing mapped check:\n%s", &out)
			}
			requireVerifyOutput(t, out.String(), "verify failed")
			assertVerifyRan(t, st, "fail\nafter\n")
		}
	}
}

func TestVerifyCommitAndPrecheckIsolation(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	verifyTestChecks(t, st, `pre_commit: [sh check.sh pre]
verify:
  - command: sh check.sh fail
    paths: [unrelated/**]
  - command: sh check.sh after
    paths: [different.go]
`)
	commit("baseline")
	writeFile(t, st, "different.go", "package test\n")
	if err := cmdPrecheck(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	assertVerifyRan(t, st, "pre\n")
	var out bytes.Buffer
	if err := cmdCommit(&out, io.Discard, []string{"--verify", "-m", "fix: verify gate"}); err == nil || !strings.Contains(err.Error(), "verify checks failed") {
		t.Fatalf("commit --verify must fail: %v\n%s", err, &out)
	}
	assertVerifyRan(t, st, "pre\npre\nfail\nafter\n")
	if got := strings.TrimSpace(lastCommitMsg(t, st)); got != "baseline" {
		t.Fatalf("commit bypassed verify: %q", got)
	}
}

func TestVerifyChangedWithUnbornHeadAndBrokenIndex(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st) // no commits yet
	verifyTestChecks(t, st, verifyMixedConfig)
	writeFile(t, st, "web/index.js", "// new file\n")
	if _, err := (diffGit{root: st.Root}).run("add", "--", "web/index.js"); err != nil {
		t.Fatal(err)
	}
	code, out, errs := runVerifyCLI("--changed")
	if code != 0 {
		t.Fatalf("unborn branch with staged changes: %d\n%s\n%s", code, out, errs)
	}
	requireVerifyOutput(t, out, "Skipped:  sh check.sh parser", "Full verification is still needed")
	assertVerifyRan(t, st, "common\nweb\n")
	writeFile(t, st, "corrupt-index", "this is not a valid Git index, but is long enough that Git tries to parse it\n")
	t.Setenv("GIT_INDEX_FILE", filepath.Join(st.Root, "corrupt-index"))
	code, out, errs = runVerifyCLI("--changed")
	if code == 0 || strings.Contains(out, "passed") {
		t.Fatalf("corrupt index exit %d:\n%s\n%s", code, out, errs)
	}
	requireVerifyOutput(t, errs, "cannot determine staged changes", "fix the Git worktree")
	assertVerifyRan(t, st, "common\nweb\n")
}

func TestVerifyHelp(t *testing.T) {
	for _, args := range [][]string{{"verify", "--help"}, {"help", "verify"}} {
		var out bytes.Buffer
		if code := run(args, &out, io.Discard); code != 0 {
			t.Fatalf("%v: exit %d", args, code)
		}
		requireVerifyOutput(t, out.String(), "spec verify <id>", "spec verify --changed", "covers:", "command:", "paths:", "no mapped match", "interim feedback", "full gate", "commit --verify")
	}
}
