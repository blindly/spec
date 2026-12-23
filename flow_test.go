package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdhelp"
	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestFlowPlan(t *testing.T) {
	for _, tt := range []struct {
		name, status string
		opts         cmdspec.FlowOpts
		needsRefine  bool
		want         []cmdspec.FlowStage
	}{
		{"draft", "draft", cmdspec.FlowOpts{}, true, cmdspec.FlowStages},
		{"ready proposed", "proposed", cmdspec.FlowOpts{}, false, []cmdspec.FlowStage{cmdspec.FlowAccept, cmdspec.FlowApply, cmdspec.FlowReview}},
		{"accepted", "accepted", cmdspec.FlowOpts{}, true, []cmdspec.FlowStage{cmdspec.FlowApply, cmdspec.FlowReview}},
		{"implemented", "implemented", cmdspec.FlowOpts{}, true, []cmdspec.FlowStage{cmdspec.FlowReview}},
		{"bounded", "draft", cmdspec.FlowOpts{From: cmdspec.FlowAccept, To: cmdspec.FlowApply}, true, []cmdspec.FlowStage{cmdspec.FlowAccept, cmdspec.FlowApply}},
		{"no refine wins", "draft", cmdspec.FlowOpts{NoRefine: true, ForceRefine: true, To: cmdspec.FlowAccept}, true, []cmdspec.FlowStage{cmdspec.FlowAccept}},
		{"bound passed", "accepted", cmdspec.FlowOpts{To: cmdspec.FlowAccept}, true, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := spec.Spec{Meta: map[string][]string{"status": {tt.status}}}
			if got := cmdspec.PlanFlow(s, tt.opts, tt.needsRefine); !slices.Equal(got, tt.want) {
				t.Fatalf("plan = %v; want %v", got, tt.want)
			}
		})
	}
	for _, args := range [][]string{
		{}, {"FEAT-001", "FEAT-002"}, {"--bad", "FEAT-001"}, {"FEAT-001", "--to"},
		{"--from=acceptance", "FEAT-001"}, {"--from", "review", "--to=apply", "FEAT-001"},
	} {
		if _, _, err := cmdspec.ParseFlowArgs(args); err == nil {
			t.Errorf("accepted invalid args %v", args)
		}
	}
	out := new(bytes.Buffer)
	if code := run([]string{"flow", "--help"}, out, io.Discard); code != 0 {
		t.Fatalf("flow help exit %d: %s", code, out)
	}
	testutil.WantText(t, out.String(), "--force-refine", "--review-findings=stop|severity", "stop (default)", "low-only findings")
	if got := cmdhelp.CompleteCandidates(cmdhelp.CompletionTable["flow"].FlagArgs["--to"]); !slices.Equal(got, []string{"refine", "accept", "apply", "review"}) {
		t.Fatalf("flow bound completions = %v", got)
	}
}

func TestFlowReviewFindingsCompletion(t *testing.T) {
	const flag = "--review-findings"
	flow := cmdhelp.CompletionTable["flow"]
	if !slices.Contains(flow.Flags, flag) {
		t.Fatalf("flow completion omitted %s", flag)
	}
	if got := cmdhelp.CompleteCandidates(flow.FlagArgs[flag]); !slices.Equal(got, []string{"stop", "severity"}) {
		t.Fatalf("%s completions = %v", flag, got)
	}
	for _, shell := range []string{"bash", "zsh", "fish"} {
		var script bytes.Buffer
		if err := cmdhelp.CmdCompletion(&script, io.Discard, []string{shell}); err != nil {
			t.Fatal(err)
		}
		flagName := flag
		if shell == "fish" {
			flagName = "-l review-findings"
		}
		testutil.WantText(t, script.String(), flagName, "spec __complete "+flow.FlagArgs[flag])
	}
}

func TestFlowReviewFindingsAndCleanTree(t *testing.T) {
	st, s, commit, promptFile := repofixture.ReviewRepo(t, "### low — app.go:1 — nit\n\nverdict: findings\n", "review_agent_cmd")
	out, err := invokeFlow(s.ID(), "--yes")
	if err != nil {
		t.Fatalf("clean tree failed: %v\n%s", err, out)
	}
	testutil.WantText(t, out, "Plan: review (agents: review)", "review: skipped (nothing to review)")
	if _, err := os.Stat(promptFile); !os.IsNotExist(err) {
		t.Fatalf("agent ran on clean tree: %v", err)
	}
	testutil.WriteFile(t, st, "app.go", "package app // edited\n")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"flow", s.ID(), "--yes"}, &stdout, &stderr); code == 0 {
		t.Fatalf("findings did not fail flow:\n%s", &stdout)
	}
	path := ".spec/tmp/REVIEW_" + s.ID() + ".md"
	testutil.WantText(t, stdout.String(), "verdict: findings", "Review report: "+path)
	testutil.WantText(t, stderr.String(), "failed at review: findings", path)
	testutil.WantText(t, testutil.ReadTextFile(t, filepath.Join(st.Root, path)), "verdict: findings")
	commit("resolved review")
	if out, err := invokeFlow(s.ID(), "--yes", "--review-findings=severity"); err != nil || !strings.Contains(out, "review: skipped (nothing to review)") {
		t.Fatalf("review rerun failed on a clean tree: %v\n%s", err, out)
	}
}

func TestFlowReviewFindingsPolicy(t *testing.T) {
	const (
		low      = "### low — app.go:1 — nit\n"
		medium   = "### medium — app.go:1 — bad output\n"
		findings = "verdict: findings\n"
	)
	for _, tc := range []struct {
		name, policy, review, verdict string
		wantCode                      int
		allowLow                      bool
	}{
		{"explicit stop", "stop", low + findings, "findings", 1, false},
		{"one low", "severity", low + findings, "findings", 0, true},
		{"several low", "severity", low + "### low — app.go:2 — another nit\n" + findings, "findings", 0, true},
		{"medium", "severity", medium + findings, "findings", 1, false},
		{"high", "severity", "### high — app.go:1 — bad output\n" + findings, "findings", 1, false},
		{"mixed", "severity", low + medium + findings, "findings", 1, false},
		{"missing severity", "severity", low + "### app.go:2 — not labeled\n" + findings, "findings", 1, false},
		{"invalid severity", "severity", low + "### unknown — app.go:2 — unknown label\n" + findings, "findings", 1, false},
		{"malformed", "severity", low + "- app.go:2 — not a heading\n" + findings, "findings", 1, false},
		{"unclassifiable", "severity", findings, "findings", 1, false},
		{"no verdict", "severity", low, "findings", 1, false},
		{"invalid verdict", "severity", low + "verdict: low\n", "findings", 1, false},
		{"invalid final verdict after clean", "severity", "verdict: clean\n" + low + "verdict: maybe\n", "findings", 1, false},
		{"clean default", "", "No issues.\nverdict: clean\n", "clean", 0, false},
		{"clean severity", "severity", "No issues.\nverdict: clean\n", "clean", 0, false},
		{"clean with notes heading", "severity", "### Notes\n\nNo issues.\nverdict: clean\n", "clean", 0, false},
		{"contradictory clean", "severity", medium + "verdict: clean\n", "clean", 1, false},
		{"contradictory clean low", "severity", low + "verdict: clean\n", "clean", 1, false},
		{"contradictory clean stop", "stop", medium + "verdict: clean\n", "clean", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, s, _, promptFile := repofixture.ReviewRepo(t, tc.review, "review_agent_cmd")
			testutil.WriteFile(t, st, "app.go", "package app // edited\n")
			args := []string{"flow", s.ID(), "--yes"}
			if tc.policy != "" {
				args = append(args, "--review-findings", tc.policy)
			}
			var stdout, stderr bytes.Buffer
			if code := run(args, &stdout, &stderr); code != tc.wantCode {
				t.Fatalf("exit = %d, want %d\n%s\n%s", code, tc.wantCode, &stdout, &stderr)
			}
			path := ".spec/tmp/REVIEW_" + s.ID() + ".md"
			testutil.WantText(t, stdout.String(), "Review report: "+path, "verdict: "+tc.verdict)
			testutil.WantText(t, testutil.ReadTextFile(t, filepath.Join(st.Root, path)), tc.review)
			if strict := strings.Contains(testutil.ReadTextFile(t, promptFile), "Flow's severity gate needs a flat findings list"); strict != (tc.policy == "severity") {
				t.Fatalf("unexpected strict report prompt for policy %q", tc.policy)
			}
			if warn := strings.Contains(stderr.String(), "warning: review has only low-severity findings; continuing"); warn != tc.allowLow {
				t.Fatalf("unexpected low-only warning state: %s", &stderr)
			}
			if tc.wantCode == 0 {
				testutil.WantText(t, stdout.String(), "Flow finished")
			} else {
				testutil.WantText(t, stderr.String(), "failed at review:", path)
				if strings.Contains(stdout.String(), "Flow finished") {
					t.Fatalf("flow finished despite findings: %s", &stdout)
				}
			}
		})
	}
}

func TestFlowReviewOperationalFailures(t *testing.T) {
	const lowReview = "### low — app.go:1 — nit\n\nverdict: findings\n"
	for _, policy := range []string{"stop", "severity"} {
		for _, failure := range []string{"review agent failed", "could not write review report"} {
			t.Run(policy+"/"+failure, func(t *testing.T) {
				st, s, _, _ := repofixture.ReviewRepo(t, lowReview, "review_agent_cmd")
				if failure == "review agent failed" {
					testutil.WriteFile(t, st, ".spec/config.yml", "review_agent_cmd: sh -c 'cat >/dev/null; exit 1'\n")
				} else {
					testutil.WriteFile(t, st, ".spec/tmp", "not a directory\n")
				}
				testutil.WriteFile(t, st, "app.go", "package app // edited\n")
				var stdout, stderr bytes.Buffer
				if code := run([]string{"flow", s.ID(), "--yes", "--review-findings=" + policy}, &stdout, &stderr); code != 1 {
					t.Fatalf("failure exit = %d\n%s\n%s", code, &stdout, &stderr)
				}
				testutil.WantText(t, stderr.String(), "failed at review: "+failure)
				if strings.Contains(stdout.String(), "Review report:") || strings.Contains(stdout.String(), "Flow finished") || strings.Contains(stderr.String(), "continuing") {
					t.Fatalf("flow reported a completed review on failure:\n%s\n%s", &stdout, &stderr)
				}
			})
		}
	}
}

func TestFlowRejectsInvalidReviewFindingsPolicyBeforeStages(t *testing.T) {
	st := testutil.SetupFiles(t)
	id := testutil.FeatureWithStatus(t, st, "ready", "proposed")
	for _, flag := range []string{"--review-findings=warn", "--review-findings=", "--review-findings"} {
		out, err := invokeFlow(id, "--yes", "--to=accept", flag)
		if err == nil || !strings.Contains(err.Error(), "--review-findings requires stop or severity") {
			t.Fatalf("invalid flag %q: %v\n%s", flag, err, out)
		}
		if st.Get(id).Status() != "proposed" || out != "" {
			t.Fatalf("invalid flag %q ran flow: %s", flag, out)
		}
	}
}

func invokeFlow(args ...string) (string, error) {
	var out bytes.Buffer
	err := cmdspec.CmdFlow(strings.NewReader(""), &out, &out, args)
	return out.String(), err
}
