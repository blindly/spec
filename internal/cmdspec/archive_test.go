package cmdspec

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/cmdreport"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestArchiveAndUnarchive(t *testing.T) {
	st := testutil.SetupFiles(t)
	id := testutil.FeatureWithStatus(t, st, "old work", "deprecated")
	orig := st.Get(id).Path
	var out bytes.Buffer
	if err := CmdArchive(&out, []string{id}); err != nil {
		t.Fatal(err)
	}
	s := st.Get(id)
	want := filepath.Join(st.Root, repo.SpecDir, "archive", "features", filepath.Base(orig))
	if s.Path != want || !s.Archived || spec.MetaGet(s.Meta, "archived", "") == "" {
		t.Fatalf("not archived correctly: %s archived=%v meta=%v", s.Path, s.Archived, s.Meta)
	}
	if _, err := os.Stat(orig); !os.IsNotExist(err) {
		t.Fatal("original file still present")
	}
	if !strings.Contains(out.String(), "Archived "+id+" → specs/archive/features/") {
		t.Fatalf("output: %s", out.String())
	}
	if err := CmdArchive(io.Discard, []string{id}); err == nil {
		t.Fatal("archiving twice should fail")
	}
	if err := CmdUnarchive(io.Discard, []string{id}); err != nil {
		t.Fatal(err)
	}
	s = st.Get(id)
	if s.Path != orig || s.Archived || spec.MetaGet(s.Meta, "archived", "") != "" {
		t.Fatalf("not restored: %s %v %v", s.Path, s.Archived, s.Meta)
	}
	if err := CmdUnarchive(io.Discard, []string{id}); err == nil {
		t.Fatal("unarchiving a live spec should fail")
	}
}

func TestArchiveEligibility(t *testing.T) {
	st := testutil.SetupFiles(t)
	active := testutil.FeatureWithStatus(t, st, "in flight", "accepted")
	done := testutil.FeatureWithStatus(t, st, "done", "deprecated")
	if err := CmdArchive(io.Discard, []string{done, active}); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("archiving an accepted spec should need --force: %v", err)
	}
	if st.Get(done).Archived {
		t.Fatal("nothing should move when any id is ineligible")
	}
	if err := CmdArchive(io.Discard, []string{active, "--force"}); err != nil || !st.Get(active).Archived {
		t.Fatalf("--force should archive: %v", err)
	}
	// implemented specs are living documentation: not archivable by default
	live := testutil.FeatureWithStatus(t, st, "live", "implemented")
	if err := CmdArchive(io.Discard, []string{live}); err == nil || !strings.Contains(err.Error(), "living documentation") {
		t.Fatalf("archiving an implemented spec should explain why not: %v", err)
	}
	if st.Get(live).Archived {
		t.Fatal("implemented spec was archived")
	}
	if err := CmdArchive(io.Discard, []string{done}); err != nil {
		t.Fatalf("deprecated spec should archive without --force: %v", err)
	}
	rej := testutil.FeatureWithStatus(t, st, "nope", "rejected")
	if err := CmdArchive(io.Discard, []string{rej}); err != nil {
		t.Fatalf("rejected spec should archive without --force: %v", err)
	}
	repofixture.NewIdea(t, st, "live idea", nil)
	repofixture.NewIdea(t, st, "dead idea", map[string][]string{"status": {"discarded"}})
	if err := CmdArchive(io.Discard, []string{"IDEA-001"}); err == nil {
		t.Fatal("a new idea shouldn't be archivable without --force")
	}
	if err := CmdArchive(io.Discard, []string{"IDEA-002"}); err != nil {
		t.Fatalf("discarded idea should be archivable: %v", err)
	}
	if p := st.Get("IDEA-002").Path; !strings.Contains(filepath.ToSlash(p), "specs/archive/inbox/") {
		t.Fatalf("idea archived to wrong place: %s", p)
	}
}

func TestArchivedExcludedFromCommands(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.FakeApplyAgent(t, st, "")
	keep := testutil.FeatureWithStatus(t, st, "keep me", "accepted")
	gone := testutil.FeatureWithStatus(t, st, "gone", "accepted")
	if err := CmdArchive(io.Discard, []string{gone, "--force"}); err != nil {
		t.Fatal(err)
	}
	testutil.SetTerminal(t, false)
	t.Setenv("FAKE_IMPLEMENT", keep+" "+gone)

	// apply: implicit scope skips archived; explicit id errors
	out, err := runApply(nil, ApplyOpts{Yes: true}, "")
	if err != nil || strings.Contains(out, "Applying "+gone) || !strings.Contains(out, "Applying "+keep) {
		t.Fatalf("implicit apply should skip archived: %v\n%s", err, out)
	}
	if _, err := runApply([]string{gone}, ApplyOpts{Force: true}, ""); err == nil || !strings.Contains(err.Error(), "unarchive") {
		t.Fatalf("explicit apply of archived spec should suggest unarchive: %v", err)
	}

	// status: separate line, not in counts
	var buf bytes.Buffer
	cmdreport.CmdStatus(&buf, io.Discard)
	if s := buf.String(); !strings.Contains(s, "Specs: 1\n") || !strings.Contains(s, "Archived: 1") {
		t.Fatalf("status:\n%s", s)
	}

	// roadmap: excluded
	buf.Reset()
	cmdreport.CmdRoadmap(&buf, io.Discard, "")
	if strings.Contains(buf.String(), gone) {
		t.Fatalf("roadmap should exclude archived:\n%s", buf.String())
	}
}

func TestArchivedStillSearchableTraceableValid(t *testing.T) {
	st := testutil.SetupFiles(t)
	st.Create("project", "proj", "# proj\n\n## Overview\n\no\n\n## Requirements\n\n- REQ-001: thing\n", map[string][]string{"status": {"implemented"}})
	body := "# old\n\n## Summary\n\nfindme\n\n## Requirements\n\nAddresses: REQ-001\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [x] x\n"
	old, _ := st.Create("feature", "old", body, map[string][]string{"status": {"deprecated"}})
	// a live spec depends on the soon-archived one
	st.Create("feature", "new", "# new\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", map[string][]string{"depends_on": {old.ID()}})
	if err := CmdArchive(io.Discard, []string{old.ID()}); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	cmdreport.CmdSearch(&buf, io.Discard, "findme")
	if !strings.Contains(buf.String(), old.ID()) || !strings.Contains(buf.String(), "[archived]") {
		t.Fatalf("search:\n%s", buf.String())
	}
	buf.Reset()
	cmdreport.CmdTrace(&buf, io.Discard)
	if !strings.Contains(buf.String(), old.ID()+" (archived)") || !strings.Contains(buf.String(), "Coverage: 1/1") {
		t.Fatalf("trace:\n%s", buf.String())
	}
	buf.Reset()
	if err := cmdcheck.CmdValidate(&buf, io.Discard); err != nil {
		t.Fatalf("archived specs (and depends_on to them) should validate: %v\n%s", err, buf.String())
	}
	// ids are never reused
	if s, _ := st.Create("feature", "next", "# n\n", nil); s.ID() != "FEAT-003" {
		t.Fatalf("nextID reused an archived id: %s", s.ID())
	}
}

func TestArchivedIdeaCantBePromotedOrRefined(t *testing.T) {
	st := testutil.SetupFiles(t)
	repofixture.NewIdea(t, st, "dead", map[string][]string{"status": {"discarded"}})
	CmdArchive(io.Discard, []string{"IDEA-001"})
	if err := CmdPromote(io.Discard, []string{"IDEA-001", "feature", "--force"}); err == nil || !strings.Contains(err.Error(), "unarchive") {
		t.Fatalf("promote archived idea: %v", err)
	}
	if _, err := runRefine("IDEA-001", true); err == nil || !strings.Contains(err.Error(), "unarchive") {
		t.Fatalf("refine archived idea: %v", err)
	}
}
