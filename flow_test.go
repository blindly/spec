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
	if code := run([]string{"flow", "--help"}, out, io.Discard); code != 0 || !strings.Contains(out.String(), "--force-refine") {
		t.Fatalf("flow help exit %d: %s", code, out)
	}
	if got := cmdhelp.CompleteCandidates(cmdhelp.CompletionTable["flow"].FlagArgs["--to"]); !slices.Equal(got, []string{"refine", "accept", "apply", "review"}) {
		t.Fatalf("flow bound completions = %v", got)
	}
}

func TestFlowReviewFindingsAndCleanTree(t *testing.T) {
	st, s, commit, promptFile := repofixture.ReviewRepo(t, "verdict: findings\n", "review_agent_cmd")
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
	if out, err := invokeFlow(s.ID(), "--yes"); err != nil || !strings.Contains(out, "review: skipped (nothing to review)") {
		t.Fatalf("review rerun failed on a clean tree: %v\n%s", err, out)
	}
}

func invokeFlow(args ...string) (string, error) {
	var out bytes.Buffer
	err := cmdspec.CmdFlow(strings.NewReader(""), &out, &out, args)
	return out.String(), err
}
