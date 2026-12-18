package testutil

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/skills"
	"github.com/blindly/spec/internal/spec"
)

func ReadConfig(t *testing.T, st spec.Store) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func ShellQuoteForTest(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

func WriteAgentConfigs(t *testing.T, st spec.Store, repo, global string) {
	t.Helper()
	WriteFile(t, st, ".spec/config.yml", repo)
	if err := os.MkdirAll(filepath.Dir(config.GlobalConfigPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.GlobalConfigPath(), []byte(global), 0o644); err != nil {
		t.Fatal(err)
	}
}

func SetTerminal(t *testing.T, tty bool) {
	t.Helper()
	old := cli.StdinIsTerminal
	cli.StdinIsTerminal = func() bool { return tty }
	t.Cleanup(func() { cli.StdinIsTerminal = old })
}

// EditSpecBody preserves frontmatter and appends a line, so a commit changes
// the spec's content (unlike a covers-only edit).
func EditSpecBody(t *testing.T, st spec.Store, s spec.Spec) {
	t.Helper()
	raw, err := os.ReadFile(s.Path)
	if err != nil {
		t.Fatal(err)
	}
	WriteFile(t, st, repo.RelPath(st, s.Path), string(raw)+"\nedited\n")
}

func WriteImportedSource(t *testing.T, st spec.Store, name, content string) string {
	t.Helper()
	p := filepath.Join(st.Root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func WebGet(t *testing.T, u string) string {
	t.Helper()
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return string(b)
}

func DecodeJSON(t *testing.T, raw []byte, dst any) {
	t.Helper()
	if err := json.Unmarshal(raw, dst); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, raw)
	}
}

func ReadTextFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func FakeSpecWithoutHookCommand(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	fake := "#!/bin/sh\necho 'spec: unknown command \"hook\"' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "spec"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// MaterializeInstall replaces a linked install at dst with a real copy of
// its contents, so a test can diverge it from the source.
func MaterializeInstall(t *testing.T, dst string) {
	t.Helper()
	real, err := filepath.EvalSymlinks(dst)
	if err != nil {
		t.Fatalf("%s is not a link: %v", dst, err)
	}
	files, err := skills.Files(real)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dst); err != nil {
		t.Fatal(err)
	}
	if err := skills.WriteFiles(dst, files); err != nil {
		t.Fatal(err)
	}
}

func SimpleSkill(name, body string) map[string]string {
	return map[string]string{"SKILL.md": "---\nname: " + name + "\ndescription: test\n---\n\n" + body}
}

func WriteGlobalConfig(t *testing.T, contents string) {
	t.Helper()
	path := config.GlobalConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func ReadSkillTestFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func DiffSpecDoc(id, typ, status, covers string) string {
	return "---\nid: " + id + "\ntype: " + typ + "\nstatus: " + status + "\ncovers: [" + covers + "]\n---\n# A spec\n"
}

// QuietPATH points PATH at an empty dir plus system bins (for sh — fake
// agents run via agent_cmd) so agent detection finds nothing
// machine-dependent.
func QuietPATH(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/bin:/usr/bin")
	return bin
}

func WriteCI(t *testing.T, dir, body string) {
	t.Helper()
	wf := filepath.Join(dir, ".github", "workflows")
	if err := os.MkdirAll(wf, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wf, "ci.yml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func PostForm(t *testing.T, url string, form url.Values) *http.Response {
	t.Helper()
	// don't follow redirects — we assert on them
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.PostForm(url, form)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}
