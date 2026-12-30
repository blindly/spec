package cmdcheck

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

// CmdCheck audits fact references, possible secret leaks, reminders, and drift.
func CmdCheck(out, errOut io.Writer) error {
	return CmdCheckScoped(out, errOut, repo.CheckAll)
}

// CmdCheckArgs parses `spec check [--repo|--global]` (FEAT-058).
func CmdCheckArgs(out, errOut io.Writer, args []string) error {
	scope := repo.CheckAll
	for _, arg := range args {
		switch arg {
		case "--repo":
			if scope == repo.CheckGlobal {
				return fmt.Errorf("--repo and --global are mutually exclusive")
			}
			scope = repo.CheckRepo
		case "--global":
			if scope == repo.CheckRepo {
				return fmt.Errorf("--repo and --global are mutually exclusive")
			}
			scope = repo.CheckGlobal
		default:
			return fmt.Errorf("usage: spec check [--repo|--global]")
		}
	}
	return CmdCheckScoped(out, errOut, scope)
}

func checkAgentModelCatalogs(cfg config.Config, scope repo.CheckScope, out io.Writer) {
	type use struct {
		key, model string
		setting    config.AgentSetting
	}
	byHarness := map[string][]use{}
	for _, class := range []config.AgentClass{config.BaseAgent, config.DesignAgent, config.ImplementationAgent, config.ReviewAgent} {
		settings, err := cfg.AgentSettings(class)
		if err != nil || settings.Model == "" || !agent.ModelCatalogs[settings.Name].Local {
			continue
		}
		if scope == repo.CheckGlobal && settings.ModelSetting.Path != config.GlobalConfigPath() {
			continue
		}
		key := "agents." + config.StructuredClassName(class) + ".model"
		byHarness[settings.Name] = append(byHarness[settings.Name], use{key, settings.Model, settings.ModelSetting})
	}
	for harness, uses := range byHarness {
		models, err := agent.DiscoverModels(harness)
		if len(models) == 0 {
			if err != nil {
				fmt.Fprintf(out, "WARN  %s model catalog unavailable: %v\n", harness, err)
			}
			continue
		}
		known := map[string]bool{}
		for _, model := range models {
			known[model] = true
		}
		for _, use := range uses {
			if !known[use.model] {
				fmt.Fprintf(out, "WARN  %s: %q not in local %s model catalog (%s)\n", use.key, use.model, harness, use.setting.Source())
			}
		}
	}
}

func CmdCheckScoped(out, errOut io.Writer, scope repo.CheckScope) error {
	var st spec.Store
	if scope != repo.CheckGlobal {
		var err error
		st, err = repo.MustStore()
		if err != nil {
			return err
		}
	}
	problems := 0
	checkCfg := config.LoadConfig(st.Root)
	for _, issue := range checkCfg.ConfigIssues {
		if scope == repo.CheckGlobal && issue.Path != config.GlobalConfigPath() {
			continue
		}
		fmt.Fprintf(out, "FAIL  %s\n", issue.Error())
		problems++
	}
	if checkCfg.ListError() != nil {
		return fmt.Errorf("invalid configuration lists")
	}
	checkAgentModelCatalogs(checkCfg, scope, out)
	if scope != repo.CheckGlobal {
		// persona (REQ-041): a missing configured persona silently disabled
		// the role — fail. A declared applies_to that misses the repo's stack
		// warns.
		problems += repo.CheckPersona(checkCfg, st.Root, func(format string, a ...any) {
			fmt.Fprintf(out, format, a...)
		})
		problems += repo.CheckFacts(st, out)
		// template placeholders (FEAT-064): warn, never fail
		for _, s := range st.Specs() {
			if !PlaceholderScanSpec(checkCfg, s) {
				continue
			}
			for _, f := range UnresolvedPlaceholders(s.Body) {
				fmt.Fprintf(out, "WARN  %s: unresolved template placeholder in %s (line %d): %s\n", s.ID(), f.Section, f.Line, f.Text)
			}
		}
		// semantic lint (FEAT-102): conservative, advisory warnings — never
		// fail a check; structural enforcement stays in spec validate.
		reportLint(st.Root, checkCfg, st.Specs(), out)
		// cross-repo references (FEAT-103): warn on unresolved aliases/paths/
		// specs, never fail — a sibling checkout may simply be absent.
		for _, msg := range crossRepoUnresolvedSummary(resolveCrossRepoAll(checkCfg, st.Specs())) {
			fmt.Fprintf(out, "WARN  unresolved cross-repo dependency %s\n", msg)
		}
		// imported-document freshness (FEAT-106): warn when a tracked,
		// unfrozen import's source changed or vanished; never fail.
		for _, msg := range importedCheckWarnings(st) {
			fmt.Fprintf(out, "WARN  %s\n", msg)
		}
		// reminders (FEAT-023): warn on due entries and misconfig, never fail
		now := time.Now()
		for _, r := range repo.LoadReminders(st.Root) {
			if !repo.ValidEvery(r.Every) {
				fmt.Fprintf(out, "WARN  reminder %q has an invalid cadence %q\n", r.ID, r.Every)
			}
			if r.Spec != "" && st.Get(r.Spec) == nil {
				fmt.Fprintf(out, "WARN  reminder %q references unknown spec %s\n", r.ID, r.Spec)
			}
			if r.Due(now) {
				fmt.Fprintf(out, "WARN  reminder %q is due (%s)\n", r.ID, r.Title)
			}
		}
	}
	// skills (FEAT-031): a stale or missing install means the harness
	// reads outdated guidance — fail like `spec skill` does
	problems += cmdskill.CheckSkillInstallsScoped(st, out, scope)
	cmdskill.ReportDormantSkillGates(st, checkCfg, out)
	if scope != repo.CheckGlobal {
		// tracked generated installs (FEAT-101): install output should not be
		// committed — advisory only, since a copied install is a valid fallback.
		cmdskill.ReportTrackedGeneratedSkills(st.Root, cmdskill.SkillTargets(checkCfg), out)
		// spec hooks (FEAT-036, FEAT-054): disabled, missing, outdated, or
		// unmanaged hooks all mean the resolved hook set isn't active — warn, never fail
		activeHooksDir := ""
		if info, ok := cmdskill.ResolveGitHooksDir(st.Root); ok {
			if info.Disabled {
				fmt.Fprintf(out, "WARN  git hooks disabled by core.hooksPath=%s — spec hook enforcement inactive in this environment\n", info.Raw)
			} else {
				dir := info.Dir
				activeHooksDir = dir
				hooksDirIsSource := cmdskill.SpecHookDirIsSource(st.Root, dir)
				if hooksDirIsSource {
					fmt.Fprintln(out, "WARN  git hooks dir is .spec/hooks — spec does not install generated hooks into the repo source dir")
				}
				hooks, ignored := cmdskill.ResolveSpecHooks(st.Root)
				manifest := cmdskill.LoadSpecHookManifest(dir)
				for _, name := range ignored {
					fmt.Fprintf(out, "WARN  .spec/hooks/%s ignored — not a git hook filename\n", name)
				}
				for _, h := range hooks {
					if h.SourceKind == "repo" && !cmdskill.KnownGitHookNames[h.Name] {
						fmt.Fprintf(out, "WARN  .spec/hooks/%s is not a recognized git hook name — git may not invoke it\n", h.Name)
					}
					if h.SourceKind == "repo" {
						payload := string(h.Payload)
						switch h.Name {
						case "pre-push":
							if !strings.Contains(payload, "spec hook pre-push") {
								fmt.Fprintln(out, "WARN  .spec/hooks/pre-push replaces the coverage hook without invoking 'spec hook pre-push'")
							}
						case "pre-commit":
							if !strings.Contains(payload, "spec precheck") {
								fmt.Fprintln(out, "WARN  .spec/hooks/pre-commit replaces the pre_commit hook without invoking 'spec precheck'")
							}
						case "commit-msg":
							if !strings.Contains(payload, "spec hook commit-msg") {
								fmt.Fprintln(out, "WARN  .spec/hooks/commit-msg replaces the coverage hook without invoking 'spec hook commit-msg'")
							}
						}
					}
					if !hooksDirIsSource {
						if s := cmdskill.HookFileState(dir, h.Name, h.Payload, manifest.Hooks); s != "installed" {
							fmt.Fprintf(out, "WARN  %s hook %s — 'spec sync' installs/refreshes\n", h.Name, s)
						}
					}
				}
			}
		}
		if dir := cmdskill.AccidentalNullHookOutput(st.Root, activeHooksDir); dir != "" {
			fmt.Fprintf(out, "WARN  %s contains accidental spec-generated hook output from the null-hooksPath bug — remove it manually after inspection\n", dir)
		}
		// drift (FEAT-012): warn, never fail
		if g := git.Load(st.Root); g != nil {
			stale, _, _ := g.SystemDrift(st, config.LoadConfig(st.Root))
			for _, d := range stale {
				fmt.Fprintf(out, "WARN  %s may be stale: %s changed since it was last updated (spec drift)\n", d.Spec.ID(), strings.Join(d.Files, ", "))
			}
		}
	}
	if problems > 0 {
		return fmt.Errorf("%d check failure(s)", problems)
	}
	fmt.Fprintln(out, "OK  check passed")
	return nil
}
