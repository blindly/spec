package repo_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestGlobalSecretRepositoryOptInAndRotation(t *testing.T) {
	a := repofixture.Setup(t)
	b := spec.Store{Root: t.TempDir()}
	testutil.GitInit(t, b)
	testutil.WriteFile(t, b, ".gitignore", "/.spec/secrets.yml\n")
	if err := os.Mkdir(filepath.Join(b.Root, repo.ConfigDir), 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(root string, args ...string) (string, error) {
		t.Helper()
		if err := os.Chdir(root); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		err := repo.CmdFact(&out, io.Discard, args)
		return out.String(), err
	}
	command := func(root string, args ...string) string {
		t.Helper()
		out, err := run(root, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	const initial = "initial credential # private"
	const rotated = "rotated credential # private"
	const local = "repository credential # private"
	const reference = "{secret:shared_key}"
	const plainReference = "{fact:shared_key}"

	for _, st := range []spec.Store{a, b} {
		if _, err := st.Create("feature", "Uses shared key", "# Uses shared key\n\n"+reference, nil); err != nil {
			t.Fatal(err)
		}
	}
	// User-level commands work from outside a repository.
	outside := t.TempDir()
	if out := command(outside, "set", "--secret", "--global", "shared_key", initial); strings.Contains(out, initial) {
		t.Fatal("set printed the secret")
	}
	path, err := repo.TestAccessGlobalSecretsPath()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("global store permissions = %o", info.Mode().Perm())
	}

	assertLookup := func(st spec.Store, want string) {
		t.Helper()
		got, getErr := run(st.Root, "get", "shared_key")
		env, envErr := repo.TestAccessAgentEnvironment(st.Root, []string{"FEAT061_SHARED=shared_key"})
		var audit bytes.Buffer
		failures := repo.CheckFacts(st, &audit)
		if want == "" {
			if got != "" || getErr == nil || envErr == nil || len(env) != 0 || failures != 1 ||
				!strings.Contains(audit.String(), "undefined secret fact reference") {
				t.Fatalf("unlinked lookup in %s: get err=%v, env err=%v, check=%s", st.Root, getErr, envErr, &audit)
			}
			if list := command(st.Root, "list"); strings.Contains(list, "shared_key") {
				t.Fatal("unlinked key appeared in repository listing")
			}
			return
		}
		if getErr != nil || got != want+"\n" || envErr != nil ||
			!slices.Contains(env, "FEAT061_SHARED="+want) || failures != 0 {
			t.Fatalf("linked lookup in %s: get err=%v, env err=%v, check=%s", st.Root, getErr, envErr, &audit)
		}
	}

	assertLookup(a, "")
	assertLookup(b, "")
	if out := command(outside, "list", "--global"); !strings.Contains(out, "<secret> (global)") ||
		!strings.Contains(out, "shared_key") || strings.Contains(out, initial) {
		t.Fatal("global list did not mask and label the key")
	}
	command(a.Root, "link", "shared_key")
	assertLookup(a, initial)
	assertLookup(b, "")
	command(b.Root, "link", "shared_key")
	assertLookup(b, initial)

	links := map[string][]byte{}
	for _, st := range []spec.Store{a, b} {
		data, err := os.ReadFile(repo.SecretLinksPath(st.Root))
		if err != nil || string(data) != "shared_key: null\n" {
			t.Fatalf("link file must contain only the key: %v", err)
		}
		links[st.Root] = data
	}

	command(outside, "set", "--global", "--secret", "shared_key", rotated)
	for _, st := range []spec.Store{a, b} {
		assertLookup(st, rotated)
		data, err := os.ReadFile(repo.SecretLinksPath(st.Root))
		if err != nil || !bytes.Equal(data, links[st.Root]) {
			t.Fatal("rotation changed repository links")
		}
	}
	out, err := run(a.Root, "set", "--secret", "shared_key", local)
	if err == nil || !strings.Contains(err.Error(), "shared_key") ||
		strings.Contains(err.Error()+out, local) || strings.Contains(err.Error()+out, rotated) {
		t.Fatal("local creation should report the linked key and withhold values")
	}
	if _, err := os.Stat(repo.SecretsPath(a.Root)); !os.IsNotExist(err) {
		t.Fatal("rejected local creation changed the local store")
	}
	data, err := os.ReadFile(repo.SecretLinksPath(a.Root))
	if err != nil || !bytes.Equal(data, links[a.Root]) {
		t.Fatal("rejected local creation changed repository links")
	}
	assertLookup(a, rotated)

	command(a.Root, "set", "--secret", "local_key", local)
	list := command(a.Root, "list")
	if !strings.Contains(list, "shared_key") || !strings.Contains(list, "<secret> (linked global)") ||
		!strings.Contains(list, "local_key") || !strings.Contains(list, "<secret> (repository-local)") ||
		strings.Contains(list, local) || strings.Contains(list, rotated) {
		t.Fatal("repository list did not mask and label both key sources")
	}
	testutil.WriteFile(t, a, ".spec/facts.yml", "shared_key: public-shadow\n")
	created, err := a.Create("feature", "Placeholder safety", reference+" "+plainReference, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(created.Path)
	if err != nil || !bytes.Contains(body, []byte(reference+" "+plainReference)) {
		t.Fatal("generated spec expanded a secret reference")
	}
	prompt := repo.RepoContext(a, 50)
	if !strings.Contains(prompt, "- shared_key\n") || !strings.Contains(prompt, "- local_key\n") {
		t.Fatal("prompt omitted secret key names")
	}
	for _, value := range []string{initial, rotated, local, "public-shadow"} {
		if bytes.Contains(body, []byte(value)) || strings.Contains(prompt, value) {
			t.Fatal("generated content exposed a secret or shadowed fact")
		}
	}

	command(b.Root, "unlink", "shared_key")
	assertLookup(b, "")
	command(b.Root, "set", "--secret", "shared_key", local)
	before, err := os.ReadFile(repo.SecretsPath(b.Root))
	if err != nil {
		t.Fatal(err)
	}
	beforeLinks, err := os.ReadFile(repo.SecretLinksPath(b.Root))
	if err != nil {
		t.Fatal(err)
	}
	out, err = run(b.Root, "link", "shared_key")
	if err == nil || !strings.Contains(err.Error(), "shared_key") ||
		strings.Contains(err.Error()+out, local) || strings.Contains(err.Error()+out, rotated) {
		t.Fatal("link should report the conflicting local key and withhold values")
	}
	after, err := os.ReadFile(repo.SecretsPath(b.Root))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("rejected link changed the local store")
	}
	afterLinks, err := os.ReadFile(repo.SecretLinksPath(b.Root))
	if err != nil || !bytes.Equal(beforeLinks, afterLinks) {
		t.Fatal("rejected link changed repository links")
	}
	assertLookup(b, local)
	if got := command(a.Root, "get", "shared_key"); got != rotated+"\n" {
		t.Fatal("rejected link changed the global value")
	}

	if runtime.GOOS != "windows" {
		testutil.WriteFile(t, a, "probe.sh", "printf '%s\\n' \"$FEAT061_SHARED\"\ncat\n")
		testutil.WriteFile(t, a, ".spec/config.yml", "agent_cmd: sh probe.sh\nagent_env: [FEAT061_SHARED=shared_key]\n")
		cfg := config.LoadConfig(a.Root)
		ag, err := agent.Resolve(cfg)
		if err != nil {
			t.Fatal(err)
		}
		probe, err := ag.Run(prompt, a.Root, cfg.AgentTimeout)
		if err != nil || probe != rotated+"\n"+prompt {
			t.Fatalf("subprocess did not receive the credential separately from its prompt: %v", err)
		}
	}
}
