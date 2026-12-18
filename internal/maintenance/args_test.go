package maintenance

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
)

func TestSplitArgs(t *testing.T) {
	cases := map[string][]string{
		"mycli --model 'gpt 5' {prompt}": {"mycli", "--model", "gpt 5", "{prompt}"},
		`mycli "say \"hi\"" x`:           {"mycli", `say "hi"`, "x"},
		`mycli "a\\b"`:                   {"mycli", `a\b`},
		`mycli a\ b`:                     {"mycli", "a b"},
		"go test ./...":                  {"go", "test", "./..."},
		"  spaced   out  ":               {"spaced", "out"},
		"x '' y":                         {"x", "", "y"},
		"pre'mid dle'post":               {"premid dlepost"},
		"":                               nil,
	}
	for in, want := range cases {
		got, err := git.SplitArgs(in)
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%q: got %q want %q", in, got, want)
		}
	}
	for _, bad := range []string{"mycli 'open", `mycli "open`} {
		if _, err := git.SplitArgs(bad); err == nil {
			t.Fatalf("%q: expected unterminated-quote error", bad)
		}
	}
}

func TestUnquoteKeepsInnerQuotes(t *testing.T) {
	if got := config.Unquote(`"mycli --model 'gpt 5' {prompt}"`); got != "mycli --model 'gpt 5' {prompt}" {
		t.Fatalf("got %q", got)
	}
	if got := config.Unquote("mycli --model 'gpt 5' {prompt}"); got != "mycli --model 'gpt 5' {prompt}" {
		t.Fatalf("unquoted value changed: %q", got)
	}
}

func TestAgentCmdQuotedArgs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := testutil.SetupFiles(t)
	// fake agent prints its 1st arg; must arrive as one argument with a space
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\nprintf '%s' \"$1\"\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+" 'gpt 5' {prompt}\n"), 0o644)
	ag, err := agent.Resolve(config.LoadConfig(st.Root))
	if err != nil || ag == nil {
		t.Fatalf("resolve: %v", err)
	}
	out, err := ag.Run("hello", st.Root, 10)
	if err != nil {
		t.Fatal(err)
	}
	if out != "gpt 5" {
		t.Fatalf("quoted arg split: %q", out)
	}
	// unterminated quote → error, nothing runs
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+" 'gpt {prompt}\n"), 0o644)
	if _, err := agent.Resolve(config.LoadConfig(st.Root)); err == nil || !strings.Contains(err.Error(), "unterminated") {
		t.Fatalf("expected unterminated-quote error, got %v", err)
	}
}

func TestVerifyQuotedArgsAndBadQuote(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	st := testutil.SetupFiles(t)
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"),
		[]byte("verify: [sh -c 'test \"$0\" = \"a b\"' 'a b']\n"), 0o644)
	if err := CmdVerify(nil, io.Discard, io.Discard); err != nil {
		t.Fatalf("quoted verify arg failed: %v", err)
	}
	marker := filepath.Join(st.Root, "ran")
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"),
		[]byte("verify: [touch "+marker+", sh -c 'oops]\n"), 0o644)
	var out bytes.Buffer
	if err := CmdVerify(nil, &out, io.Discard); err == nil || !strings.Contains(err.Error(), "unterminated") {
		t.Fatalf("expected quoting error, got %v", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a verify command ran despite a quoting error")
	}
}

func TestParseListQuoted(t *testing.T) {
	cases := map[string][]string{
		"[a, b, c]":                   {"a", "b", "c"},
		`["spec validate", "go vet"]`: {"spec validate", "go vet"},
		`['x y', z]`:                  {"x y", "z"},
		`["a,b", c]`:                  {"a,b", "c"}, // commas inside quotes don't split
		`[sh -c 'test -z "$(gofmt -l .)"', go vet ./...]`: {`sh -c 'test -z "$(gofmt -l .)"'`, "go vet ./..."},
	}
	for in, want := range cases {
		if got := config.ParseList(in); !reflect.DeepEqual(got, want) {
			t.Fatalf("parseList(%q) = %v, want %v", in, got, want)
		}
	}
}
