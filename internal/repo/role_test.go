package repo_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/cmdreport"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestRoleLoadingAndContext(t *testing.T) {
	st := testutil.SetupFiles(t)
	home := t.TempDir()
	testutil.SetHome(t, home)
	t.Setenv("XDG_CONFIG_HOME", home)
	if err := os.MkdirAll(filepath.Join(home, "spec"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "spec", "role.md"), []byte("GLOBAL ROLE"), 0644); err != nil {
		t.Fatal(err)
	}
	baseline := repo.RepoContext(st, 50)
	for _, content := range []string{"", "  \n\t", "  Senior Go engineer.\nUse stdlib only. \n"} {
		testutil.WriteFile(t, st, ".spec/role.md", content)
		want := strings.TrimSpace(content)
		if got := repo.LoadRole(st.Root); got != want {
			t.Fatalf("role = %q, want %q", got, want)
		}
		ctx := repo.RepoContext(st, 50)
		if strings.Contains(ctx, "GLOBAL ROLE") {
			t.Fatal("global role leaked")
		}
		var out, errs bytes.Buffer
		if code := cli.ExitStatus(repo.CmdRole([]string{}, &out, &errs), &errs); code != 0 {
			t.Fatal(errs.String())
		}
		var status bytes.Buffer
		if err := cmdreport.CmdStatus(&status, &errs); err != nil {
			t.Fatal(err)
		}
		if want == "" {
			if ctx != baseline || out.Len() != 0 || !strings.Contains(errs.String(), "No role set") || strings.Contains(status.String(), "Role:") {
				t.Fatal("unset role changed context/output")
			}
		} else if !strings.Contains(ctx, "Development role (follow this persona and these conventions):\n"+want) || out.String() != want+"\n" || !strings.Contains(status.String(), "Role: .spec/role.md") {
			t.Fatal("role missing from context/output")
		}
	}
}

func TestRoleRefine(t *testing.T) {
	for _, current := range []string{"", " \n", "Use Go and small diffs."} {
		t.Run(current, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			if current != "" {
				testutil.WriteFile(t, st, ".spec/role.md", current)
			}
			testutil.FakeRefineAgent(t, st, "# Development role\n\nSenior Go engineer.\n\nUse stdlib only.\n")
			// Capture the actual prompt sent to the configured agent.
			testutil.WriteFile(t, st, "fakeagent.sh", "#!/bin/sh\ncat > prompt.txt\ncat agent-out.txt\n")
			var out, errs bytes.Buffer
			if code := cli.ExitStatus(repo.CmdRole([]string{"refine"}, &out, &errs), &errs); code != 0 {
				t.Fatal(errs.String())
			}
			want := "# Development role\n\nSenior Go engineer.\n\nUse stdlib only."
			if got := repo.LoadRole(st.Root); got != want {
				t.Fatal(got)
			}
			prompt, err := os.ReadFile(filepath.Join(st.Root, "prompt.txt"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(prompt), "Repository root:") || !strings.Contains(string(prompt), "Current role:\n"+strings.TrimSpace(current)) {
				t.Fatal(string(prompt))
			}
			// narration before the document is stripped
			testutil.FakeRefineAgent(t, st, "I'll explore the repository first.\n\n# Development role\n\nSenior Go engineer.\n\nUse stdlib only.\n")
			if err := repo.CmdRole([]string{"refine"}, &out, &errs); err != nil {
				t.Fatal(err)
			}
			if got := repo.LoadRole(st.Root); got != want {
				t.Fatalf("narration kept: %q", got)
			}
			// output without a heading is rejected and leaves the role alone
			testutil.FakeRefineAgent(t, st, "Just plain text, no heading.\n")
			if err := repo.CmdRole([]string{"refine"}, &out, &errs); err == nil {
				t.Fatal("heading-less output accepted")
			}
			if repo.LoadRole(st.Root) != want {
				t.Fatal("role lost on bad output")
			}
			testutil.FakeRefineAgent(t, st, " \n")
			if err := repo.CmdRole([]string{"refine"}, &out, &errs); err == nil {
				t.Fatal("empty output accepted")
			}
			if repo.LoadRole(st.Root) != want {
				t.Fatal("role lost on failure")
			}
			testutil.WriteFile(t, st, ".spec/config.yml", "agent_cmd: sh -c 'exit 1'\n")
			if err := repo.CmdRole([]string{"refine"}, &out, &errs); err == nil {
				t.Fatal("agent failure ignored")
			}
			if repo.LoadRole(st.Root) != want {
				t.Fatal("role lost on agent failure")
			}
		})
	}
}

func TestRoleRefineRequiresAgent(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".spec/config.yml", "agent: none\n")
	var out bytes.Buffer
	if err := repo.CmdRole([]string{"refine"}, &out, &out); err == nil || !strings.Contains(err.Error(), "requires an LLM agent") {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(st.Root, ".spec/role.md")); !os.IsNotExist(err) {
		t.Fatal("role created without agent")
	}
}

func TestRoleEdit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell editor")
	}
	st := testutil.SetupFiles(t)
	editor := filepath.Join(st.Root, "editor.sh")
	if err := os.WriteFile(editor, []byte("#!/bin/sh\ntest -f \"$1\" || exit 1\nprintf '\\nEdited' >> \"$1\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, st, ".spec/config.yml", "editor: "+editor+"\n")
	var out bytes.Buffer
	for _, want := range []string{"Edited", "Edited\nEdited"} {
		if err := repo.CmdRole([]string{"edit"}, &out, &out); err != nil {
			t.Fatal(err)
		}
		if got := repo.LoadRole(st.Root); got != want {
			t.Fatalf("got %q", got)
		}
	}
}

func TestRolePointer(t *testing.T) {
	st := testutil.SetupFiles(t)
	// spec init seeds AGENTS.md with the role bullet already
	seeded, err := os.ReadFile(filepath.Join(st.Root, "AGENTS.md"))
	if err != nil || !strings.Contains(string(seeded), ".spec/role.md") {
		t.Fatalf("agentsTemplate missing role docs: %v", err)
	}
	// a repo without AGENTS.md gets a minimal pointer file
	if err := os.Remove(filepath.Join(st.Root, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	repofixture.WritePersona(t, st, "dpa", "# DPA\n\nYou are a DPA dev.\n")
	var out, errs bytes.Buffer
	if err := repo.CmdPersona([]string{"use", "dpa"}, &out, &errs); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(st.Root, "AGENTS.md"))
	if err != nil || !strings.Contains(string(data), repo.TestAccessRolePointerMarker) {
		t.Fatalf("pointer not written: %v %q", err, data)
	}
	// idempotent across granting operations
	before := string(data)
	if err := repo.CmdRole([]string{"adopt"}, &out, &errs); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(st.Root, "AGENTS.md"))
	if err != nil || string(after) != before {
		t.Fatal("pointer duplicated or file rewritten")
	}
	if strings.Count(string(after), repo.TestAccessRolePointerMarker) != 1 {
		t.Fatal("marker duplicated")
	}
}
