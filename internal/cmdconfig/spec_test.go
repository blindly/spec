package cmdconfig

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmddoc"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestConfigKeysListing(t *testing.T) {
	st := testutil.SetupFiles(t)
	var out bytes.Buffer
	if err := CmdConfig(&out, io.Discard, []string{"keys"}); err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		key, _, _ := strings.Cut(line, " ")
		rows[key] = line
	}
	canonical, legacy := map[string]string{}, map[string]string{}
	for _, alias := range config.StructuredAgentAliases {
		canonical[alias.Legacy] = alias.Canonical
		legacy[alias.Canonical] = alias.Legacy
	}
	dump := config.LoadConfig(st.Root).String()
	for _, k := range config.ConfigKeys {
		row, ok := rows[k.Name]
		if !ok {
			t.Errorf("spec config keys output missing %q", k.Name)
			continue
		}
		if strings.HasPrefix(k.Name, "agents.") {
			want := "report path; write nested " + strings.ReplaceAll(k.Name, ".", " > ")
			if flat := legacy[k.Name]; flat != "" {
				want += " (legacy flat key: " + flat + ")"
			}
			if !strings.HasSuffix(row, want) {
				t.Errorf("config keys row %q should end with %q", row, want)
			}
		}
		reportKey := k.Name
		if path := canonical[k.Name]; path != "" {
			reportKey = path
		}
		if k.Set != nil && !strings.Contains("\n"+dump, "\n"+reportKey+":") {
			t.Errorf("spec config value dump missing %q", reportKey)
		}
	}
}

func TestConfigHelpDistinguishesReportPathsFromInput(t *testing.T) {
	for _, want := range []string{
		"reported under dotted paths, e.g. agents.base.harness",
		"Write nested YAML rather than a literal dotted key:\n    agents:\n      base:\n        harness: freehand",
		"legacy flat key agent: freehand is also accepted",
	} {
		if !strings.Contains(cmddoc.CommandDocByName["config"], want) {
			t.Errorf("config help missing %q", want)
		}
	}
}

func TestFreehandAdapterDocumentedInConfig(t *testing.T) {
	for name, text := range map[string]string{
		"global template": config.GlobalConfigTemplate,
		"repo template":   config.RepoConfigTemplate,
	} {
		if !strings.Contains(text, "freehand") {
			t.Fatalf("%s does not document freehand", name)
		}
	}
	found := false
	for _, k := range config.ConfigKeys {
		if k.Name == "agent" {
			found = strings.Contains(k.Doc, "freehand")
		}
	}
	if !found {
		t.Fatal("agent config key does not document freehand")
	}
}

func TestConfigParsing(t *testing.T) {
	st := testutil.SetupFiles(t)
	cfg := config.LoadConfig(st.Root)
	if cfg.Agent != "none" || cfg.AgentTimeout != 3600 {
		t.Fatalf("defaults: %+v", cfg)
	}
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"),
		[]byte("agent: none\nagent_timeout: 42\npre_apply_skills: [one, two]\npre_accept_skills: [three]\n"), 0o644)
	cfg = config.LoadConfig(st.Root)
	if cfg.Agent != "none" || cfg.AgentTimeout != 42 {
		t.Fatalf("parsed: %+v", cfg)
	}
	if len(cfg.PreApplySkills) != 2 || cfg.PreApplySkills[0] != "one" || cfg.PreApplySkills[1] != "two" {
		t.Fatalf("pre_apply_skills not parsed: %+v", cfg)
	}
	if len(cfg.PreAcceptSkills) != 1 || cfg.PreAcceptSkills[0] != "three" {
		t.Fatalf("pre_accept_skills not parsed: %+v", cfg)
	}
}

func TestGlobalConfigMerge(t *testing.T) {
	st := testutil.SetupFiles(t)
	// global config sets web_port + agent_cmd; repo overrides agent_cmd only
	gdir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "spec")
	if err := os.MkdirAll(gdir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(gdir, "config.yml"),
		[]byte("web_port: 9999\nagent_cmd: globalcmd {prompt}\n"), 0o644)
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"),
		[]byte("agent_cmd: repocmd {prompt}\n"), 0o644)
	cfg := config.LoadConfig(st.Root)
	if cfg.WebPort != 9999 {
		t.Fatalf("global web_port not applied: %+v", cfg)
	}
	if cfg.AgentCmd != "repocmd {prompt}" {
		t.Fatalf("repo should override global agent_cmd: %+v", cfg)
	}
}

func TestConfigInitRegenerate(t *testing.T) {
	st := testutil.SetupFiles(t)
	cfgPath := filepath.Join(st.Root, repo.ConfigDir, "config.yml")
	// config already exists (from spec init) — plain init must refuse
	if err := CmdConfig(io.Discard, io.Discard, []string{"init", "repo"}); err == nil {
		t.Fatal("expected refusal to overwrite existing config")
	}
	// --force regenerates; new file must document every supported key
	if err := CmdConfig(io.Discard, io.Discard, []string{"init", "repo", "--force"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(cfgPath)
	for _, key := range []string{"agent:", "agent_cmd:", "agent_timeout:",
		"web_host:", "web_port:", "statuses:", "verify:", "pre_apply_skills:", "pre_accept_skills:", "editor:"} {
		if !strings.Contains(string(data), key) {
			t.Fatalf("regenerated config missing key %q", key)
		}
	}
	// user edits survive until --force
	os.WriteFile(cfgPath, []byte("agent_timeout: 42\n"), 0o644)
	if err := CmdConfig(io.Discard, io.Discard, []string{"init", "repo"}); err == nil {
		t.Fatal("expected refusal without --force")
	}
	if cfg := config.LoadConfig(st.Root); cfg.AgentTimeout != 42 {
		t.Fatalf("config clobbered without --force: %+v", cfg)
	}
}

func TestConfigStringShowsAllKeys(t *testing.T) {
	testutil.SetupFiles(t)
	var buf bytes.Buffer
	if err := CmdConfig(&buf, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"verify:", "pre_apply_skills:", "pre_accept_skills:", "editor:"} {
		if !strings.Contains(buf.String(), key) {
			t.Fatalf("spec config output missing %q: %s", key, buf.String())
		}
	}
}

func TestInlineCommentStripping(t *testing.T) {
	st := testutil.SetupFiles(t)
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"),
		[]byte("agent: devin  # claude | gemini | amp\nweb_port: 8471 # web port\n"), 0o644)
	cfg := config.LoadConfig(st.Root)
	if cfg.Agent != "devin" || cfg.WebPort != 8471 {
		t.Fatalf("inline comments not stripped: %+v", cfg)
	}
	os.WriteFile(repo.FactsPath(st.Root), []byte("domain: exemplo.pt # prod domain\n"), 0o644)
	if got := repo.FactsMap(repo.LoadFacts(st.Root))["domain"]; got != "exemplo.pt" {
		t.Fatalf("fact inline comment: %q", got)
	}
}

func TestStructuredConfigSetWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := config.SetStructuredAgentConfigValue(path, "agents.implementation.model", "gpt-6.2-sol"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	want := "agents:\n  implementation:\n    model: gpt-6.2-sol\n"
	if string(got) != want {
		t.Fatalf("new block:\n%s", got)
	}

	original := `# head
agents:
  design:
    # keep me
    effort: medium # trailing
  implementation:
    timeout: 30
web_port: 8080
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := config.SetStructuredAgentConfigValue(path, "agents.design.effort", "high"); err != nil {
		t.Fatal(err)
	}
	if err := config.SetStructuredAgentConfigValue(path, "agents.implementation.model", "gpt-6.2-sol"); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path)
	text := string(got)
	for _, part := range []string{"# head", "# keep me", "effort: high # trailing", "timeout: 30", "model: gpt-6.2-sol", "web_port: 8080"} {
		if !strings.Contains(text, part) {
			t.Fatalf("missing %q:\n%s", part, text)
		}
	}
	if strings.Contains(text, "effort: medium") {
		t.Fatalf("old value remained:\n%s", text)
	}
	if err := config.SetStructuredAgentConfigValue(path, "agents.design.effort", "not valid"); err == nil {
		t.Fatal("whitespace value accepted")
	}
	if err := config.SetStructuredAgentConfigValue(path, "agents.design.cmd", "x"); err == nil {
		t.Fatal("unsupported field accepted")
	}
	if err := config.SetStructuredAgentConfigValue(path, "agents.design.effort", "null"); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path)
	if !strings.Contains(string(got), "effort: null") {
		t.Fatalf("null reset not written:\n%s", got)
	}
	malformed := "agents:\n  audit:\n    model: bad\n"
	if err := os.WriteFile(path, []byte(malformed), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := config.SetStructuredAgentConfigValue(path, "agents.design.model", "gpt"); err == nil {
		t.Fatal("malformed structured config accepted")
	}
	got, _ = os.ReadFile(path)
	if string(got) != malformed {
		t.Fatalf("malformed file modified:\n%s", got)
	}
}

func TestCmdConfigSetTargets(t *testing.T) {
	st := repofixture.Setup(t)
	var out bytes.Buffer
	if err := CmdConfig(&out, io.Discard, []string{"set", "agents.design.model", "gpt-6.1-terra"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"))
	if !strings.Contains(string(data), "model: gpt-6.1-terra") {
		t.Fatalf("repo target not written:\n%s", data)
	}
	if err := CmdConfig(&out, io.Discard, []string{"set", "agents.base.effort", "low", "global"}); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(config.GlobalConfigPath())
	if !strings.Contains(string(data), "effort: low") {
		t.Fatalf("global target not written:\n%s", data)
	}
}
