package config

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func listConfigFiles(t *testing.T) (root string, write func(repo, global string)) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root = t.TempDir()
	return root, func(repo, global string) {
		t.Helper()
		for path, text := range map[string]string{RepoConfigPath(root): repo, GlobalConfigPath(): global} {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestScalarConfigListFormsAndMerge(t *testing.T) {
	root, write := listConfigFiles(t)
	for _, tc := range []struct {
		key string
		get func(Config) []string
	}{
		{"statuses", func(c Config) []string { return c.Statuses }},
		{"done_statuses", func(c Config) []string { return c.DoneStatuses }},
		{"idea_statuses", func(c Config) []string { return c.IdeaStatuses }},
		{"build", func(c Config) []string { return c.Build }},
		{"clean", func(c Config) []string { return c.Clean }},
		{"deploy", func(c Config) []string { return c.Deploy }},
		{"audit", func(c Config) []string { return c.Audit }},
		{"probes", func(c Config) []string { return c.Probes }},
		{"pre_commit", func(c Config) []string { return c.PreCommit }},
		{"pre_apply_skills", func(c Config) []string { return c.PreApplySkills }},
		{"pre_accept_skills", func(c Config) []string { return c.PreAcceptSkills }},
		{"skill_agents", func(c Config) []string { return c.SkillAgents }},
		{"skill_targets", func(c Config) []string { return c.SkillTargets }},
		{"skills", func(c Config) []string { return c.Skills }},
		{"lint_ignore", func(c Config) []string { return c.LintIgnore }},
		{"repo_aliases", func(c Config) []string { return c.RepoAliases }},
		{"skill_global_targets", func(c Config) []string { return parseList(c.AgentFiles[1].Raw["skill_global_targets"]) }},
	} {
		t.Run(tc.key, func(t *testing.T) {
			key := tc.key
			global, repo := []string{"first", "shared"}, []string{"shared", "last"}
			if key == "repo_aliases" {
				global, repo = []string{"one=/a", "shared=/global"}, []string{"shared=/repo", "last=/b"}
			}
			for _, block := range []bool{false, true} {
				list := func(items []string) string {
					if block {
						return key + ": # block\n  - " + strings.Join(items, "\n\n  # another entry\n  - ") + "\n"
					}
					return key + ": [" + strings.Join(items, ", ") + "] # flow\n"
				}
				for _, override := range []bool{false, true} {
					repoText, want := "", global
					if override {
						repoText = list(repo)
						switch {
						case UnionConfigKey(key):
							want = UnionStrings(global, repo)
						case key != "skill_global_targets":
							want = repo
						}
					}
					write(repoText, list(global))
					cfg := LoadConfig(root)
					if err := cfg.ConfigError(); err != nil {
						t.Fatal(err)
					}
					if got := tc.get(cfg); !reflect.DeepEqual(got, want) || cfg.ProbesErr != nil {
						t.Fatalf("block=%t override=%t: got %q, want %q (probe error: %v)", block, override, got, want, cfg.ProbesErr)
					}
				}
			}
			for _, value := range []string{"[]", "# bare", "null", "~"} {
				write(key+": "+value+"\n\n# no items\n", key+": [first]\n")
				cfg := LoadConfig(root)
				if err := cfg.ConfigError(); err != nil {
					t.Fatal(err)
				}
				want := tc.get(DefaultConfig())
				if UnionConfigKey(key) || key == "skill_global_targets" {
					want = []string{"first"}
				}
				if got := tc.get(cfg); !reflect.DeepEqual(got, want) {
					t.Errorf("%q produced %q, want %q", value, got, want)
				}
				if (cfg.ProbesErr != nil) != (key == "probes" && value != "[]") {
					t.Errorf("%q unexpected probe error state: %v", value, cfg.ProbesErr)
				}
			}
		})
	}
}

func TestAgentEnvListFormsAndSources(t *testing.T) {
	root, write := listConfigFiles(t)
	for _, class := range []AgentClass{BaseAgent, DesignAgent, ImplementationAgent, ReviewAgent} {
		group := StructuredClassName(class)
		for _, structured := range []bool{false, true} {
			name := fmt.Sprintf("%s/structured=%t", group, structured)
			t.Run(name, func(t *testing.T) {
				flat := "agent_env"
				if class != BaseAgent {
					flat = string(class) + "_agent_env"
				}
				key, prefix, indent, line := flat, flat+":", "", 1
				if structured {
					key, prefix, indent, line = "agents."+group+".env", "agents:\n  "+group+":\n    env:", "    ", 3
				}
				for _, block := range []bool{false, true} {
					list := func(name string) string {
						if block {
							return prefix + " # list\n" + indent + "  - " + name + "\n" + indent + "  - 'TOKEN=private_fact' # grant\n"
						}
						return prefix + " [" + name + ", TOKEN=private_fact]\n"
					}
					for _, override := range []bool{false, true} {
						repoText, path, grant := "", GlobalConfigPath(), "GLOBAL"
						if override {
							repoText, path, grant = list("REPO"), RepoConfigPath(root), "REPO"
						}
						write(repoText, list("GLOBAL"))
						s, err := LoadConfig(root).AgentSettings(class)
						if err != nil || !s.Minimal || !reflect.DeepEqual(s.Grants, []string{grant, "TOKEN=private_fact"}) {
							t.Fatalf("block=%t override=%t: %#v, %v", block, override, s, err)
						}
						file := path
						if structured {
							file += ":3"
						}
						if got := s.Environment; got.Line != line || got.Source() != file+" ("+key+")" {
							t.Fatalf("unexpected grant source: %#v", got)
						}
					}
				}
				for _, v := range []string{"[]", "null", "~", "# bare"} {
					write(prefix+" "+v+"\n", prefix+" [GLOBAL]\n")
					s, err := LoadConfig(root).AgentSettings(class)
					if v == "# bare" && !structured && class != BaseAgent {
						if err == nil {
							t.Error("legacy flat class env bare key must still be invalid")
						}
						continue
					}
					wantNull := v == "null" || v == "~" || (v == "# bare" && structured)
					if err != nil || len(s.Grants) != 0 || s.Minimal != (class != BaseAgent) || s.Environment.IsNull() != wantNull {
						t.Errorf("%q: %#v, %v", v, s, err)
					}
				}
			})
		}
	}
}

func TestScalarListQuotingAndComments(t *testing.T) {
	root, write := listConfigFiles(t)
	flow := `audit: [echo https://example.invalid/#part, sh -c 'echo "# demo, ok"', 'echo "task: done, it''s #1"', "printf 'tag: # demo\n'", '  echo [a]  '] # note`
	block := `audit: # start
  - echo https://example.invalid/#part # inline comment
  - sh -c 'echo "# demo, ok"'

  # comment line
  - 'echo "task: done, it''s #1"' # note
  - "printf 'tag: # demo\n'"
  - '  echo [a]  '
build: [check]`
	want := []string{"echo https://example.invalid/#part", `sh -c 'echo "# demo, ok"'`, `echo "task: done, it's #1"`, `printf 'tag: # demo\n'`, "  echo [a]  "}
	for _, text := range []string{flow, block} {
		write(text, "")
		cfg := LoadConfig(root)
		if err := cfg.ConfigError(); err != nil || !reflect.DeepEqual(cfg.Audit, want) {
			t.Fatalf("got %q (%v), want %q", cfg.Audit, err, want)
		}
	}
}

func TestMalformedConfigListsHaveNoPartialValues(t *testing.T) {
	const secret = "secret-value-not-for-diagnostics"
	root, write := listConfigFiles(t)
	for _, tc := range []struct {
		name, text, key string
		line            int
	}{
		{"empty item", "audit:\n  - true\n  - # " + secret, "audit", 3},
		{"empty quoted item", `audit: [true, '']`, "audit", 1},
		{"nested list", "audit:\n  - [" + secret + "]", "audit", 2},
		{"nested block list", "audit:\n  - - " + secret, "audit", 2},
		{"flow mapping", "skills: [true, two words: " + secret + "]", "skills", 1},
		{"flow object", "audit: [true, {command: " + secret + "}]", "audit", 1},
		{"block object", "audit:\n  - command: " + secret + "\n    paths: [src/**]", "audit", 2},
		{"unquoted mapping", "audit:\n  - echo " + secret + ": arg", "audit", 2},
		{"mapping after item", "audit:\n  - true\n    command: " + secret, "audit", 3},
		{"plain non-list", "audit: " + secret, "audit", 1},
		{"unclosed flow", "audit: [" + secret, "audit", 1},
		{"extra delimiter", "audit: [" + secret + "]]", "audit", 1},
		{"flow quote", "audit: [true, '" + secret + "]", "audit", 1},
		{"block quote", "audit:\n  - true\n  - echo \"" + secret, "audit", 3},
		{"trailing text", "audit:\n  - 'true' " + secret, "audit", 2},
		{"quoted invalid argv", "audit:\n  - true\n  - \"echo '" + secret + "\"", "audit", 3},
		{"tabbed key", "\taudit:\n  - " + secret, "audit", 1},
		{"tabs", "audit:\n\t- " + secret, "audit", 2},
		{"dedented", "audit:\n  - true\n- " + secret, "audit", 3},
		{"misaligned", "audit:\n  - true\n   - " + secret, "audit", 3},
		{"no dash", "audit:\n  " + secret, "audit", 2},
		{"inline and block", "audit: []\n  - " + secret, "audit", 2},
		{"flat env", "agent_env:\n  - PATH\n  - TOKEN='" + secret, "agent_env", 3},
		{"structured env", "agents:\n  design:\n    env:\n      - PATH\n    - " + secret, "agents.design.env", 5},
		{"structured env malformed flow", "agents:\n  review:\n    env: [{" + secret + ": token}]", "agents.review.env", 3},
		{"skill global targets", "skill_global_targets:\n  - &" + secret, "skill_global_targets", 2},
		{"probe", "probes:\n  - true\n  - command: " + secret, "probes", 3},
		{"verify scalar", "verify:\n  - true\n  - echo '" + secret, "verify", 3},
		{"verify paths", "verify:\n  - command: echo " + secret + "\n    paths:\n      - /" + secret, "verify", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, global := range []bool{false, true} {
				path := RepoConfigPath(root)
				if global {
					write("", tc.text+"\n")
					path = GlobalConfigPath()
				} else {
					write(tc.text+"\n", "")
				}
				cfg := LoadConfig(root)
				report, err := cfg.Report()
				want := fmt.Sprintf("%s:%d: %s:", path, tc.line, tc.key)
				if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), secret) || report != "" {
					t.Fatalf("want redacted diagnostic with %q; report=%q, error=%v", want, report, err)
				}
				if len(cfg.Audit)+len(cfg.AgentEnv)+len(cfg.Probes)+len(cfg.Verify) != 0 {
					t.Fatal("malformed list was partially applied")
				}
			}
		})
	}
}

func TestConfigWritersHandleExistingBlockLists(t *testing.T) {
	root, write := listConfigFiles(t)
	write("skills:\n  - old\n\n  # keep this comment\n  - retained\naudit:\n  - true\n", "")
	path := RepoConfigPath(root)
	if _, _, err := ApplyConfigValues(path, []ConfigValue{{"skills", "[new]"}}, false, ""); err != nil {
		t.Fatal(err)
	}
	if got := LoadConfig(root).Skills; !reflect.DeepEqual(got, []string{"old", "retained", "new"}) {
		t.Fatalf("preset lost values: %v", got)
	}
	write("skills:\n  - old\n\n  # keep this comment\n  - removed\naudit:\n  - true\n", "")
	if err := SetConfigKeyIn(path, "skills", "[updated]"); err != nil {
		t.Fatal(err)
	}
	cfg := LoadConfig(root)
	if err := cfg.ConfigError(); err != nil || !reflect.DeepEqual(cfg.Skills, []string{"updated"}) || !reflect.DeepEqual(cfg.Audit, []string{"true"}) {
		t.Fatalf("unexpected edited config: skills=%v audit=%v error=%v", cfg.Skills, cfg.Audit, err)
	}
	if text, err := os.ReadFile(path); err != nil || !strings.Contains(string(text), "# keep this comment") {
		t.Fatalf("comment not preserved: %s (%v)", text, err)
	}
}
