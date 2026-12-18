package cmdreport

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestRoadmapExternalBlocker(t *testing.T) {
	st := testutil.SetupFiles(t)
	up := repofixture.NewUpstreamRepo(t, filepath.Dir(st.Root))
	upPending := testutil.FeatureWithStatus(t, up, "upstream pending", "proposed")

	// configure the alias in repo config
	testutil.WriteFile(t, st, ".spec/config.yml",
		"agent: none\nrepo_aliases: [\"ts-engine="+up.Root+"\"]\n")

	local := testutil.FeatureWithStatus(t, st, "consumer", "accepted")
	if err := repo.SetSpecMeta(st.Get(local), map[string][]string{"depends_on": {"ts-engine:" + upPending}}); err != nil {
		t.Fatal(err)
	}

	cfg := config.LoadConfig(st.Root)
	rm := CollectOperationalRoadmap(st, cfg)
	if len(rm.Blocked) != 1 {
		t.Fatalf("expected one blocked entry, got ready=%d blocked=%d", len(rm.Ready), len(rm.Blocked))
	}
	dep := rm.Blocked[0].Blockers[0]
	if !dep.External || dep.Satisfied || dep.Id != "ts-engine:"+upPending {
		t.Fatalf("unexpected external blocker: %+v", dep)
	}

	out := WriteOperationalRoadmap(st, cfg)
	if !strings.Contains(out, "external") || !strings.Contains(out, "ts-engine:"+upPending) {
		t.Fatalf("roadmap missing external blocker:\n%s", out)
	}
}
