package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newUpstreamRepo creates a second spec-managed repo under a fresh temp dir
// and returns it. The caller must have set HOME/XDG via its own setupRepo;
// this helper only builds a sibling tree, so it does not change the cwd.
func newUpstreamRepo(t *testing.T, base string) Store {
	t.Helper()
	root := filepath.Join(base, "ts-engine")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	if err := cmdInit(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	return Store{Root: root}
}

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
		got, ok := parseCrossRepoRef(tc.in)
		if ok != tc.ok {
			t.Errorf("%q: ok=%v want %v", tc.in, ok, tc.ok)
			continue
		}
		if ok && got.key() != tc.key {
			t.Errorf("%q: key=%q want %q", tc.in, got.key(), tc.key)
		}
	}
}

func TestCrossRepoResolutionAndSatisfaction(t *testing.T) {
	st := setupRepo(t)
	up := newUpstreamRepo(t, filepath.Dir(st.Root))
	upFeature := featureWithStatus(t, up, "upstream api", "implemented")
	upPending := featureWithStatus(t, up, "upstream pending", "proposed")

	cfg := loadConfig(st.Root)
	cfg.RepoAliases = []string{"ts-engine=" + up.Root}

	done := loadCrossRepoStatus(cfg, crossRepoRef{alias: "ts-engine", specID: upFeature})
	if !done.found || !done.satisfied {
		t.Fatalf("expected satisfied upstream feature, got %+v", done)
	}
	pending := loadCrossRepoStatus(cfg, crossRepoRef{alias: "ts-engine", specID: upPending})
	if !pending.found || pending.satisfied {
		t.Fatalf("expected unsatisfied upstream feature, got %+v", pending)
	}
	if err := setSpecMeta(up.Get(upFeature), map[string][]string{"deferred": {"true"}}); err != nil {
		t.Fatal(err)
	}
	parked := roadmapDependencyState(cfg, nil, "ts-engine:"+upFeature)
	if parked.missing || !parked.external || parked.satisfied || parked.status != "implemented" {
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

func TestRoadmapExternalBlocker(t *testing.T) {
	st := setupRepo(t)
	up := newUpstreamRepo(t, filepath.Dir(st.Root))
	upPending := featureWithStatus(t, up, "upstream pending", "proposed")

	// configure the alias in repo config
	writeFile(t, st, ".spec/config.yml",
		"agent: none\nrepo_aliases: [\"ts-engine="+up.Root+"\"]\n")

	local := featureWithStatus(t, st, "consumer", "accepted")
	if err := setSpecMeta(st.Get(local), map[string][]string{"depends_on": {"ts-engine:" + upPending}}); err != nil {
		t.Fatal(err)
	}

	cfg := loadConfig(st.Root)
	rm := collectOperationalRoadmap(st, cfg)
	if len(rm.blocked) != 1 {
		t.Fatalf("expected one blocked entry, got ready=%d blocked=%d", len(rm.ready), len(rm.blocked))
	}
	dep := rm.blocked[0].blockers[0]
	if !dep.external || dep.satisfied || dep.id != "ts-engine:"+upPending {
		t.Fatalf("unexpected external blocker: %+v", dep)
	}

	out := writeOperationalRoadmap(st, cfg)
	if !strings.Contains(out, "external") || !strings.Contains(out, "ts-engine:"+upPending) {
		t.Fatalf("roadmap missing external blocker:\n%s", out)
	}
}

func TestValidateAcceptsCrossRepoDeps(t *testing.T) {
	st := setupRepo(t)
	local := featureWithStatus(t, st, "consumer", "accepted")
	if err := setSpecMeta(st.Get(local), map[string][]string{"depends_on": {"ts-engine:FEAT-020"}}); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	if err := cmdValidate(&out, &errs); err != nil {
		t.Fatalf("cross-repo depends_on should not fail validation: %v\n%s", err, out.String())
	}
}

func TestCheckWarnsUnresolvedCrossRepo(t *testing.T) {
	st := setupRepo(t)
	local := featureWithStatus(t, st, "consumer", "accepted")
	if err := setSpecMeta(st.Get(local), map[string][]string{"depends_on": {"ghost:FEAT-020"}}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	_ = cmdCheck(&out, io.Discard)
	if !strings.Contains(out.String(), "unresolved cross-repo dependency ghost:FEAT-020") {
		t.Fatalf("check did not warn about unresolved cross-repo dep:\n%s", out.String())
	}
}
