package cmdcheck

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestParseCrossRepoRef(t *testing.T) {
	cases := []struct {
		in  string
		ok  bool
		key string
	}{
		{"ts-engine:FEAT-020", true, "ts-engine:FEAT-020"},
		{"FEAT-020", false, ""},
		{"ts-engine:", false, ""},
		{":FEAT-020", false, ""},
		{"ts-engine:not-a-id", false, ""},
		{"a:b:FEAT-001", false, ""},
		{"alias:PROJ-001", true, "alias:PROJ-001"},
	}
	for _, tc := range cases {
		got, ok := ParseCrossRepoRef(tc.in)
		if ok != tc.ok {
			t.Errorf("%q: ok=%v want %v", tc.in, ok, tc.ok)
			continue
		}
		if ok && got.Key() != tc.key {
			t.Errorf("%q: key=%q want %q", tc.in, got.Key(), tc.key)
		}
	}
}

func TestCrossRepoResolutionAndSatisfaction(t *testing.T) {
	st := testutil.SetupFiles(t)
	up := repofixture.NewUpstreamRepo(t, filepath.Dir(st.Root))
	upFeature := testutil.FeatureWithStatus(t, up, "upstream api", "implemented")
	upPending := testutil.FeatureWithStatus(t, up, "upstream pending", "proposed")

	cfg := config.LoadConfig(st.Root)
	cfg.RepoAliases = []string{"ts-engine=" + up.Root}

	done := loadCrossRepoStatus(cfg, crossRepoRef{alias: "ts-engine", specID: upFeature})
	if !done.found || !done.satisfied {
		t.Fatalf("expected satisfied upstream feature, got %+v", done)
	}
	pending := loadCrossRepoStatus(cfg, crossRepoRef{alias: "ts-engine", specID: upPending})
	if !pending.found || pending.satisfied {
		t.Fatalf("expected unsatisfied upstream feature, got %+v", pending)
	}
	if err := repo.SetSpecMeta(up.Get(upFeature), map[string][]string{"deferred": {"true"}}); err != nil {
		t.Fatal(err)
	}
	parked := RoadmapDependencyState(cfg, nil, "ts-engine:"+upFeature)
	if parked.Missing || !parked.External || parked.Satisfied || parked.Status != "implemented" {
		t.Fatalf("deferred upstream work should block without changing status: %+v", parked)
	}
	missing := loadCrossRepoStatus(cfg, crossRepoRef{alias: "ts-engine", specID: "FEAT-999"})
	if missing.found || missing.status != "missing" {
		t.Fatalf("expected missing spec, got %+v", missing)
	}
	unknownAlias := loadCrossRepoStatus(cfg, crossRepoRef{alias: "nope", specID: "FEAT-001"})
	if unknownAlias.found || unknownAlias.detail == "" {
		t.Fatalf("expected unresolved alias with detail, got %+v", unknownAlias)
	}
}

func TestValidateAcceptsCrossRepoDeps(t *testing.T) {
	st := testutil.SetupFiles(t)
	local := testutil.FeatureWithStatus(t, st, "consumer", "accepted")
	if err := repo.SetSpecMeta(st.Get(local), map[string][]string{"depends_on": {"ts-engine:FEAT-020"}}); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	if err := CmdValidate(&out, &errs); err != nil {
		t.Fatalf("cross-repo depends_on should not fail validation: %v\n%s", err, out.String())
	}
}

func TestCheckWarnsUnresolvedCrossRepo(t *testing.T) {
	st := testutil.SetupFiles(t)
	local := testutil.FeatureWithStatus(t, st, "consumer", "accepted")
	if err := repo.SetSpecMeta(st.Get(local), map[string][]string{"depends_on": {"ghost:FEAT-020"}}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	_ = CmdCheck(&out, io.Discard)
	if !strings.Contains(out.String(), "unresolved cross-repo dependency ghost:FEAT-020") {
		t.Fatalf("check did not warn about unresolved cross-repo dep:\n%s", out.String())
	}
}
