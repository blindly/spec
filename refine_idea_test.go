package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeRefineAgent configures an agent that ignores its prompt and prints
// output verbatim.
func fakeRefineAgent(t *testing.T, st Store, output string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	outFile := filepath.Join(st.Root, "agent-out.txt")
	os.WriteFile(outFile, []byte(output), 0o644)
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > /dev/null\ncat '"+outFile+"'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"), []byte("agent_cmd: sh "+fake+"\n"), 0o644)
}

func runRefine(id string, force bool) (string, error) {
	var out bytes.Buffer
	err := refine(&out, io.Discard, id, force)
	return out.String(), err
}

const refinedBody = "# pick a db\n\n## Notes\n\nPostgres or SQLite for the cache?\n"

func TestRefineIdeaRecordsSuggestion(t *testing.T) {
	st := setupRepo(t)
	newIdea(t, st, "pick a db", nil)
	fakeRefineAgent(t, st, refinedBody+"\nSPEC-TYPE-SUGGESTION: adr: choosing between two databases\n")
	setTerminal(t, false)
	out, err := runRefine("IDEA-001", false)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	s := st.Get("IDEA-001")
	if metaGet(s.Meta, "suggested_type", "") != "adr" || metaGet(s.Meta, "suggested_reason", "") != "choosing between two databases" {
		t.Fatalf("suggestion not recorded: %v", s.Meta)
	}
	if s.Status() != "refined" {
		t.Fatalf("new idea should become refined, got %s", s.Status())
	}
	if strings.Contains(s.Body, "SPEC-TYPE") || !strings.Contains(s.Body, "Postgres or SQLite") {
		t.Fatalf("bad saved body:\n%s", s.Body)
	}
	if !strings.Contains(out, "Suggested: adr — choosing between two databases") || !strings.Contains(out, "To promote: spec promote IDEA-001 adr") {
		t.Fatalf("non-terminal output should print the promote command:\n%s", out)
	}
	if strings.Contains(out, "[y/N]") {
		t.Fatal("must not prompt when not on a terminal")
	}
	// refining again keeps "refined"
	if _, err := runRefine("IDEA-001", false); err != nil || st.Get("IDEA-001").Status() != "refined" {
		t.Fatalf("refined idea should stay refined: %v", err)
	}
}

func TestRefineIdeaMissingOrInvalidSuggestion(t *testing.T) {
	for name, tail := range map[string]string{
		"missing": "",
		"invalid": "\nSPEC-TYPE-SUGGESTION: bug: not a type\n",
		"idea":    "\nSPEC-TYPE-SUGGESTION: idea: still an idea\n",
	} {
		t.Run(name, func(t *testing.T) {
			st := setupRepo(t)
			newIdea(t, st, "pick a db", map[string][]string{"suggested_type": {"feature"}, "suggested_reason": {"earlier"}})
			fakeRefineAgent(t, st, refinedBody+tail)
			setTerminal(t, false)
			out, err := runRefine("IDEA-001", false)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, "No type suggestion from agent (kept earlier suggestion: feature)") {
				t.Fatalf("output:\n%s", out)
			}
			s := st.Get("IDEA-001")
			if metaGet(s.Meta, "suggested_type", "") != "feature" || metaGet(s.Meta, "suggested_reason", "") != "earlier" {
				t.Fatalf("earlier suggestion lost: %v", s.Meta)
			}
			if !strings.Contains(s.Body, "Postgres or SQLite") || strings.Contains(s.Body, "SPEC-TYPE") {
				t.Fatalf("body not saved cleanly:\n%s", s.Body)
			}
		})
	}
}

func TestRefineDiscardedIdeaNeedsForce(t *testing.T) {
	st := setupRepo(t)
	newIdea(t, st, "dead", map[string][]string{"status": {"discarded"}})
	fakeRefineAgent(t, st, "# dead\n\n## Notes\n\nn\n\nSPEC-TYPE-SUGGESTION: feature: f\n")
	setTerminal(t, false)
	if _, err := runRefine("IDEA-001", false); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("expected --force error, got %v", err)
	}
	if _, err := runRefine("IDEA-001", true); err != nil {
		t.Fatal(err)
	}
	if s := st.Get("IDEA-001"); metaGet(s.Meta, "suggested_type", "") != "feature" {
		t.Fatal("--force refine didn't record the suggestion")
	}
}

func TestRefineIdeaOnTerminalDoesNotPrompt(t *testing.T) {
	st := setupRepo(t)
	newIdea(t, st, "pick a db", nil)
	fakeRefineAgent(t, st, refinedBody+"\nSPEC-TYPE-SUGGESTION: adr: a choice\n")
	setTerminal(t, true)

	out, err := runRefine("IDEA-001", false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "[y/N]") || !strings.Contains(out, "To promote: spec promote IDEA-001 adr") {
		t.Fatalf("expected a promotion command without a prompt:\n%s", out)
	}
	if s := st.Get("IDEA-001"); s == nil || s.Status() != "refined" || st.Get("ADR-001") != nil {
		t.Fatalf("expected a refined idea to remain in the inbox: %+v", s)
	}
}

func TestRefineIdeaHeuristicWithoutAgent(t *testing.T) {
	st := setupRepo(t)
	notes := "# cache store\n\n## Notes\n\nShould we use Postgres vs SQLite? Need to decide.\n"
	idea := newIdea(t, st, "cache store", nil)
	os.WriteFile(idea.Path, []byte(dumpFrontmatter(idea.Meta, notes)), 0o644)
	setTerminal(t, false)
	out, err := runRefine("IDEA-001", false)
	if err != nil {
		t.Fatal(err)
	}
	s := st.Get("IDEA-001")
	if metaGet(s.Meta, "suggested_type", "") != "adr" || !strings.HasPrefix(metaGet(s.Meta, "suggested_reason", ""), "heuristic: ") {
		t.Fatalf("heuristic suggestion not recorded: %v\n%s", s.Meta, out)
	}
	if strings.TrimSpace(s.Body) != strings.TrimSpace(notes) || s.Status() != "new" {
		t.Fatalf("heuristic must not rewrite the body or status: %q %s", s.Body, s.Status())
	}
	// no signal → message, nothing recorded
	newIdea(t, st, "vague", nil)
	out, err = runRefine("IDEA-002", false)
	if err != nil || !strings.Contains(out, "no clear type signal") || metaGet(st.Get("IDEA-002").Meta, "suggested_type", "") != "" {
		t.Fatalf("no-signal case: %v\n%s", err, out)
	}
}

func TestSuggestTypeHeuristic(t *testing.T) {
	cases := map[string]string{
		"Postgres vs SQLite — which should we choose?":    "adr",
		"Use X instead of Y; record the alternatives":     "adr",
		"Users can export reports.\n- [ ] CSV\n- [ ] PDF": "feature",
		"The API must return 404 and should log it":       "feature",
		"# vague\n\n## Notes\n\nTODO: what's the idea?\n": "",
		"something about search":                          "",
	}
	for in, want := range cases {
		if got, reason := suggestTypeHeuristic(in); got != want || (want != "" && !strings.HasPrefix(reason, "heuristic: ")) {
			t.Fatalf("%q: got %q (%s), want %q", in, got, reason, want)
		}
	}
}

func TestRefineTypedSpecUnchanged(t *testing.T) {
	st := setupRepo(t)
	featureWithStatus(t, st, "plain", "draft")
	fakeRefineAgent(t, st, "# plain\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n")
	setTerminal(t, true)
	out, err := runRefine("FEAT-001", false)
	if err != nil {
		t.Fatal(err)
	}
	s := st.Get("FEAT-001")
	if s.Status() != "draft" || metaGet(s.Meta, "suggested_type", "") != "" || strings.Contains(out, "Promote") {
		t.Fatalf("typed-spec refine changed behavior: %v\n%s", s.Meta, out)
	}
}

func TestInboxRefineBatchRefinesOnlyRawActiveIdeas(t *testing.T) {
	st := setupRepo(t)
	newIdea(t, st, "raw one", nil)
	newIdea(t, st, "already refined", map[string][]string{"status": {"refined"}})
	newIdea(t, st, "discarded", map[string][]string{"status": {"discarded"}})
	archived := newIdea(t, st, "archived", nil)
	if _, err := st.Archive(archived); err != nil {
		t.Fatal(err)
	}
	newIdea(t, st, "raw two", nil)
	fakeRefineAgent(t, st, refinedBody+"\nSPEC-TYPE-SUGGESTION: feature: batch refinement\n")

	var out, errOut bytes.Buffer
	if err := cmdInbox(nil, &out, &errOut, []string{"refine"}); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	text := out.String()
	first, second := strings.Index(text, "attempting IDEA-001"), strings.Index(text, "attempting IDEA-005")
	if first < 0 || second < 0 || first > second {
		t.Fatalf("raw ideas were not attempted in ID order:\n%s", text)
	}
	for _, id := range []string{"IDEA-002", "IDEA-003", "IDEA-004"} {
		if strings.Contains(text, "attempting "+id) {
			t.Fatalf("%s should not be attempted:\n%s", id, text)
		}
	}
	for _, id := range []string{"IDEA-001", "IDEA-005"} {
		s := st.Get(id)
		if s.Status() != "refined" || metaGet(s.Meta, "suggested_type", "") != "feature" || !strings.Contains(s.Body, "Postgres or SQLite") {
			t.Fatalf("%s was not refined in place: status=%s meta=%v body=%q", id, s.Status(), s.Meta, s.Body)
		}
	}
	if st.Get("FEAT-001") != nil {
		t.Fatal("batch refinement must not promote ideas or create typed specs")
	}
	for _, want := range []string{
		"Inbox refine summary: 2 refined, 1 skipped, 0 failed",
		"Refined: IDEA-001, IDEA-005",
		"Skipped (already refined): IDEA-002",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("summary missing %q:\n%s", want, text)
		}
	}
}

func TestInboxRefineBatchContinuesAfterFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := setupRepo(t)
	newIdea(t, st, "raw one", nil)
	bad := newIdea(t, st, "raw failure", nil)
	original, err := os.ReadFile(bad.Path)
	if err != nil {
		t.Fatal(err)
	}
	newIdea(t, st, "raw three", nil)

	outFile := filepath.Join(st.Root, "agent-out.txt")
	os.WriteFile(outFile, []byte(refinedBody+"\nSPEC-TYPE-SUGGESTION: feature: batch refinement\n"), 0o644)
	promptFile := filepath.Join(st.Root, "agent-prompt.txt")
	allowFile := filepath.Join(st.Root, "allow-idea-002")
	fake := filepath.Join(st.Root, "fakeagent.sh")
	script := "#!/bin/sh\ncat > '" + promptFile + "'\nif grep -q 'id IDEA-002' '" + promptFile + "' && test ! -f '" + allowFile + "'; then\n  echo 'plain text without a heading'\nelse\n  cat '" + outFile + "'\nfi\n"
	os.WriteFile(fake, []byte(script), 0o755)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"), []byte("agent_cmd: sh "+fake+"\n"), 0o644)

	var out bytes.Buffer
	err = cmdInbox(nil, &out, io.Discard, []string{"refine"})
	if err == nil || !strings.Contains(err.Error(), "1 inbox idea(s) failed refinement") {
		t.Fatalf("expected a nonzero batch failure, got %v", err)
	}
	text := out.String()
	one, two, three := strings.Index(text, "attempting IDEA-001"), strings.Index(text, "attempting IDEA-002"), strings.Index(text, "attempting IDEA-003")
	if one < 0 || two < 0 || three < 0 || !(one < two && two < three) {
		t.Fatalf("batch did not attempt ideas serially in ID order:\n%s", text)
	}
	if st.Get("IDEA-001").Status() != "refined" || st.Get("IDEA-003").Status() != "refined" {
		t.Fatalf("successful ideas were not retained around the failure: %s %s", st.Get("IDEA-001").Status(), st.Get("IDEA-003").Status())
	}
	if st.Get("IDEA-002").Status() != "new" {
		t.Fatalf("failed idea status changed: %s", st.Get("IDEA-002").Status())
	}
	data, err := os.ReadFile(bad.Path)
	if err != nil || string(data) != string(original) {
		t.Fatalf("failed idea file changed: %v\n%s", err, data)
	}
	for _, want := range []string{
		"Inbox refine summary: 2 refined, 0 skipped, 1 failed",
		"Failed: IDEA-002 — agent returned no markdown body",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("summary missing %q:\n%s", want, text)
		}
	}

	if err := os.WriteFile(allowFile, []byte("retry\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := cmdInbox(nil, &out, io.Discard, []string{"refine"}); err != nil {
		t.Fatalf("rerun should retry the still-raw failure successfully: %v\n%s", err, out.String())
	}
	text = out.String()
	if strings.Contains(text, "attempting IDEA-001") || strings.Contains(text, "attempting IDEA-003") || !strings.Contains(text, "attempting IDEA-002") {
		t.Fatalf("rerun did not skip prior successes and retry the raw idea:\n%s", text)
	}
	if st.Get("IDEA-002").Status() != "refined" {
		t.Fatalf("retried idea status = %s", st.Get("IDEA-002").Status())
	}
	for _, want := range []string{
		"Inbox refine summary: 1 refined, 2 skipped, 0 failed",
		"Skipped (already refined): IDEA-001, IDEA-003",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("rerun summary missing %q:\n%s", want, text)
		}
	}
}

func TestInboxRefineBatchNoEligibleIdeas(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := setupRepo(t)
	newIdea(t, st, "already refined", map[string][]string{"status": {"refined"}})
	promptFile := filepath.Join(st.Root, "agent-prompt.txt")
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > '"+promptFile+"'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, configDir, "config.yml"), []byte("agent_cmd: sh "+fake+"\n"), 0o644)

	var out bytes.Buffer
	if err := cmdInbox(nil, &out, io.Discard, []string{"refine"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No inbox ideas need refinement.") || !strings.Contains(out.String(), "Inbox refine summary: 0 refined, 1 skipped, 0 failed") {
		t.Fatalf("no-work output:\n%s", out.String())
	}
	if _, err := os.Stat(promptFile); !os.IsNotExist(err) {
		t.Fatalf("agent was invoked despite no eligible ideas: %v", err)
	}
}

func TestInboxRefineBatchRequiresAgent(t *testing.T) {
	st := setupRepo(t)
	idea := newIdea(t, st, "raw", nil)
	original, err := os.ReadFile(idea.Path)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = cmdInbox(nil, &out, io.Discard, []string{"refine"})
	if err == nil || !strings.Contains(err.Error(), "inbox refine requires an LLM agent") {
		t.Fatalf("expected missing-agent error, got %v", err)
	}
	data, _ := os.ReadFile(idea.Path)
	if string(data) != string(original) {
		t.Fatal("missing-agent run changed the idea")
	}
}

func TestInboxRefineHelp(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"inbox", "refine", "--help"}, &out, &errOut); code != 0 {
		t.Fatalf("help exit %d: %s", code, errOut.String())
	}
	text := out.String()
	for _, want := range []string{"spec inbox refine", "raw active inbox idea", "already-refined", "discarded, archived, and deferred", "exits nonzero"} {
		if !strings.Contains(text, want) {
			t.Fatalf("help missing %q:\n%s", want, text)
		}
	}
}

func TestInboxRefineBatchUsesDesignAgent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := setupRepo(t)
	newIdea(t, st, "raw", nil)
	log := filepath.Join(st.Root, "agent.log")
	writeFile(t, st, "base.sh", "cat >/dev/null\nprintf 'base\\n' >> '"+log+"'\necho plain-base-output\n")
	writeFile(t, st, "design.sh", "cat >/dev/null\nprintf 'design\\n' >> '"+log+"'\nprintf '%s\\n' '# raw' '' '## Notes' '' 'Refined by design.' '' 'SPEC-TYPE-SUGGESTION: feature: design class'\n")
	writeAgentConfigs(t, st, "agent_cmd: sh ./base.sh\ndesign_agent_cmd: sh ./design.sh\n", "")

	var out bytes.Buffer
	if err := cmdInbox(nil, &out, io.Discard, []string{"refine"}); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	data, err := os.ReadFile(log)
	if err != nil || string(data) != "design\n" {
		t.Fatalf("batch used wrong agent class: %q, %v", data, err)
	}
	if s := st.Get("IDEA-001"); s.Status() != "refined" || metaGet(s.Meta, "suggested_type", "") != "feature" {
		t.Fatalf("design refinement not saved: status=%s meta=%v", s.Status(), s.Meta)
	}
}
