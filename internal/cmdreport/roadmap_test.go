package cmdreport

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestOperationalRoadmapReadyBlockedAndFiltered(t *testing.T) {
	st := testutil.SetupFiles(t)
	independent := testutil.FeatureWithStatus(t, st, "independent", "accepted")
	blocker := testutil.FeatureWithStatus(t, st, "blocker", "proposed")
	blocked := testutil.FeatureWithStatus(t, st, "blocked", "accepted")
	if err := repo.SetSpecMeta(st.Get(blocked), map[string][]string{"depends_on": {blocker}}); err != nil {
		t.Fatal(err)
	}
	implementedFeature := testutil.FeatureWithStatus(t, st, "implemented feature", "implemented")
	settledADR := repofixture.CreateTyped(t, st, "adr", "settled decision", "accepted")
	anomalyADR := repofixture.CreateTyped(t, st, "adr", "implemented anomaly", "implemented")
	project := repofixture.CreateTyped(t, st, "project", "active project", "accepted")
	task := repofixture.TaskWithStatus(t, st, "active task", "accepted")
	imported := repofixture.CreateTyped(t, st, "imported", "reference", "draft")
	refined := repofixture.NewIdea(t, st, "refined idea", map[string][]string{"status": {"refined"}, "suggested_type": {"feature"}})
	repofixture.NewIdea(t, st, "new idea", nil)
	repofixture.NewIdea(t, st, "discarded idea", map[string][]string{"status": {"discarded"}})

	var out bytes.Buffer
	if err := CmdRoadmap(&out, io.Discard, ""); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	ready := testutil.RoadmapSection(text, "Ready to advance")
	blockedSection := testutil.RoadmapSection(text, "Blocked")
	promote := testutil.RoadmapSection(text, "Ready to promote")
	for _, id := range []string{independent, blocker, anomalyADR.ID(), project.ID(), task.ID()} {
		if !strings.Contains(ready, id) {
			t.Errorf("ready section missing %s:\n%s", id, text)
		}
	}
	for _, id := range []string{implementedFeature, settledADR.ID(), imported.ID()} {
		if strings.Contains(text, id) {
			t.Errorf("roadmap contains excluded %s:\n%s", id, text)
		}
	}
	if !strings.Contains(blockedSection, blocked) || !strings.Contains(blockedSection, "blocked by **"+blocker+"**") {
		t.Errorf("blocked section missing dependency explanation:\n%s", text)
	}
	if !strings.Contains(promote, refined.ID()) || strings.Contains(promote, "new idea") || strings.Contains(promote, "discarded idea") {
		t.Errorf("wrong ready-to-promote section:\n%s", text)
	}
	if strings.Index(ready, independent) > strings.Index(ready, blocker) {
		t.Errorf("accepted work should sort before proposed work:\n%s", ready)
	}
}

func TestRoadmapDependencySatisfactionMatrix(t *testing.T) {
	st := testutil.SetupFiles(t)
	implementedFeature := testutil.FeatureWithStatus(t, st, "implemented dependency", "implemented")
	implementedTask := repofixture.TaskWithStatus(t, st, "implemented task dependency", "implemented")
	if _, err := st.Archive(implementedTask); err != nil {
		t.Fatal(err)
	}
	acceptedADR := repofixture.CreateTyped(t, st, "adr", "accepted dependency", "accepted")
	implementedADR := repofixture.CreateTyped(t, st, "adr", "implemented adr dependency", "implemented")
	imported := repofixture.CreateTyped(t, st, "imported", "imported dependency", "draft")
	archivedFeature := testutil.FeatureWithStatus(t, st, "archived feature dependency", "implemented")
	if _, err := st.Archive(*st.Get(archivedFeature)); err != nil {
		t.Fatal(err)
	}
	archivedADR := repofixture.CreateTyped(t, st, "adr", "archived adr dependency", "accepted")
	if _, err := st.Archive(archivedADR); err != nil {
		t.Fatal(err)
	}
	archivedImported := repofixture.CreateTyped(t, st, "imported", "archived imported dependency", "draft")
	if _, err := st.Archive(archivedImported); err != nil {
		t.Fatal(err)
	}
	rejected := testutil.FeatureWithStatus(t, st, "rejected dependency", "rejected")
	idea := repofixture.NewIdea(t, st, "idea dependency", map[string][]string{"status": {"refined"}})

	dependentOn := func(dep string) string {
		id := testutil.FeatureWithStatus(t, st, "dependent on "+dep, "accepted")
		if err := repo.SetSpecMeta(st.Get(id), map[string][]string{"depends_on": {dep}}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	satisfied := []string{
		dependentOn(implementedFeature),
		dependentOn(implementedTask.ID()),
		dependentOn(acceptedADR.ID()),
		dependentOn(imported.ID()),
	}
	unsatisfied := []string{
		dependentOn(implementedADR.ID()),
		dependentOn(archivedFeature),
		dependentOn(archivedADR.ID()),
		dependentOn(archivedImported.ID()),
		dependentOn(rejected),
		dependentOn(idea.ID()),
		dependentOn("FEAT-999"),
	}

	var out bytes.Buffer
	if err := CmdRoadmap(&out, io.Discard, ""); err != nil {
		t.Fatal(err)
	}
	ready := testutil.RoadmapSection(out.String(), "Ready to advance")
	blocked := testutil.RoadmapSection(out.String(), "Blocked")
	for _, id := range satisfied {
		if !strings.Contains(ready, id) || strings.Contains(blocked, id) {
			t.Errorf("%s should be ready:\n%s", id, out.String())
		}
	}
	for _, id := range unsatisfied {
		if !strings.Contains(blocked, id) || strings.Contains(ready, id) {
			t.Errorf("%s should be blocked:\n%s", id, out.String())
		}
	}
	if !strings.Contains(blocked, "FEAT-999** (missing)") {
		t.Errorf("missing dependency is not explicit:\n%s", blocked)
	}
}

func TestRoadmapOrdering(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".spec/config.yml", "statuses: [draft, proposed, in_review, accepted, implemented, deprecated, rejected]\n")
	proposed := testutil.FeatureWithStatus(t, st, "proposed", "proposed")
	inReview := testutil.FeatureWithStatus(t, st, "in review", "in_review")
	accepted := testutil.FeatureWithStatus(t, st, "accepted", "accepted")
	unknown := testutil.FeatureWithStatus(t, st, "unknown", "unknown")

	older := repofixture.NewIdea(t, st, "older refined", map[string][]string{"status": {"refined"}, "created": {"2024-01-02"}})
	newer := repofixture.NewIdea(t, st, "newer refined", map[string][]string{"status": {"refined"}, "created": {"2024-01-03"}})

	var out bytes.Buffer
	if err := CmdRoadmap(&out, io.Discard, ""); err != nil {
		t.Fatal(err)
	}
	ready := testutil.RoadmapSection(out.String(), "Ready to advance")
	pos := map[string]int{}
	for label, id := range map[string]string{"accepted": accepted, "in_review": inReview, "proposed": proposed, "unknown": unknown} {
		pos[label] = strings.Index(ready, id)
		if pos[label] < 0 {
			t.Fatalf("%s missing from ready section:\n%s", label, ready)
		}
	}
	if !(pos["accepted"] < pos["in_review"] && pos["in_review"] < pos["proposed"] && pos["proposed"] < pos["unknown"]) {
		t.Fatalf("typed entries not sorted nearest-completion-first with unknown last: %v\n%s", pos, ready)
	}
	promote := testutil.RoadmapSection(out.String(), "Ready to promote")
	if strings.Index(promote, newer.ID()) > strings.Index(promote, older.ID()) {
		t.Fatalf("refined ideas not sorted newest-first:\n%s", promote)
	}
}

func TestRoadmapInventoryModeAndFileOutput(t *testing.T) {
	st := testutil.SetupFiles(t)
	active := testutil.FeatureWithStatus(t, st, "active", "accepted")
	implemented := testutil.FeatureWithStatus(t, st, "implemented", "implemented")
	doneTask := repofixture.TaskWithStatus(t, st, "done", "implemented")
	imported := repofixture.CreateTyped(t, st, "imported", "reference", "draft")
	settledADR := repofixture.CreateTyped(t, st, "adr", "settled", "accepted")
	refined := repofixture.NewIdea(t, st, "refined", map[string][]string{"status": {"refined"}})

	var inventory bytes.Buffer
	if code := cli.ExitStatus(CmdRoadmapArgs([]string{"--inventory"}, &inventory, io.Discard), io.Discard); code != 0 {
		t.Fatalf("roadmap --inventory exited %d", code)
	}
	text := inventory.String()
	if !strings.Contains(text, active) || !strings.Contains(text, implemented) ||
		!strings.Contains(text, imported.ID()) || !strings.Contains(text, settledADR.ID()) ||
		strings.Contains(text, doneTask.ID()) || strings.Contains(text, refined.ID()) {
		t.Fatalf("inventory mode did not preserve legacy filtering:\n%s", text)
	}
	if !strings.Contains(text, "## Accepted") || !strings.Contains(text, "## Implemented") {
		t.Fatalf("inventory mode is not status grouped:\n%s", text)
	}

	operational := filepath.Join(st.Root, "OPERATIONAL.md")
	var out bytes.Buffer
	if code := cli.ExitStatus(CmdRoadmapArgs([]string{operational}, &out, io.Discard), io.Discard); code != 0 {
		t.Fatalf("roadmap file exited %d", code)
	}
	data, err := os.ReadFile(operational)
	if err != nil || !strings.Contains(string(data), "## Ready to advance") {
		t.Fatalf("operational file = %v, %q", err, data)
	}
	legacy := filepath.Join(st.Root, "LEGACY.md")
	out.Reset()
	if code := cli.ExitStatus(CmdRoadmapArgs([]string{"--inventory", legacy}, &out, io.Discard), io.Discard); code != 0 {
		t.Fatalf("roadmap --inventory file exited %d", code)
	}
	data, err = os.ReadFile(legacy)
	if err != nil || !strings.Contains(string(data), "## Implemented") {
		t.Fatalf("inventory file = %v, %q", err, data)
	}
}

func TestRoadmapEmptyOperationalOutput(t *testing.T) {
	testutil.SetupFiles(t)
	var out bytes.Buffer
	if err := CmdRoadmap(&out, io.Discard, ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No active work.") {
		t.Fatalf("empty roadmap should say there is no active work:\n%s", out.String())
	}
}
