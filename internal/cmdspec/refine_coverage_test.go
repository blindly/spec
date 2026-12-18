package cmdspec

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestExtractCoverageProposal(t *testing.T) {
	const body = "# Title\n\n## Design\n\nDesign.\n"
	for _, tc := range []struct {
		name, tail string
		want       []string
		strips     bool
		invalid    bool
	}{
		{name: "missing"},
		{name: "nonfinal mention", tail: "SPEC-COVERS: main.go\n\nMore body text.\n"},
		{name: "normalized", tail: "SPEC-COVERS: ././main.go, .\\src\\work.go , .//docs//help.md, templates/\n\n", want: []string{"main.go", "src/work.go", "docs/help.md", "templates/"}, strips: true},
		{name: "CRLF", tail: "SPEC-COVERS: main.go\r\n\r\n", want: []string{"main.go"}, strips: true},
		{name: "empty proposal", tail: "SPEC-COVERS: \n", strips: true, invalid: true},
		{name: "empty entry", tail: "SPEC-COVERS: main.go, , test.go\n", strips: true, invalid: true},
		{name: "trailing comma", tail: "SPEC-COVERS: main.go,\n", strips: true, invalid: true},
		{name: "absolute", tail: "SPEC-COVERS: main.go, /tmp/abs.go\n", strips: true, invalid: true},
		{name: "windows volume", tail: "SPEC-COVERS: ./C:\\abs.go\n", strips: true, invalid: true},
		{name: "windows drive-relative", tail: "SPEC-COVERS: C:abs.go\n", strips: true, invalid: true},
		{name: "UNC", tail: "SPEC-COVERS: \\\\host\\share\\file.go\n", strips: true, invalid: true},
		{name: "leading traversal", tail: "SPEC-COVERS: ..\\other\\file.go\n", strips: true, invalid: true},
		{name: "embedded traversal", tail: "SPEC-COVERS: src/../file.go\n", strips: true, invalid: true},
		{name: "root", tail: "SPEC-COVERS: ./\n", strips: true, invalid: true},
		{name: "control character", tail: "SPEC-COVERS: bad\x00path\n", strips: true, invalid: true},
		{name: "trailing control character", tail: "SPEC-COVERS: path\t\n", strips: true, invalid: true},
		{name: "unicode control character", tail: "SPEC-COVERS: bad\u0085path\n", strips: true, invalid: true},
		{name: "normalized duplicate", tail: "SPEC-COVERS: ./src/file.go, src\\file.go\n", strips: true, invalid: true},
		{name: "frontmatter syntax", tail: "SPEC-COVERS: >\n", strips: true, invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := body + tc.tail
			gotBody, got, err := extractCoverageProposal(output)
			if (err != nil) != tc.invalid || !slices.Equal(got, tc.want) {
				t.Fatalf("proposal = %v, err = %v; want %v, invalid = %v", got, err, tc.want, tc.invalid)
			}
			wantBody := output
			if tc.strips {
				wantBody = strings.TrimSuffix(body, "\n")
			}
			if gotBody != wantBody {
				t.Fatalf("body = %q, want %q", gotBody, wantBody)
			}
		})
	}
}

func TestMergeRefineCoversPreservesExistingEntries(t *testing.T) {
	existing := []string{"./src/old.go", `tests\old_test.go`, "src/old.go", "legacy/*", "docs/"}
	proposal := []string{"src/old.go", "tests/old_test.go", "legacy/exact.go", "docs/", "new_test.go"}
	want := append(slices.Clone(existing), "legacy/exact.go", "new_test.go")
	if got := mergeRefineCovers(existing, proposal); !slices.Equal(got, want) {
		t.Fatalf("covers = %v, want %v", got, want)
	}
}

func TestRefineFileInventory(t *testing.T) {
	st := spec.Store{Root: t.TempDir()}
	for i := 0; i < 50; i++ {
		testutil.WriteFile(t, st, fmt.Sprintf("z%02d.go", i), "not included in prompt")
	}
	for _, p := range []string{"agent.go", "agent_test.go", "README.md", "docs/help.md", "skills/spec-ready/pre-invoke.py", ".spec/templates/feature.md", "vendor/excluded.go", "src/node_modules/excluded.js", "src/lib/deep/excluded.go", ".spec/secrets.yml"} {
		testutil.WriteFile(t, st, p, "not included in prompt")
	}
	inventory := refineFileInventory(st.Root)
	for _, p := range []string{"agent.go", "agent_test.go", "README.md", "docs/help.md", "skills/spec-ready/pre-invoke.py", ".spec/templates/feature.md"} {
		if !strings.Contains(inventory, "- "+p+"\n") {
			t.Errorf("inventory missing %s", p)
		}
	}
	if strings.Count(inventory, "\n- ") > 36 || strings.Contains(inventory, "z49.go") || strings.Contains(inventory, "excluded") || strings.Contains(inventory, "secrets.yml") || strings.Contains(inventory, "not included in prompt") {
		t.Fatalf("inventory too broad: %s", inventory)
	}
	if again := refineFileInventory(st.Root); inventory != again {
		t.Fatal("inventory is nondeterministic")
	}
}

func TestRefineCoverageLifecycle(t *testing.T) {
	const body = "# Work\n\n## Summary\n\nImproved behavior.\n"
	const statuses = "statuses: [draft, proposed, accepted, in_progress, implemented, retired]\n"
	for _, tc := range []struct {
		name, kind, status, customConfig, tail string
		existing, want, warnings               []string
		coveragePrompt, invalidBody            bool
	}{
		{name: "draft estimate", status: "draft", tail: "SPEC-COVERS: agent.go, tests/new_test.go\n", want: []string{"agent.go", "tests/new_test.go"}, coveragePrompt: true},
		{name: "accepted union and type suggestion", status: "accepted", tail: "SPEC-TYPE-SUGGESTION: adr: describes a decision\nSPEC-COVERS: agent.go, new.go, README.md\n", existing: []string{"./agent.go", "old.go"}, want: []string{"./agent.go", "old.go", "new.go", "README.md"}, warnings: []string{"agent suggests adr"}, coveragePrompt: true},
		{name: "malformed with coverage", status: "proposed", tail: "SPEC-COVERS: okay.go, /not-okay.go\n", existing: []string{"old.go"}, want: []string{"old.go"}, warnings: []string{"ignored malformed SPEC-COVERS"}, coveragePrompt: true},
		{name: "malformed without coverage", status: "draft", tail: "SPEC-COVERS: a.go, ./a.go\n", warnings: []string{"ignored malformed SPEC-COVERS", "will block apply until covers:"}, coveragePrompt: true},
		{name: "missing without coverage", status: "accepted", warnings: []string{"will block apply until covers:"}, coveragePrompt: true},
		{name: "missing with coverage", status: "draft", existing: []string{"old.go"}, want: []string{"old.go"}, coveragePrompt: true},
		{name: "implemented ignores proposal", status: "implemented", tail: "SPEC-COVERS: new.go\n", existing: []string{"old.go", "./legacy.go"}, want: []string{"old.go", "./legacy.go"}},
		{name: "implemented with no coverage", status: "implemented", tail: "SPEC-COVERS: new.go\n"},
		{name: "deprecated ignores proposal", status: "deprecated", tail: "SPEC-COVERS: new.go\n"},
		{name: "custom pre-implementation status", status: "in_progress", customConfig: statuses, tail: "SPEC-COVERS: new.go\n", want: []string{"new.go"}, coveragePrompt: true},
		{name: "custom status after implementation", status: "retired", customConfig: statuses, tail: "SPEC-COVERS: new.go\n"},
		{name: "custom done status before implementation", status: "in_progress", customConfig: statuses + "done_statuses: [in_progress]\n", tail: "SPEC-COVERS: new.go\n"},
		{name: "task unchanged", kind: "task", status: "draft", tail: "SPEC-TYPE-SUGGESTION: adr: describes a decision\n", warnings: []string{"agent suggests adr"}},
		{name: "invalid body leaves spec untouched", status: "draft", tail: "SPEC-COVERS: new.go\n", coveragePrompt: true, invalidBody: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			kind := tc.kind
			if kind == "" {
				kind = "feature"
			}
			meta := map[string][]string{"status": {tc.status}, "depends_on": {"FEAT-999"}, "custom": {"one", "two"}}
			if tc.existing != nil {
				meta["covers"] = tc.existing
			}
			s, err := st.Create(kind, "Work", "# Work\n\nOriginal body.\n", meta)
			if err != nil {
				t.Fatal(err)
			}
			before := st.Get(s.ID())
			output := body + tc.tail
			if tc.invalidBody {
				output = "Not markdown.\n" + tc.tail
			}
			testutil.FakeRefineAgent(t, st, output)
			testutil.WriteFile(t, st, "fakeagent.sh", "cat > prompt.txt\ncat agent-out.txt\n")
			if tc.customConfig != "" {
				testutil.WriteFile(t, st, ".spec/config.yml", "agent_cmd: sh fakeagent.sh\n"+tc.customConfig)
			}
			testutil.WriteFile(t, st, "agent.go", "package main\n")
			var warnings bytes.Buffer
			err = CmdRefineArgs([]string{s.ID()}, io.Discard, &warnings)
			after := st.Get(s.ID())
			if tc.invalidBody {
				if err == nil || after.Body != before.Body || !reflect.DeepEqual(after.Meta, before.Meta) {
					t.Fatalf("invalid body changed the spec: err=%v, spec=%+v", err, after)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(after.Body) != strings.TrimSpace(body) {
				t.Fatalf("unexpected saved body: %q", after.Body)
			}
			if tc.want != nil {
				before.Meta["covers"] = tc.want
			}
			if !reflect.DeepEqual(after.Meta, before.Meta) {
				t.Fatalf("meta = %v, want %v", after.Meta, before.Meta)
			}
			for _, w := range tc.warnings {
				if !strings.Contains(warnings.String(), w) {
					t.Errorf("missing warning %q in %q", w, warnings.String())
				}
			}
			if strings.Count(warnings.String(), "warning:") != len(tc.warnings) {
				t.Errorf("unexpected warnings: %q", warnings.String())
			}
			prompt, err := os.ReadFile(filepath.Join(st.Root, "prompt.txt"))
			if err != nil {
				t.Fatal(err)
			}
			for _, fragment := range []string{"SPEC-COVERS:", "Implementation file inventory", "- agent.go\n"} {
				if strings.Contains(string(prompt), fragment) != tc.coveragePrompt {
					t.Errorf("prompt should include %q: %v", fragment, tc.coveragePrompt)
				}
			}
		})
	}
}

func TestNewFeatureExplainsCoverage(t *testing.T) {
	st := repofixture.Setup(t)
	var out bytes.Buffer
	if err := CmdNew(&out, io.Discard, "feature", "New feature"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"covers:", "spec-ready", "spec refine FEAT-001"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("new feature guidance missing %q: %s", want, &out)
		}
	}
	if s := st.Get("FEAT-001"); s == nil || len(s.Field("covers")) != 0 {
		t.Fatal("creation should not invent coverage")
	} else if _, exists := s.Meta["covers"]; exists {
		t.Fatal("creation should not write an empty covers field")
	}
}
