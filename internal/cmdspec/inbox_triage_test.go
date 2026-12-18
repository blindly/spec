package cmdspec

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
)

func triageSetInteractive(t *testing.T, v bool) {
	t.Helper()
	old := triageInteractive
	triageInteractive = func() bool { return v }
	t.Cleanup(func() { triageInteractive = old })
}

func TestTriageJSONReportAndSimilarity(t *testing.T) {
	st := testutil.SetupFiles(t)
	a := testutil.IdeaWithNotes(t, st, "Cache warming", "warm the query cache on startup for faster first requests", map[string][]string{"status": {"refined"}, "suggested_type": {"feature"}})
	b := testutil.IdeaWithNotes(t, st, "Cache warming startup", "warm the query cache on startup to speed first requests", map[string][]string{"status": {"refined"}})
	c := testutil.IdeaWithNotes(t, st, "Unrelated thing", "completely different notes about billing invoices", nil)
	discarded := testutil.IdeaWithNotes(t, st, "Old idea", "ignored", map[string][]string{"status": {repo.IdeaDiscarded}})

	var out bytes.Buffer
	if err := cmdInboxTriage(strings.NewReader(""), &out, io.Discard, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	var report TriageJSON
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("bad JSON: %v\n%s", err, out.String())
	}
	if len(report.Ideas) != 3 { // discarded excluded
		t.Fatalf("ideas = %d, want 3: %+v", len(report.Ideas), report.Ideas)
	}
	for _, idea := range report.Ideas {
		for _, other := range []spec.Spec{discarded} {
			if idea.ID == other.ID() {
				t.Fatalf("discarded idea %s should be excluded", idea.ID)
			}
		}
	}
	found := false
	for _, idea := range report.Ideas {
		if idea.ID == a.ID() {
			if len(idea.Similar) == 0 || idea.Similar[0].ID != b.ID() {
				t.Fatalf("expected %s similar to %s: %+v", a.ID(), b.ID(), idea.Similar)
			}
			found = true
		}
		if idea.ID == c.ID() && len(idea.Similar) != 0 {
			t.Fatalf("unrelated idea should have no matches: %+v", idea.Similar)
		}
	}
	if !found {
		t.Fatal("idea a missing from report")
	}
	if len(report.SimilarGroups) != 1 || strings.Join(report.SimilarGroups[0], ",") != a.ID()+","+b.ID() {
		t.Fatalf("similar_groups = %+v", report.SimilarGroups)
	}
}

func TestTriageJSONExplicitIDsIncludesDiscarded(t *testing.T) {
	st := testutil.SetupFiles(t)
	d := testutil.IdeaWithNotes(t, st, "Discarded idea", "notes", map[string][]string{"status": {repo.IdeaDiscarded}})
	var out bytes.Buffer
	if err := cmdInboxTriage(strings.NewReader(""), &out, io.Discard, []string{"--json", d.ID()}); err != nil {
		t.Fatal(err)
	}
	var report TriageJSON
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Ideas) != 1 || report.Ideas[0].ID != d.ID() {
		t.Fatalf("explicit id should include discarded idea: %+v", report.Ideas)
	}
}

func TestTriageRefusesNonInteractiveWithoutJSON(t *testing.T) {
	st := testutil.SetupFiles(t)
	_ = st
	testutil.IdeaWithNotes(t, st, "Thing", "notes", nil)
	triageSetInteractive(t, false)
	err := cmdInboxTriage(strings.NewReader(""), io.Discard, io.Discard, nil)
	if err == nil || !strings.Contains(err.Error(), "--json") {
		t.Fatalf("expected non-interactive refusal, got %v", err)
	}
}

func TestTriageRefusesArchivedAndNonIdea(t *testing.T) {
	st := testutil.SetupFiles(t)
	if _, err := st.Create("feature", "F", "# F\n", nil); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := cmdInboxTriage(strings.NewReader(""), &out, io.Discard, []string{"FEAT-001"}); err == nil {
		t.Fatal("non-idea id should be refused")
	}
	arch := testutil.IdeaWithNotes(t, st, "Archived", "notes", nil)
	if _, err := st.Archive(arch); err != nil {
		t.Fatal(err)
	}
	if err := cmdInboxTriage(strings.NewReader(""), &out, io.Discard, []string{arch.ID()}); err == nil {
		t.Fatal("archived idea should be refused")
	}
}

func TestTriageInteractivePromoteAndSkip(t *testing.T) {
	st := testutil.SetupFiles(t)
	a := testutil.IdeaWithNotes(t, st, "Add search", "search feature", map[string][]string{"status": {"refined"}, "suggested_type": {"feature"}})
	b := testutil.IdeaWithNotes(t, st, "Skip me", "later", map[string][]string{"status": {"refined"}})
	triageSetInteractive(t, true)
	var out bytes.Buffer
	// a: promote (confirm y); b: skip
	if err := cmdInboxTriage(strings.NewReader("p\ny\ns\n"), &out, io.Discard, nil); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if st.Get(a.ID()) != nil {
		t.Fatalf("promoted idea %s should be gone", a.ID())
	}
	if st.Get("FEAT-001") == nil {
		t.Fatal("promotion should create a feature")
	}
	if st.Get(b.ID()) == nil || st.Get(b.ID()).Status() != "refined" {
		t.Fatal("skipped idea should be unchanged")
	}
}

func TestTriageInteractiveDuplicate(t *testing.T) {
	st := testutil.SetupFiles(t)
	a := testutil.IdeaWithNotes(t, st, "Cache warming", "warm the query cache on startup", map[string][]string{"status": {"refined"}})
	b := testutil.IdeaWithNotes(t, st, "Cache warming startup", "warm the query cache on startup faster", map[string][]string{"status": {"refined"}})
	triageSetInteractive(t, true)
	var out bytes.Buffer
	// a: duplicate of b (accept default target, confirm)
	if err := cmdInboxTriage(strings.NewReader("m\n\ny\nd\n"), &out, io.Discard, []string{a.ID()}); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	s := st.Get(a.ID())
	if s == nil || !strings.Contains(spec.MetaGet(s.Meta, "duplicate_of", ""), b.ID()) || s.Status() != repo.IdeaDiscarded {
		t.Fatalf("duplicate not recorded: %+v", s.Meta)
	}
}

func TestTriageInteractiveQuit(t *testing.T) {
	st := testutil.SetupFiles(t)
	a := testutil.IdeaWithNotes(t, st, "One", "one", nil)
	b := testutil.IdeaWithNotes(t, st, "Two", "two", nil)
	triageSetInteractive(t, true)
	var out bytes.Buffer
	if err := cmdInboxTriage(strings.NewReader("q\n"), &out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if st.Get(a.ID()) == nil || st.Get(b.ID()) == nil {
		t.Fatal("quit must leave ideas untouched")
	}
	if !strings.Contains(out.String(), "Stopped triage") {
		t.Fatalf("expected stop notice: %s", out.String())
	}
}
