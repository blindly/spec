package cmdspec

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/cmdreport"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestInbox(t *testing.T) {
	st := testutil.SetupFiles(t)
	repofixture.NewIdea(t, st, "raw idea", nil)
	repofixture.NewIdea(t, st, "refined idea", map[string][]string{
		"status":         {"refined"},
		"suggested_type": {"feature"},
	})
	repofixture.NewIdea(t, st, "dead idea", map[string][]string{"status": {"discarded"}})
	old := repofixture.NewIdea(t, st, "archived idea", nil)
	if _, err := st.Archive(old); err != nil {
		t.Fatal(err)
	}

	var out, errs bytes.Buffer
	if err := CmdInbox(nil, &out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if !strings.Contains(s, "IDEA-001") || !strings.Contains(s, "IDEA-002") {
		t.Fatalf("inbox missing live ideas:\n%s", s)
	}
	if !strings.Contains(s, "→ feature") {
		t.Fatalf("inbox missing suggested type:\n%s", s)
	}
	if strings.Contains(s, "IDEA-003") || strings.Contains(s, "IDEA-004") {
		t.Fatalf("discarded/archived ideas listed by default:\n%s", s)
	}
	// typed specs never appear in the inbox
	if strings.Contains(s, "FEAT-") {
		t.Fatalf("spec leaked into inbox:\n%s", s)
	}

	out.Reset()
	if err := CmdInbox(nil, &out, &errs, []string{"--all"}); err != nil {
		t.Fatal(err)
	}
	s = out.String()
	for _, id := range []string{"IDEA-001", "IDEA-002", "IDEA-003", "IDEA-004"} {
		if !strings.Contains(s, id) {
			t.Fatalf("--all missing %s:\n%s", id, s)
		}
	}
	if !strings.Contains(s, "IDEA-004") || !strings.Contains(s, "(archived)") {
		t.Fatalf("archived idea not marked:\n%s", s)
	}

	out.Reset()
	if err := CmdInbox(nil, &out, &errs, []string{"--paths"}); err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if !strings.HasPrefix(line, "specs/inbox/") {
			t.Fatalf("--paths printed a non-path: %q", line)
		}
	}

	// empty inbox hints at spec idea
	testutil.SetupFiles(t)
	out.Reset()
	errs.Reset()
	if err := CmdInbox(nil, &out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 || !strings.Contains(errs.String(), "spec idea") {
		t.Fatalf("empty inbox: out=%q err=%q", out.String(), errs.String())
	}
}

func TestIdeaStatusesValidated(t *testing.T) {
	st := testutil.SetupFiles(t)
	cfg := config.LoadConfig(st.Root)
	if strings.Join(cfg.IdeaStatuses, ",") != "new,refined,discarded" {
		t.Fatalf("default idea_statuses: %v", cfg.IdeaStatuses)
	}
	repofixture.NewIdea(t, st, "fine", map[string][]string{"status": {"refined"}})
	if err := cmdcheck.CmdValidate(io.Discard, io.Discard); err != nil {
		t.Fatalf("refined idea should validate: %v", err)
	}
	repofixture.NewIdea(t, st, "wrong", map[string][]string{"status": {"accepted"}})
	var buf bytes.Buffer
	if err := cmdcheck.CmdValidate(&buf, io.Discard); err == nil || !strings.Contains(buf.String(), `unknown status "accepted"`) {
		t.Fatalf("spec status on an idea should fail: %v\n%s", err, buf.String())
	}
	// and the reverse: an idea status on a feature
	os.Remove(st.Get("IDEA-002").Path)
	testutil.FeatureWithStatus(t, st, "feat", "new")
	buf.Reset()
	if err := cmdcheck.CmdValidate(&buf, io.Discard); err == nil || !strings.Contains(buf.String(), `unknown status "new"`) {
		t.Fatalf("idea status on a feature should fail: %v\n%s", err, buf.String())
	}
}

func TestDiscardIdea(t *testing.T) {
	st := testutil.SetupFiles(t)
	repofixture.NewIdea(t, st, "meh", nil)
	if err := CmdDiscard(io.Discard, []string{"IDEA-001"}); err != nil {
		t.Fatal(err)
	}
	if s := st.Get("IDEA-001"); s.Status() != "discarded" {
		t.Fatalf("status %s", s.Status())
	}
	testutil.FeatureWithStatus(t, st, "not an idea", "draft")
	if err := CmdDiscard(io.Discard, []string{"FEAT-001"}); err == nil {
		t.Fatal("discarding a feature should fail")
	}
}

func TestPromoteIdea(t *testing.T) {
	st := testutil.SetupFiles(t)
	idea := repofixture.NewIdea(t, st, "pick a db", nil)
	notes := "# pick a db\n\n## Notes\n\nPostgres or SQLite?\n\n## Options\n\n- pg\n- sqlite\n"
	os.WriteFile(idea.Path, []byte(spec.DumpFrontmatter(idea.Meta, notes)), 0o644)
	// another spec depends on the idea
	dep, _ := st.Create("feature", "uses db", "# x\n", map[string][]string{"depends_on": {"IDEA-001"}})

	var out bytes.Buffer
	if err := CmdPromote(&out, []string{"IDEA-001", "adr"}); err != nil {
		t.Fatal(err)
	}
	adr := st.Get("ADR-001")
	if adr == nil {
		t.Fatalf("no ADR created:\n%s", out.String())
	}
	if adr.Field("promoted_from")[0] != "IDEA-001" || adr.Status() != "draft" || adr.Title() != "pick a db" {
		t.Fatalf("bad promoted meta: %v", adr.Meta)
	}
	ctx := adr.Body[strings.Index(adr.Body, "## Context"):strings.Index(adr.Body, "## Decision")]
	if !strings.Contains(ctx, "Postgres or SQLite?") || !strings.Contains(ctx, "### Options") || strings.Contains(ctx, "TODO") {
		t.Fatalf("notes not carried into Context (headings demoted):\n%s", adr.Body)
	}
	if strings.Contains(adr.Body, "## Notes") {
		t.Fatalf("idea Notes heading leaked:\n%s", adr.Body)
	}
	if _, err := os.Stat(idea.Path); !os.IsNotExist(err) {
		t.Fatal("idea file should be deleted after promote")
	}
	if got := st.Get(dep.ID()).Field("depends_on"); len(got) != 1 || got[0] != "ADR-001" {
		t.Fatalf("depends_on not rewritten: %v", got)
	}
	if !strings.Contains(out.String(), "IDEA-001 → ADR-001") {
		t.Fatalf("output: %s", out.String())
	}
}

func TestPromoteUsesSuggestedType(t *testing.T) {
	st := testutil.SetupFiles(t)
	repofixture.NewIdea(t, st, "no hint", nil)
	if err := CmdPromote(io.Discard, []string{"IDEA-001"}); err == nil || !strings.Contains(err.Error(), "no suggested type") {
		t.Fatalf("expected no-suggestion error, got %v", err)
	}
	repofixture.NewIdea(t, st, "hinted", map[string][]string{"suggested_type": {"feature"}})
	if err := CmdPromote(io.Discard, []string{"IDEA-002"}); err != nil {
		t.Fatal(err)
	}
	if f := st.Get("FEAT-001"); f == nil || f.Title() != "hinted" {
		t.Fatal("suggested_type not used")
	}
	repofixture.NewIdea(t, st, "bad type", nil)
	if err := CmdPromote(io.Discard, []string{"IDEA-003", "idea"}); err == nil {
		t.Fatal("promoting to idea should fail")
	}
}

func TestPromoteDiscardedNeedsForce(t *testing.T) {
	st := testutil.SetupFiles(t)
	repofixture.NewIdea(t, st, "dead", map[string][]string{"status": {"discarded"}})
	if err := CmdPromote(io.Discard, []string{"IDEA-001", "feature"}); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("expected --force error, got %v", err)
	}
	if err := CmdPromote(io.Discard, []string{"IDEA-001", "feature", "--force"}); err != nil {
		t.Fatal(err)
	}
}

func TestApplyRefusesIdeas(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.FakeApplyAgent(t, st, "")
	repofixture.NewIdea(t, st, "not a spec", nil)
	for _, opts := range []ApplyOpts{{}, {Force: true}} {
		if _, err := runApply([]string{"IDEA-001"}, opts, ""); err == nil || !strings.Contains(err.Error(), "promote") {
			t.Fatalf("apply on idea (force=%v) should fail suggesting promote: %v", opts.Force, err)
		}
	}
}

func TestStatusAndRoadmapSeparateIdeas(t *testing.T) {
	st := testutil.SetupFiles(t)
	repofixture.NewIdea(t, st, "one", nil)
	repofixture.NewIdea(t, st, "two", map[string][]string{"status": {"refined"}})
	testutil.FeatureWithStatus(t, st, "real", "accepted")
	var buf bytes.Buffer
	cmdreport.CmdStatus(&buf, io.Discard)
	out := buf.String()
	if !strings.Contains(out, "Inbox: 2 idea(s) (1 new, 1 refined)") || !strings.Contains(out, "Specs: 1") || strings.Contains(out, "not in config") {
		t.Fatalf("status output:\n%s", out)
	}
	buf.Reset()
	cmdreport.CmdRoadmap(&buf, io.Discard, "")
	if strings.Contains(buf.String(), "IDEA-001") || !strings.Contains(buf.String(), "IDEA-002") {
		t.Fatalf("roadmap should include only refined ideas in Ready to promote:\n%s", buf.String())
	}
}

func TestInboxCleanup(t *testing.T) {
	st := testutil.SetupFiles(t)
	feat, err := st.Create("feature", "done thing", "# x\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	debris := repofixture.NewIdea(t, st, "already done", map[string][]string{
		"status":      {"promoted"},
		"promoted_to": {feat.ID()},
	})
	dangling := repofixture.NewIdea(t, st, "claims promotion", map[string][]string{
		"status":      {"promoted"},
		"promoted_to": {"FEAT-999"},
	})
	bad := repofixture.NewIdea(t, st, "mystery", map[string][]string{"status": {"promoted"}})
	live := repofixture.NewIdea(t, st, "real idea", nil)

	var out, errOut bytes.Buffer
	if err := CmdInbox(nil, &out, &errOut, []string{"cleanup"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(debris.Path); !os.IsNotExist(err) {
		t.Fatal("promoted debris not deleted")
	}
	if got := spec.MetaGet(st.Get(feat.ID()).Meta, "promoted_from", ""); got != debris.ID() {
		t.Fatalf("target missing promoted_from backfill, got %q", got)
	}
	for _, s := range []spec.Spec{dangling, bad, live} {
		if _, err := os.Stat(s.Path); err != nil {
			t.Fatalf("%s should be left in place", s.ID())
		}
	}
	if !strings.Contains(errOut.String(), "FEAT-999") || !strings.Contains(errOut.String(), "no promoted_to") {
		t.Fatalf("skips should be reported:\n%s", errOut.String())
	}
	if st.Get(live.ID()).Status() != "new" {
		t.Fatal("live idea was modified")
	}
}

func TestInboxHintsCleanup(t *testing.T) {
	st := testutil.SetupFiles(t)
	repofixture.NewIdea(t, st, "debris", map[string][]string{
		"status":      {"promoted"},
		"promoted_to": {"FEAT-001"},
	})
	var out, errOut bytes.Buffer
	if err := CmdInbox(nil, &out, &errOut, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errOut.String(), "inbox cleanup") {
		t.Fatalf("inbox should hint at cleanup when debris is present:\n%s", errOut.String())
	}
}
