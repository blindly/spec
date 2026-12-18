package repo_test

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/cmdconfig"
	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestCheckScopes(t *testing.T) {
	st := repofixture.Setup(t)
	home, _ := os.UserHomeDir()
	installed := home + "/.claude/skills/spec/SKILL.md"
	data, err := os.ReadFile(installed)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(installed, append(data, '\n', 's', 't', 'a', 'l', 'e'), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := cmdcheck.CmdCheckArgs(&out, io.Discard, []string{"--repo"}); err != nil {
		t.Fatalf("repo scope should ignore stale global skill: %v\n%s", err, &out)
	}
	out.Reset()
	if err := cmdcheck.CmdCheckArgs(&out, io.Discard, []string{"--global"}); err == nil || !strings.Contains(out.String(), "stale") {
		t.Fatalf("global scope missed stale skill: %v\n%s", err, &out)
	}
	out.Reset()
	if err := cmdcheck.CmdCheckArgs(&out, io.Discard, []string{"--repo", "--global"}); err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("conflicting scopes accepted: %v", err)
	}
	_ = st
}

func TestCheckScopesWithMissingSkillSources(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.WriteFile(t, st, ".spec/config.yml", "skills: [missing-repo]\n")
	testutil.WriteGlobalConfig(t, "skills: [missing-global]\n")

	for _, tc := range []struct {
		name         string
		args         []string
		repo, global bool
	}{
		{name: "repo", args: []string{"--repo"}, repo: true},
		{name: "global", args: []string{"--global"}, global: true},
		{name: "all", repo: true, global: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := cmdcheck.CmdCheckArgs(&out, io.Discard, tc.args); err == nil {
				t.Fatalf("check passed with missing in-scope sources:\n%s", &out)
			}
			if got := strings.Contains(out.String(), "skill missing-repo in skills: has no resolvable source"); got != tc.repo {
				t.Errorf("repo source failure = %t, want %t:\n%s", got, tc.repo, &out)
			}
			if got := strings.Contains(out.String(), "skill missing-global in skills: has no resolvable source"); got != tc.global {
				t.Errorf("global source failure = %t, want %t:\n%s", got, tc.global, &out)
			}
		})
	}
}

func TestSecretFactCommands(t *testing.T) {
	st := repofixture.Setup(t)
	run := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := repo.CmdFact(&out, io.Discard, args); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	testutil.WriteFile(t, st, repo.TestAccessSecretsFile, "# keep this comment\nother: unchanged\n")
	run("set", "k", "old-public-value")
	value := "  credential # with punctuation and a newline\n"
	if got := run("set", "--secret", "k", value); !strings.Contains(got, "<secret>") || strings.Contains(got, value) {
		t.Fatal(got)
	}
	info, err := os.Stat(repo.SecretsPath(st.Root))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("permission = %o", info.Mode().Perm())
	}
	if got := run("get", "k"); got != value+"\n" {
		t.Fatalf("get returned %q", got)
	}
	data, err := os.ReadFile(repo.FactsPath(st.Root))
	if err != nil || strings.Contains(string(data), "k:") {
		t.Fatalf("promoted key remained public: %q, %v", data, err)
	}
	run("set", "k", "updated-credential")
	if got := run("get", "k"); got != "updated-credential\n" {
		t.Fatal(got)
	}
	testutil.WriteFile(t, st, ".spec/facts.yml", "k: shadowed-value\ndomain: example.test\n")
	if got := run("list"); strings.Count(got, "<secret>") != 2 ||
		strings.Contains(got, "updated-credential") || strings.Contains(got, "shadowed-value") ||
		!strings.Contains(got, "example.test") {
		t.Fatal(got)
	}
	run("unset", "k")
	if err := repo.CmdFact(io.Discard, io.Discard, []string{"get", "k"}); err == nil {
		t.Fatal("unset left a definition")
	}
	data, err = os.ReadFile(repo.SecretsPath(st.Root))
	if err != nil || string(data) != "# keep this comment\nother: unchanged\n" {
		t.Fatalf("secrets file = %q, %v", data, err)
	}
}

func TestCheckSecretsGitignore(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.GitInit(t, st)
	if err := repo.CmdFact(io.Discard, io.Discard, []string{"set", "--secret", "k", "credential"}); err != nil {
		t.Fatal(err)
	}
	check := func(wantFailure bool) {
		t.Helper()
		var out bytes.Buffer
		err := cmdcheck.CmdCheck(&out, io.Discard)
		if (err != nil) != wantFailure || strings.Contains(out.String(), "must be untracked and ignored") != wantFailure {
			t.Fatalf("check: %v\n%s", err, out.String())
		}
	}
	check(false)
	testutil.WriteFile(t, st, ".gitignore", "/.spec/secrets.yml/\n")
	check(true)
	if err := cmdconfig.CmdInit(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	check(false)
	if out, err := exec.Command("git", "add", "-f", "--", repo.TestAccessSecretsFile).CombinedOutput(); err != nil {
		t.Fatalf("force add: %v\n%s", err, out)
	}
	check(true)
	if err := os.Remove(repo.SecretsPath(st.Root)); err != nil {
		t.Fatal(err)
	}
	check(true)
}

func TestSecretReferencesAndPrompt(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.GitInit(t, st)
	testutil.WriteFile(t, st, repo.TestAccessSecretsFile, "credential: local-credential-value\n")
	testutil.WriteFile(t, st, ".spec/facts.yml", "domain: example.test\ncredential: shadowed-value\n")
	spec, err := st.Create("feature", "secret reference", "# Feature\n\n{secret:credential} {fact:domain}\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(spec.Body, "{secret:credential} example.test") {
		t.Fatal(spec.Body)
	}
	var out bytes.Buffer
	if err := cmdcheck.CmdCheck(&out, io.Discard); err != nil || !strings.Contains(out.String(), "defined in both tiers") {
		t.Fatalf("check: %v\n%s", err, out.String())
	}
	if strings.Contains(out.String(), "secret fact \"credential\" is never referenced") {
		t.Fatal(out.String())
	}
	prompt := repo.RepoContext(st, 50)
	for _, want := range []string{"Secret facts (values withheld", "spec fact get <key>", "- credential\n", "- domain: example.test"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q", want)
		}
	}
	for _, leaked := range []string{"local-credential-value", "shadowed-value"} {
		if strings.Contains(prompt, leaked) {
			t.Fatal("prompt exposed a secret or shadowed value")
		}
	}
	bad, err := st.Create("feature", "bad references", "# Feature\n\n{fact:credential} {secret:missing} {secret:domain}\n", nil)
	if err != nil || !strings.Contains(bad.Body, "{fact:credential}") {
		t.Fatalf("bad reference was expanded: %q, %v", bad.Body, err)
	}
	out.Reset()
	if err := cmdcheck.CmdCheck(&out, io.Discard); err == nil ||
		!strings.Contains(out.String(), "use {secret:credential}") ||
		!strings.Contains(out.String(), "undefined secret fact reference FEAT-002: {secret:missing}") ||
		!strings.Contains(out.String(), "undefined secret fact reference FEAT-002: {secret:domain}") {
		t.Fatalf("check: %v\n%s", err, out.String())
	}
}

func TestCheckSecretLiteralWarnings(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.GitInit(t, st)
	token := "ghp_" + strings.Repeat("A", 36)
	accessKey := "AKIA" + strings.Repeat("B", 16)
	apiKey := "sk-" + strings.Repeat("c", 20)
	entropy := "mN7rF2bK1Jq8xU0zWYvA6DTs"
	custom := "custom credential phrase"
	testutil.WriteFile(t, st, repo.TestAccessSecretsFile, token+": "+custom+"\n")
	testutil.WriteFile(t, st, ".spec/facts.yml", "token: "+token+"\nrandom: "+entropy+"\n")
	for _, body := range []string{accessKey, custom, "{secret:" + token + "}"} {
		if _, err := st.Create("feature", body[:4], "# Feature\n\n"+body+"\n", nil); err != nil {
			t.Fatal(err)
		}
	}
	testutil.WriteFile(t, st, ".spec/skills/demo/SKILL.md", "token "+apiKey)
	testutil.WriteFile(t, st, ".spec/skills/demo/script.sh", custom)
	testutil.WriteFile(t, st, ".spec/skills/demo/example.md", "{secret:"+token+"}")
	if err := cmdskill.CmdSkill(io.Discard, io.Discard, []string{"sync"}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := cmdcheck.CmdCheck(&out, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`fact "token" contains`, `fact "random" contains`,
		"FEAT-001 contains", "FEAT-002 contains", "SKILL.md contains", "script.sh contains"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q from check:\n%s", want, out.String())
		}
	}
	for _, unexpected := range []string{"FEAT-003 contains", "example.md contains", accessKey, apiKey, entropy, custom} {
		if strings.Contains(out.String(), unexpected) {
			t.Fatalf("check emitted %q", unexpected)
		}
	}
}

func TestAgentEnvironmentGrants(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := repofixture.Setup(t)
	t.Setenv("FEAT027_ALLOWED", "from-parent")
	t.Setenv("FEAT027_HIDDEN", "hidden-from-agent")
	t.Setenv("FEAT027_INJECTED", "parent-value")
	testutil.WriteFile(t, st, repo.TestAccessSecretsFile, "k: from-secret-file\n")
	testutil.WriteFile(t, st, ".spec/facts.yml", "plain: public-only\n")
	testutil.WriteFile(t, st, "probe.sh", "echo started > started\nenv\n")
	run := func(contents string) (string, error) {
		t.Helper()
		testutil.WriteFile(t, st, ".spec/config.yml", "agent_cmd: sh probe.sh\n"+contents)
		ag, err := agent.Resolve(config.LoadConfig(st.Root))
		if err != nil {
			t.Fatal(err)
		}
		return ag.Run("prompt", st.Root, 5)
	}
	output, err := run("agent_env: [FEAT027_ALLOWED, FEAT027_INJECTED=k, FEAT027_MISSING]\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"FEAT027_ALLOWED=from-parent\n", "FEAT027_INJECTED=from-secret-file\n", "PATH="} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q from subprocess environment", want)
		}
	}
	for _, unexpected := range []string{"FEAT027_HIDDEN=", "FEAT027_MISSING=", "parent-value"} {
		if strings.Contains(output, unexpected) {
			t.Fatalf("subprocess received unexpected %q", unexpected)
		}
	}
	for _, config := range []string{"", "agent_env: []\n"} {
		output, err := run(config)
		if err != nil || !strings.Contains(output, "FEAT027_HIDDEN=hidden-from-agent\n") ||
			!strings.Contains(output, "FEAT027_INJECTED=parent-value\n") {
			t.Fatalf("subprocess did not inherit environment: %v", err)
		}
	}
	if err := os.Remove("started"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"missing", "plain"} {
		if _, err := run("agent_env: [FEAT027_INJECTED=" + key + "]\n"); err == nil ||
			!strings.Contains(err.Error(), "undefined secret fact") || !strings.Contains(err.Error(), key) {
			t.Fatalf("unexpected grant error: %v", err)
		}
		if _, err := os.Stat("started"); !os.IsNotExist(err) {
			t.Fatalf("agent started despite an invalid grant: %v", err)
		}
	}
}

func TestDiscoverSecretCandidates(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := repofixture.Setup(t)
	token := "sk-" + strings.Repeat("e", 24)
	testutil.WriteFile(t, st, ".spec/config.yml", "agent_cmd: sh discover.sh\n")
	testutil.WriteFile(t, st, "discover.sh", "printf '%s\\n' 'token: "+token+" — manifest' 'domain: example.test — manifest'\n")
	if _, err := st.Create("feature", "secret proposal", "# Feature\n\n{secret:token}\n", nil); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := repo.TestAccessDiscoverFacts(st, strings.NewReader("n\n"), &out, io.Discard, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "token: <secret> — manifest") || strings.Contains(out.String(), token) {
		t.Fatal("secret proposal was missing or displayed its value")
	}
	if _, err := os.Stat(repo.SecretsPath(st.Root)); !os.IsNotExist(err) {
		t.Fatal("declining wrote secrets.yml")
	}
	if err := repo.CmdFact(&out, io.Discard, []string{"discover", "--yes"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(repo.SecretsPath(st.Root))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("secrets.yml was not written with mode 0600: %v %v", info, err)
	}
	if repo.FactsMap(repo.LoadSecretFacts(st.Root))["token"] != token {
		t.Fatal("discovered token missing from secrets.yml")
	}
	plain := repo.FactsMap(repo.ReadFacts(repo.FactsPath(st.Root)))
	if _, ok := plain["token"]; ok || plain["domain"] != "example.test" {
		t.Fatalf("incorrect public entries: %v", plain)
	}
}
