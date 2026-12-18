package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdconfig"
	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestAgentClassHarnesses(t *testing.T) {
	for _, worktree := range []bool{false, true} {
		t.Run(fmt.Sprintf("worktree=%t", worktree), func(t *testing.T) {
			st := repofixture.Setup(t)
			commit := testutil.GitInit(t, st)
			target := testutil.FeatureWithStatus(t, st, "Implement", "accepted")
			covered := testutil.FeatureWithStatus(t, st, "Existing behavior", "implemented")
			spec := st.Get(covered)
			if err := repo.SetSpecMeta(spec, map[string][]string{"covers": {"code.go"}}); err != nil {
				t.Fatal(err)
			}
			testutil.WriteFile(t, st, "code.go", "original\n")
			testutil.FakeApplyAgent(t, st, "")
			t.Setenv("FAKE_IMPLEMENT", target)
			t.Setenv("FAKE_WRITE", "code.go")
			t.Setenv("EXTRA", "must not leak into class launches")
			t.Setenv("BASE_ONLY", "base")
			log := filepath.Join(t.TempDir(), "harness.log")
			t.Setenv("PATH", st.Root+string(os.PathListSeparator)+os.Getenv("PATH"))
			testutil.WriteFile(t, st, "claude", fmt.Sprintf(`#!/bin/sh
test "$1" = '-p' && test -n "$2" && test ! -t 0 && test -z "${EXTRA+x}" || exit 1
printf 'design\n' >> '%s'
printf '# Design output\n'
`, log))
			if err := os.Chmod(filepath.Join(st.Root, "claude"), 0o755); err != nil {
				t.Fatal(err)
			}
			testutil.WriteFile(t, st, "implement.sh", fmt.Sprintf(`test ! -t 0 && test -z "${EXTRA+x}" && test -z "${BASE_ONLY+x}" && test "$TOKEN" = fixture-value || exit 1
printf 'implementation\n' >> '%s'
exec sh ./fakeagent.sh
`, log))
			testutil.WriteFile(t, st, "base.sh", fmt.Sprintf(`test ! -t 0 && test "$BASE_ONLY" = base && test -z "${FAKE_IMPLEMENT+x}" || exit 1
cat >/dev/null
printf 'base\n' >> '%s'
printf 'VERDICT: accurate\nREASON: existing behavior still holds\n'
`, log))
			testutil.WriteAgentConfigs(t, st, `design_agent: claude
design_agent_env: []
design_agent_timeout: 5
implementation_agent_cmd: sh ./implement.sh
implementation_agent_env: [FAKE_IMPLEMENT, FAKE_WRITE, TOKEN=class_token]
implementation_agent_timeout: 6
agent_cmd: sh ./base.sh
agent_env: [BASE_ONLY]
agent_timeout: 7
`, "design_agent_cmd: sh wrong.sh\n")
			if err := cmdspec.CmdDraftFeature(io.Discard, io.Discard, "Draft via design"); err != nil {
				t.Fatal(err)
			}
			commit("fixture")
			if err := repo.SetFactIn(repo.SecretsPath(st.Root), 0o600, "class_token", "fixture-value"); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err := cmdspec.CmdApply(strings.NewReader(""), &out, io.Discard, []string{target}, cmdspec.ApplyOpts{Worktree: worktree})
			if err != nil || !strings.Contains(out.String(), "ACCURATE") {
				t.Fatalf("apply and drift review: %v\n%s", err, out.String())
			}
			got, err := os.ReadFile(log)
			if err != nil || string(got) != "design\nimplementation\nbase\n" {
				t.Fatalf("observed launches: %q, %v", got, err)
			}
			var report bytes.Buffer
			if err := cmdconfig.CmdConfig(&report, io.Discard, nil); err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"agents.design.harness: claude", "agents.design.env: minimal", "agents.design.timeout: 5s",
				"agents.implementation.harness: custom command", "agents.implementation.env: minimal + [FAKE_IMPLEMENT, FAKE_WRITE, TOKEN]", "agents.implementation.timeout: 6s",
				"agents.base.env: minimal + [BASE_ONLY]", "agents.base.timeout: 7s"} {
				if !strings.Contains(report.String(), want) {
					t.Errorf("missing %q in report", want)
				}
			}
		})
	}
}
