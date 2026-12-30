package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestManagedRedTeamAccept(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake review agent")
	}
	if _, err := exec.LookPath("python"); err != nil {
		if _, err := exec.LookPath("python3"); err != nil {
			t.Skip("no Python for skill hooks")
		}
	}
	// Use the actual dispatcher at both sides of the managed hook. The
	// deliberately different name checks that the shim need not use PATH.
	bin := filepath.Join(t.TempDir(), "spec-under-test")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build spec: %v\n%s", err, out)
	}

	for _, tc := range []struct {
		name, response, want string
		blocked, global      bool
	}{
		{"critical", `[{"id":"FEAT-001","section":"Design","severity":"critical","status":"demonstrated","title":"Empty input deadlocks","evidence":"The design waits for a record that cannot arrive."}]`, "blocking: critical (demonstrated) — FEAT-001 / Design", true, false},
		{"warnings", `[{"id":"FEAT-001","section":"Design","severity":"medium","status":"likely","title":"Slow retry","evidence":"Retry has no backoff."},{"id":"ADR-001","section":"Decision","severity":"high","status":"likely","title":"Unsupported storage","evidence":"Some stores cannot satisfy the ordering requirement."},{"id":"FEAT-001","section":"Design","severity":"low","status":"hypothesis","title":"Confusing error","evidence":"The retry message may mislead."}]`, "warning: high (likely) — ADR-001 / Decision", false, true},
		{"clean", `[]`, "red-team: no findings", false, false},
		{"invalid response", `not a review`, "reviewer did not return a JSON array", false, false},
		{"agent error", ``, "red-team: review agent failed", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := repofixture.Setup(t)
			feature := testutil.FeatureWithStatus(t, st, "batch design", "proposed")
			adr := "ADR-001"
			testutil.WriteFile(t, st, "specs/adr/ADR-001-test.md", "---\nid: ADR-001\ntype: adr\nstatus: proposed\n---\n# A decision\n\n## Decision\nUse sequential storage.\n")
			task := repofixture.TaskWithStatus(t, st, "irrelevant task", "proposed").ID()
			testutil.WriteBody(t, st, feature, "# Batch design\n\n## Design\nWait for at least one input record.\n")
			before := make(map[string]string)
			for _, id := range []string{feature, adr, task} {
				before[id] = st.Get(id).Body
			}

			cfg := "review_agent_cmd: sh ./reviewer.sh\nagent_cmd: sh ./must-not-run\n"
			globalCfg := "agent: claude\n"
			if tc.global {
				globalCfg += "pre_accept_skills: [red-team]\n"
			} else {
				cfg += "pre_accept_skills: [red-team]\n"
			}
			testutil.WriteGlobalConfig(t, globalCfg)
			testutil.WriteFile(t, st, ".spec/config.yml", cfg)
			testutil.WriteFile(t, st, "review-response.json", tc.response)
			script := `set -eu
printf 'invoked\n' >> review-calls
cat > review-prompt.txt
# The reviewer must see both design specs in their pre-accept state.
grep -q '^status: proposed$' specs/features/FEAT-001-*.md
grep -q '^status: proposed$' specs/adr/ADR-001-test.md
cat review-response.json
`
			if tc.name == "agent error" {
				script += "exit 8\n"
			}
			testutil.WriteFile(t, st, "reviewer.sh", script)
			if err := cmdskill.CmdSync(io.Discard, io.Discard, []string{"--global"}); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, "accept", feature, task, adr)
			cmd.Dir = st.Root
			output, err := cmd.CombinedOutput()
			if (err != nil) != tc.blocked {
				t.Fatalf("accept: %v\n%s", err, output)
			}
			text := string(output)
			testutil.WantText(t, text, "pre-accept red-team", "reviewing "+feature+" (feature)", "reviewing "+adr+" (adr)", task+" skipped (task is out of scope)", tc.want)
			if tc.name == "warnings" {
				testutil.WantText(t, text, "warning: medium", "warning: low", "OK    pre-accept red-team")
				if strings.Index(text, "warning: high") > strings.Index(text, "→ accepted") {
					t.Fatal("findings were not streamed before acceptance")
				}
			}
			calls, err := os.ReadFile(filepath.Join(st.Root, "review-calls"))
			if err != nil || string(calls) != "invoked\n" {
				t.Fatalf("expected one batch review: %q, %v", calls, err)
			}
			prompt, err := os.ReadFile(filepath.Join(st.Root, "review-prompt.txt"))
			if err != nil {
				t.Fatal(err)
			}
			testutil.WantText(t, string(prompt), "Steelman", "Wait for at least one input record", "Use sequential storage", "Do not run tools or change files")
			if strings.Contains(string(prompt), task) {
				t.Fatal("task was sent to the review agent")
			}
			status := "accepted"
			if tc.blocked {
				status = "proposed"
			}
			for id, body := range before {
				s := st.Get(id)
				unchanged := s.Body == body
				if !tc.blocked {
					// Accept itself normalizes whitespace after frontmatter.
					unchanged = strings.TrimSpace(s.Body) == strings.TrimSpace(body)
				}
				if s.Status() != status || !unchanged {
					t.Errorf("%s: want %s with unchanged body, got %s\n%s", id, status, s.Status(), s.Body)
				}
			}
			if tc.global {
				// Replacing the inherited list disables review even though
				// red-team remains installed and globally enabled as a skill.
				testutil.WriteFile(t, st, ".spec/config.yml", cfg+"pre_accept_skills: []\n")
				id := testutil.FeatureWithStatus(t, st, "opted out", "proposed")
				cmd := exec.CommandContext(ctx, bin, "accept", id)
				cmd.Dir = st.Root
				output, err := cmd.CombinedOutput()
				if err != nil || strings.Contains(string(output), "pre-accept red-team") || st.Get(id).Status() != "accepted" {
					t.Fatalf("repo override did not disable red-team: %v\n%s", err, output)
				}
			}
		})
	}
}

func TestRedTeamHelp(t *testing.T) {
	for _, tc := range []struct {
		topic string
		want  []string
	}{
		{"skills", []string{"spec, spec-ready, patterns, and red-team"}},
		{"accept", []string{"[spec-ready, red-team]", "feature and ADR", "critical blocks", "pre_accept_skills: []"}},
	} {
		var out, errs bytes.Buffer
		if code := run([]string{"help", tc.topic}, &out, &errs); code != 0 {
			t.Fatalf("help %s exited %d: %s", tc.topic, code, &errs)
		}
		testutil.WantText(t, out.String(), tc.want...)
	}
}
