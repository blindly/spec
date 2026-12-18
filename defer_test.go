package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func runDeferralCommand(t *testing.T, args ...string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	if code := run(args, &out, &errOut); code != 0 {
		t.Fatalf("spec %v exited %d: %s%s", args, code, out.String(), errOut.String())
	}
	return out.String()
}

func readDeferralJSON[T any](t *testing.T, args ...string) T {
	t.Helper()
	var result T
	out := runDeferralCommand(t, args...)
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("spec %v: %v\n%s", args, err, out)
	}
	return result
}

func TestDeferredSpecsLeaveReadinessAndPreserveStatus(t *testing.T) {
	st := setupRepo(t)
	accepted := featureWithStatus(t, st, "Ready to implement", "accepted")
	proposed := featureWithStatus(t, st, "Ready to approve", "proposed")
	blocked := featureWithStatus(t, st, "Has a prerequisite", "accepted")
	if err := setSpecMeta(st.Get(blocked), map[string][]string{"depends_on": {accepted}}); err != nil {
		t.Fatal(err)
	}
	before := runDeferralCommand(t, "roadmap")
	baseline := readDeferralJSON[adviceReport](t, "advise", "--json").Signals
	if baseline.ReadyWork.Count != 1 || baseline.ReadyWork.Items[0].ID != accepted ||
		baseline.Acceptable.Count != 1 || baseline.Acceptable.Items[0].ID != proposed {
		t.Fatalf("unexpected baseline: ready=%+v acceptable=%+v", baseline.ReadyWork, baseline.Acceptable)
	}

	runDeferralCommand(t, "defer", accepted, "wait", "for", "feedback")
	runDeferralCommand(t, "defer", proposed)
	runDeferralCommand(t, "defer", blocked)
	s := st.Get(accepted)
	if metaGet(s.Meta, "status", "") != "accepted" || metaGet(s.Meta, "deferred", "") != "true" {
		t.Fatalf("defer changed status or failed to set marker: %v", s.Meta)
	}
	text := runDeferralCommand(t, "roadmap")
	if roadmapSection(text, "Ready to advance") != "" || roadmapSection(text, "Blocked") != "" {
		t.Fatalf("deferred work is still in readiness sections:\n%s", text)
	}
	deferred := roadmapSection(text, "Deferred")
	for _, want := range []string{accepted, proposed, blocked, "(feature, accepted)", "wait for feedback"} {
		if !strings.Contains(deferred, want) {
			t.Errorf("Deferred section missing %q:\n%s", want, text)
		}
	}
	rm := readDeferralJSON[roadmapJSON](t, "roadmap", "--json")
	if len(rm.Deferred) != 3 || len(rm.Ready) != 0 || len(rm.Blocked) != 0 {
		t.Errorf("unexpected roadmap JSON: %+v", rm)
	}
	advice := readDeferralJSON[adviceReport](t, "advise", "--json")
	if advice.Signals.ReadyWork.Count != 0 || advice.Signals.Acceptable.Count != 0 ||
		advice.Baseline.Kind == "ready-work" || advice.Baseline.Kind == "accept" {
		t.Errorf("deferred specs still recommended: %+v", advice)
	}
	if ps := readDeferralJSON[psJSON](t, "ps", "--json"); len(ps.InFlight) != 0 {
		t.Errorf("deferred specs still in flight: %+v", ps.InFlight)
	}
	status := readDeferralJSON[jsonStatus](t, "status", "--json")
	if status.ByStatus["accepted"] != 2 || status.ByStatus["proposed"] != 1 || status.ByStatus["deferred"] != 0 {
		t.Errorf("unexpected lifecycle counts: %v", status.ByStatus)
	}
	runDeferralCommand(t, "validate")
	var out, errOut bytes.Buffer
	if code := run([]string{"archive", accepted}, &out, &errOut); code == 0 || !strings.Contains(errOut.String(), "only specs") {
		t.Errorf("deferred accepted spec should not be archivable: %d %s%s", code, out.String(), errOut.String())
	}
	cfg := loadConfig(st.Root)
	if cfg.ValidStatus("deferred") || cfg.IsDone("deferred") || cfg.IsDone(s.Status()) {
		t.Error("deferral must not add a lifecycle or done status")
	}

	for _, id := range []string{accepted, proposed, blocked} {
		runDeferralCommand(t, "undefer", id)
	}
	s = st.Get(accepted)
	if _, ok := s.Meta["deferred"]; ok {
		t.Error("undefer left the marker in frontmatter")
	}
	if _, ok := s.Meta["deferred_reason"]; ok {
		t.Error("undefer left the reason in frontmatter")
	}
	if got := runDeferralCommand(t, "roadmap"); got != before {
		t.Errorf("undefer did not restore roadmap:\n%s\nwant:\n%s", got, before)
	}
	restored := readDeferralJSON[adviceReport](t, "advise", "--json").Signals
	if !reflect.DeepEqual(restored.ReadyWork, baseline.ReadyWork) || !reflect.DeepEqual(restored.Acceptable, baseline.Acceptable) {
		t.Error("undefer did not restore advice candidates")
	}
}

func TestDeferredPrerequisitesRemainBlocked(t *testing.T) {
	st := setupRepo(t)
	feature := featureWithStatus(t, st, "Implemented prerequisite", "implemented")
	adr := createTyped(t, st, "adr", "Accepted prerequisite", "accepted")
	imported := createTyped(t, st, "imported", "Active prerequisite", "draft")
	task := taskWithStatus(t, st, "Completed prerequisite", "implemented")
	deps := []string{feature, adr.ID(), imported.ID(), task.ID()}
	dependent := featureWithStatus(t, st, "Dependent", "accepted")
	if err := setSpecMeta(st.Get(dependent), map[string][]string{"depends_on": deps}); err != nil {
		t.Fatal(err)
	}
	before := readDeferralJSON[roadmapJSON](t, "roadmap", "--json")
	if len(before.Ready) != 1 || before.Ready[0].ID != dependent {
		t.Fatalf("prerequisites should initially be satisfied: %+v", before)
	}
	for _, id := range deps {
		runDeferralCommand(t, "defer", id)
	}
	rm := readDeferralJSON[roadmapJSON](t, "roadmap", "--json")
	if len(rm.Ready) != 0 || len(rm.Blocked) != 1 || rm.Blocked[0].Spec.ID != dependent || len(rm.Blocked[0].Blockers) != len(deps) {
		t.Fatalf("dependent should be blocked by each parked prerequisite: %+v", rm)
	}
	for i, blocker := range rm.Blocked[0].Blockers {
		if blocker.ID != deps[i] || blocker.Missing || blocker.Satisfied || blocker.Status != st.Get(deps[i]).Status() {
			t.Errorf("wrong state for blocker %s: %+v", deps[i], blocker)
		}
	}
}

func TestDeferredIdeasStayListedAndPromotable(t *testing.T) {
	st := setupRepo(t)
	live := ideaWithNotes(t, st, "Tune query cache", "warm the query cache on startup for faster first requests", nil)
	parked := ideaWithNotes(t, st, "Tune query cache at startup", "warm the query cache on startup for faster first requests", nil)
	refined := newIdea(t, st, "Refined but parked", map[string][]string{"status": {ideaRefined}, "suggested_type": {"feature"}})
	for _, id := range []string{parked.ID(), refined.ID()} {
		runDeferralCommand(t, "defer", id)
	}
	advice := readDeferralJSON[adviceReport](t, "advise", "--json").Signals
	if advice.UntriagedInbox.Count != 1 || advice.UntriagedInbox.Items[0].ID != live.ID() || advice.RefinedIdeas.Count != 0 {
		t.Errorf("unexpected inbox signals: untriaged=%+v refined=%+v", advice.UntriagedInbox, advice.RefinedIdeas)
	}
	triage := readDeferralJSON[triageJSON](t, "inbox", "triage", "--json")
	if len(triage.Ideas) != 1 || triage.Ideas[0].ID != live.ID() || len(triage.Ideas[0].Similar) != 0 {
		t.Errorf("parked ideas leaked into the default triage report: %+v", triage)
	}
	explicit := readDeferralJSON[triageJSON](t, "inbox", "triage", "--json", parked.ID())
	if len(explicit.Ideas) != 1 || explicit.Ideas[0].ID != parked.ID() {
		t.Errorf("explicit triage should still work for parked ideas: %+v", explicit)
	}
	inbox := readDeferralJSON[inboxJSON](t, "inbox", "--json")
	if len(inbox.Ideas) != 3 || !inbox.Ideas[1].Deferred || inbox.Ideas[1].Status != "new" ||
		!inbox.Ideas[2].Deferred || inbox.Ideas[2].Status != ideaRefined {
		t.Errorf("parked ideas should stay listed with unchanged status: %+v", inbox)
	}
	if got := runDeferralCommand(t, "inbox"); !strings.Contains(got, "new (deferred)") || !strings.Contains(got, "refined (deferred)") {
		t.Errorf("missing deferred annotation in inbox:\n%s", got)
	}
	rm := readDeferralJSON[roadmapJSON](t, "roadmap", "--json")
	if len(rm.Ideas) != 0 || len(rm.Deferred) != 2 {
		t.Errorf("parked ideas should appear only in Deferred: %+v", rm)
	}

	runDeferralCommand(t, "promote", refined.ID())
	if st.Get(refined.ID()) != nil || st.Get("FEAT-001") == nil {
		t.Fatal("deferred refined idea was not promoted")
	}
	// With the one active raw idea parked too, batch refine should not need an agent.
	runDeferralCommand(t, "defer", live.ID())
	if got := runDeferralCommand(t, "inbox", "refine"); !strings.Contains(got, "No inbox ideas need refinement") {
		t.Errorf("batch refinement should skip parked ideas: %s", got)
	}
	runDeferralCommand(t, "undefer", parked.ID())
	triage = readDeferralJSON[triageJSON](t, "inbox", "triage", "--json")
	if len(triage.Ideas) != 1 || triage.Ideas[0].ID != parked.ID() {
		t.Errorf("undeferred idea did not return to triage: %+v", triage)
	}
}

func TestDeferredBoardVisibleByDefault(t *testing.T) {
	st := setupRepo(t)
	accepted := featureWithStatus(t, st, "Parked feature", "accepted")
	idea := newIdea(t, st, "Parked idea", map[string][]string{"status": {ideaRefined}})
	runDeferralCommand(t, "defer", accepted)
	runDeferralCommand(t, "defer", idea.ID())
	h := testWebHandler(st, loadConfig(st.Root), "token")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/board", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("/board returned %d", w.Code)
	}
	_, column, ok := strings.Cut(w.Body.String(), "<h2>Deferred ")
	if !ok || !strings.Contains(column, `href="/spec/`+accepted+`"`) ||
		!strings.Contains(column, `href="/spec/`+idea.ID()+`"`) ||
		strings.Contains(w.Body.String(), "<h2>ready ") || strings.Contains(w.Body.String(), "<h2>accepted ") {
		t.Errorf("board should group parked entries without advertising readiness:\n%s", w.Body.String())
	}
}

func TestDeferAndUndeferNoOpsAndErrors(t *testing.T) {
	st := setupRepo(t)
	id := featureWithStatus(t, st, "Accepted", "accepted")
	path := st.Get(id).Path
	assertNoWrite := func(args ...string) {
		t.Helper()
		stamp := time.Unix(1_700_000_000, 0)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		runDeferralCommand(t, args...)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(stamp) {
			t.Errorf("spec %v should not rewrite an unchanged spec", args)
		}
	}
	assertNoWrite("undefer", id)
	runDeferralCommand(t, "defer", id, "later")
	assertNoWrite("defer", id, "later")
	assertNoWrite("defer", id)
	runDeferralCommand(t, "archive", "--force", id)
	for _, command := range []string{"defer", "undefer"} {
		for _, tc := range []struct{ id, message string }{{id, "archived — run spec unarchive " + id}, {"FEAT-999", "no spec with id FEAT-999"}} {
			var out, errOut bytes.Buffer
			if code := run([]string{command, tc.id}, &out, &errOut); code == 0 || !strings.Contains(errOut.String(), tc.message) {
				t.Errorf("spec %s %s: got exit %d, stderr %q, want %q", command, tc.id, code, errOut.String(), tc.message)
			}
		}
	}
}

func TestIsDeferredMarkerValues(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{{"true", true}, {"yes", true}, {"1", true}, {"TRUE", true}, {"false", false}, {"no", false}, {"0", false}, {"", false}} {
		s := Spec{Meta: map[string][]string{"deferred": {tc.value}, "status": {"accepted"}}}
		if s.IsDeferred() != tc.want || s.Status() != "accepted" {
			t.Errorf("deferred: %q: got parked=%v, status=%s", tc.value, s.IsDeferred(), s.Status())
		}
	}
}
