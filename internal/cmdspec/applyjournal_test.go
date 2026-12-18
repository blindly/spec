package cmdspec

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cmdreport"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestApplyJournalsSuccessAndFailure(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	commit("journal base")
	testutil.FakeApplyAgent(t, st, "")

	// one implemented target, one that the fake agent leaves accepted
	implemented := testutil.FeatureWithStatus(t, st, "journal success", "accepted")
	failed := testutil.FeatureWithStatus(t, st, "journal failure", "accepted")
	t.Setenv("FAKE_IMPLEMENT", implemented)
	t.Setenv("FAKE_WRITE", "journal-change.txt")

	if out, err := runApply([]string{implemented, failed}, ApplyOpts{}, ""); err == nil {
		t.Fatalf("expected partial failure, got success:\n%s", out)
	}

	entries := agent.ReadJournal(st.Root)
	if len(entries) != 2 {
		t.Fatalf("want 2 journal entries, got %d: %+v", len(entries), entries)
	}
	byTarget := map[string]agent.JournalEntry{}
	for _, e := range entries {
		byTarget[e.Target] = e
		if e.PromptHash == "" {
			t.Errorf("entry %s missing prompt hash", e.ID)
		}
		if e.Agent == "" {
			t.Errorf("entry %s missing agent", e.ID)
		}
		if e.StartedAt == "" || e.FinishedAt == "" {
			t.Errorf("entry %s missing timestamps", e.ID)
		}
	}
	if !byTarget[implemented].OK {
		t.Errorf("implemented target should journal ok: %+v", byTarget[implemented])
	}
	if byTarget[failed].OK {
		t.Errorf("unimplemented target should journal failure: %+v", byTarget[failed])
	}
	found := false
	for _, f := range byTarget[implemented].Changed {
		if f == "journal-change.txt" {
			found = true
		}
	}
	if !found {
		t.Errorf("changed files not recorded: %v", byTarget[implemented].Changed)
	}
}

func TestApplyJournalGitignored(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.FakeApplyAgent(t, st, "")
	id := testutil.FeatureWithStatus(t, st, "journal ignore", "accepted")
	t.Setenv("FAKE_IMPLEMENT", id)
	if out, err := runApply([]string{id}, ApplyOpts{}, ""); err != nil {
		t.Fatalf("apply failed: %v\n%s", err, out)
	}
	ignore := filepath.Join(st.Root, repo.ConfigDir, agent.JournalDir, ".gitignore")
	data, err := os.ReadFile(ignore)
	if err != nil || !strings.Contains(string(data), "*") {
		t.Fatalf("journal dir not self-ignoring: %v %q", err, data)
	}
	if entries := agent.ReadJournal(st.Root); len(entries) != 1 {
		t.Fatalf("want 1 entry, got %d", len(entries))
	}
}

func TestApplyLogTextAndJSON(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.FakeApplyAgent(t, st, "")
	id := testutil.FeatureWithStatus(t, st, "log view", "accepted")
	t.Setenv("FAKE_IMPLEMENT", id)
	if out, err := runApply([]string{id}, ApplyOpts{}, ""); err != nil {
		t.Fatalf("apply failed: %v\n%s", err, out)
	}

	var text bytes.Buffer
	if err := cmdApplyLog(&text, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), id) || !strings.Contains(text.String(), "ok") {
		t.Fatalf("apply log text missing entry:\n%s", text.String())
	}

	var js bytes.Buffer
	if err := cmdApplyLog(&js, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(js.String(), `"entries"`) || !strings.Contains(js.String(), id) {
		t.Fatalf("apply log json missing entry:\n%s", js.String())
	}

	// target filter
	var empty bytes.Buffer
	if err := cmdApplyLog(&empty, []string{"FEAT-999"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(empty.String(), "No apply runs recorded for FEAT-999") {
		t.Fatalf("target filter wrong:\n%s", empty.String())
	}
}

func TestPsShowsLastApplyAndJSON(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.FakeApplyAgent(t, st, "")
	// A spec that stays in flight but has a failed apply run recorded.
	id := testutil.FeatureWithStatus(t, st, "ps journal", "accepted")
	t.Setenv("FAKE_IMPLEMENT", "") // agent runs but doesn't implement → failure
	if out, err := runApply([]string{id}, ApplyOpts{}, ""); err == nil {
		t.Fatalf("expected apply failure:\n%s", out)
	}

	var text bytes.Buffer
	if err := cmdreport.CmdPs(&text, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "last apply") || !strings.Contains(text.String(), "failed") {
		t.Fatalf("ps missing last-apply marker:\n%s", text.String())
	}

	var js bytes.Buffer
	if err := cmdreport.CmdPsArgs(&js, &bytes.Buffer{}, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(js.String(), `"in_flight"`) || !strings.Contains(js.String(), `"last_apply"`) {
		t.Fatalf("ps json missing last_apply:\n%s", js.String())
	}
}

func TestApplyLogRejectsBadFlags(t *testing.T) {
	st := testutil.SetupFiles(t)
	_ = st
	var out bytes.Buffer
	if err := cmdApplyLog(&out, []string{"--bogus"}); err == nil {
		t.Fatal("expected error for unknown flag")
	}
	if err := cmdApplyLog(&out, []string{"--limit"}); err == nil {
		t.Fatal("expected error for missing --limit value")
	}
}
