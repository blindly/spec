package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Fact struct {
	Key   string
	Value string
}

func factsPath(root string) string {
	return filepath.Join(root, configDir, "facts.yml")
}

const secretsFile = ".spec/secrets.yml"

func secretsPath(root string) string {
	return filepath.Join(root, secretsFile)
}

func loadSecretFacts(root string) []Fact {
	local, linked := repoSecretFacts(root)
	return append(local, linked...)
}

// loadFacts returns only public facts that are not shadowed by a secret.
func loadFacts(root string) []Fact {
	return publicFacts(readFacts(factsPath(root)), factsMap(loadSecretFacts(root)))
}

func publicFacts(facts []Fact, secrets map[string]string) []Fact {
	var public []Fact
	for _, f := range facts {
		if _, secret := secrets[f.Key]; !secret {
			public = append(public, f)
		}
	}
	return public
}

var quotedFactValue = regexp.MustCompile(`^("(?:[^"\\]|\\.)*")(?:[ \t]+#.*)?$`)

func readFacts(path string) []Fact {
	facts, _ := readFactsFile(path)
	return facts
}

func readFactsFile(path string) ([]Fact, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var facts []Fact
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "" {
			facts = append(facts, Fact{Key: k, Value: parseFactValue(v)})
		}
	}
	return facts, nil
}

func parseFactValue(value string) string {
	if quoted := quotedFactValue.FindStringSubmatch(value); quoted != nil {
		if decoded, err := strconv.Unquote(quoted[1]); err == nil {
			return decoded
		}
	}
	if i := strings.Index(value, " #"); i >= 0 {
		value = strings.TrimSpace(value[:i])
	}
	return strings.Trim(value, `"'`)
}

func factsMap(facts []Fact) map[string]string {
	m := make(map[string]string, len(facts))
	for _, f := range facts {
		m[f.Key] = f.Value
	}
	return m
}

func setFact(root, key, value string) error {
	return setFactIn(factsPath(root), 0o644, key, value)
}

// setFactIn adds or updates a key, preserving unrelated lines and comments.
func setFactIn(path string, perm os.FileMode, key, value string) error {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if perm == 0o600 {
		value = encodeSecret(value)
	}
	lines := strings.Split(string(data), "\n")
	replaced := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		k, _, found := strings.Cut(trimmed, ":")
		if found && strings.TrimSpace(k) == key {
			lines[i] = fmt.Sprintf("%s: %s", key, value)
			replaced = true
		}
	}
	if !replaced {
		if n := len(lines); n > 0 && lines[n-1] == "" {
			lines[n-1] = fmt.Sprintf("%s: %s", key, value)
			lines = append(lines, "")
		} else {
			lines = append(lines, fmt.Sprintf("%s: %s", key, value), "")
		}
	}
	return writeFileAtomic(path, []byte(strings.Join(lines, "\n")), perm)
}

// unsetFactIn removes a key line and reports whether anything changed.
func unsetFactIn(path string, perm os.FileMode, key string) (bool, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	lines := strings.Split(string(data), "\n")
	var out []string
	removed := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			if k, _, found := strings.Cut(trimmed, ":"); found && strings.TrimSpace(k) == key {
				removed = true
				continue
			}
		}
		out = append(out, line)
	}
	if !removed {
		return false, nil
	}
	return true, writeFileAtomic(path, []byte(strings.Join(out, "\n")), perm)
}

var factRefPattern = regexp.MustCompile(`\{fact:([a-zA-Z0-9_.-]+)\}`)

// substituteFacts resolves {fact:key} placeholders using .spec/facts.yml.
// Unknown keys are left untouched.
func substituteFacts(text, root string) string {
	facts := factsMap(loadFacts(root))
	if len(facts) == 0 {
		return text
	}
	return factRefPattern.ReplaceAllStringFunc(text, func(m string) string {
		key := factRefPattern.FindStringSubmatch(m)[1]
		if v, ok := facts[key]; ok {
			return v
		}
		return m
	})
}

func encodeSecret(value string) string {
	if strings.TrimSpace(value) != value || strings.Trim(value, `"'`) != value ||
		strings.Contains(value, " #") || strings.ContainsAny(value, "\r\n\x00") {
		return strconv.Quote(value)
	}
	return value
}

var secretRefPattern = regexp.MustCompile(`\{secret:([a-zA-Z0-9_.-]+)\}`)
var factKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

const factUsage = "usage: spec fact [list [--global]|get <key>|set [--secret [--global]] <key> <value>|unset <key>|link <key>|unlink <key>|discover [--yes]]"

func cmdFact(out, errOut io.Writer, args []string) error {
	if len(args) == 2 && args[0] == "list" && args[1] == "--global" {
		global, err := readGlobalSecrets()
		if err != nil {
			return err
		}
		printMaskedSecrets(out, global, "global")
		return nil
	}
	if len(args) > 1 && args[0] == "set" && (args[1] == "--global" || args[1] == "--secret") {
		if len(args) > 2 && ((args[1] == "--global" && args[2] == "--secret") ||
			(args[1] == "--secret" && args[2] == "--global")) {
			if len(args) < 5 || !factKeyPattern.MatchString(args[3]) {
				return fmt.Errorf("%s", factUsage)
			}
			return setGlobalSecret(out, args[3], strings.Join(args[4:], " "))
		}
		if args[1] == "--global" {
			return fmt.Errorf("%s", factUsage)
		}
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	if len(args) == 0 || args[0] == "list" {
		if len(args) > 1 {
			return fmt.Errorf("%s", factUsage)
		}
		local, linked := repoSecretFacts(st.Root)
		facts := publicFacts(readFacts(factsPath(st.Root)), factsMap(append(local, linked...)))
		if len(facts) == 0 && len(local) == 0 && len(linked) == 0 {
			fmt.Fprintln(out, "No facts defined (.spec/facts.yml or .spec/secrets.yml).")
			return nil
		}
		for _, f := range facts {
			fmt.Fprintf(out, "%-20s %s\n", f.Key, f.Value)
		}
		printMaskedSecrets(out, local, "repository-local")
		printMaskedSecrets(out, linked, "linked global")
		return nil
	}
	switch args[0] {
	case "link", "unlink":
		if len(args) != 2 || !factKeyPattern.MatchString(args[1]) {
			return fmt.Errorf("usage: spec fact %s <key>", args[0])
		}
		return changeSecretLink(out, st.Root, args[0], args[1])
	case "discover":
		if len(args) > 2 || (len(args) == 2 && args[1] != "--yes") {
			return fmt.Errorf("usage: spec fact discover [--yes]")
		}
		return discoverFacts(st, os.Stdin, out, errOut, len(args) == 2)
	case "get":
		if len(args) < 2 {
			return fmt.Errorf("usage: spec fact get <key>")
		}
		v, ok := factsMap(loadSecretFacts(st.Root))[args[1]]
		if !ok {
			v, ok = factsMap(readFacts(factsPath(st.Root)))[args[1]]
		}
		if !ok {
			return fmt.Errorf("fact %q not defined", args[1])
		}
		fmt.Fprintln(out, v)
	case "set":
		args = args[1:]
		forceSecret := len(args) > 0 && args[0] == "--secret"
		if forceSecret {
			args = args[1:]
		}
		if len(args) < 2 {
			return fmt.Errorf("usage: spec fact set [--secret] <key> <value>")
		}
		key, value := args[0], strings.Join(args[1:], " ")
		if !factKeyPattern.MatchString(key) {
			return fmt.Errorf("invalid fact key %q", key)
		}
		if err := rejectLinkedSecret(st.Root, key); err != nil {
			return err
		}
		_, alreadySecret := factsMap(readFacts(secretsPath(st.Root)))[key]
		if forceSecret || alreadySecret {
			if err := setFactIn(secretsPath(st.Root), 0o600, key, value); err != nil {
				return err
			}
			if _, err := unsetFactIn(factsPath(st.Root), 0o644, key); err != nil {
				return err
			}
			value = "<secret>"
		} else if err := setFact(st.Root, key, value); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s = %s\n", key, value)
	case "unset":
		if len(args) < 2 {
			return fmt.Errorf("usage: spec fact unset <key>")
		}
		if err := rejectLinkedSecret(st.Root, args[1]); err != nil {
			return err
		}
		// Remove the public entry first so a shadowed value cannot become visible.
		removed, err := unsetFactIn(factsPath(st.Root), 0o644, args[1])
		if err != nil {
			return err
		}
		removedSecret, err := unsetFactIn(secretsPath(st.Root), 0o600, args[1])
		if err != nil {
			return err
		}
		if !removed && !removedSecret {
			return fmt.Errorf("fact %q not defined", args[1])
		}
		fmt.Fprintf(out, "Removed %s\n", args[1])
	default:
		return fmt.Errorf("%s", factUsage)
	}
	return nil
}

type checkScope int

const (
	checkAll checkScope = iota
	checkRepo
	checkGlobal
)

// cmdCheck audits fact references, possible secret leaks, reminders, and drift.
func cmdCheck(out, errOut io.Writer) error {
	return cmdCheckScoped(out, errOut, checkAll)
}

// cmdCheckArgs parses `spec check [--repo|--global]` (FEAT-058).
func cmdCheckArgs(out, errOut io.Writer, args []string) error {
	scope := checkAll
	for _, arg := range args {
		switch arg {
		case "--repo":
			if scope == checkGlobal {
				return fmt.Errorf("--repo and --global are mutually exclusive")
			}
			scope = checkRepo
		case "--global":
			if scope == checkRepo {
				return fmt.Errorf("--repo and --global are mutually exclusive")
			}
			scope = checkGlobal
		default:
			return fmt.Errorf("usage: spec check [--repo|--global]")
		}
	}
	return cmdCheckScoped(out, errOut, scope)
}

func checkAgentModelCatalogs(cfg Config, scope checkScope, out io.Writer) {
	type use struct {
		key, model string
		setting    agentSetting
	}
	byHarness := map[string][]use{}
	for _, class := range []agentClass{baseAgent, designAgent, implementationAgent, reviewAgent} {
		settings, err := cfg.AgentSettings(class)
		if err != nil || settings.Model == "" || !adapterModelCatalogs[settings.Name].Local {
			continue
		}
		if scope == checkGlobal && settings.ModelSetting.Path != globalConfigPath() {
			continue
		}
		key := "agents." + structuredClassName(class) + ".model"
		byHarness[settings.Name] = append(byHarness[settings.Name], use{key, settings.Model, settings.ModelSetting})
	}
	for harness, uses := range byHarness {
		models, err := discoverAdapterModels(harness)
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

func cmdCheckScoped(out, errOut io.Writer, scope checkScope) error {
	var st Store
	if scope != checkGlobal {
		var err error
		st, err = mustStore()
		if err != nil {
			return err
		}
	}
	problems := 0
	checkCfg := loadConfig(st.Root)
	for _, issue := range checkCfg.ConfigIssues {
		if scope == checkGlobal && issue.Path != globalConfigPath() {
			continue
		}
		fmt.Fprintf(out, "FAIL  %s\n", issue.Error())
		problems++
	}
	checkAgentModelCatalogs(checkCfg, scope, out)
	if scope != checkGlobal {
		// persona (REQ-041): a missing configured persona silently disabled
		// the role — fail. A declared applies_to that misses the repo's stack
		// warns.
		problems += checkPersona(checkCfg, st.Root, func(format string, a ...any) {
			fmt.Fprintf(out, format, a...)
		})
		problems += checkFacts(st, out)
		// template placeholders (FEAT-064): warn, never fail
		for _, s := range st.Specs() {
			if !placeholderScanSpec(checkCfg, s) {
				continue
			}
			for _, f := range unresolvedPlaceholders(s.Body) {
				fmt.Fprintf(out, "WARN  %s: unresolved template placeholder in %s (line %d): %s\n", s.ID(), f.section, f.line, f.text)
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
		for _, r := range loadReminders(st.Root) {
			if !validEvery(r.Every) {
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
	problems += checkSkillInstallsScoped(st, out, scope)
	if scope != checkGlobal {
		// tracked generated installs (FEAT-101): install output should not be
		// committed — advisory only, since a copied install is a valid fallback.
		reportTrackedGeneratedSkills(st.Root, skillTargets(checkCfg), out)
		// spec hooks (FEAT-036, FEAT-054): disabled, missing, outdated, or
		// unmanaged hooks all mean the resolved hook set isn't active — warn, never fail
		activeHooksDir := ""
		if info, ok := resolveGitHooksDir(st.Root); ok {
			if info.Disabled {
				fmt.Fprintf(out, "WARN  git hooks disabled by core.hooksPath=%s — spec hook enforcement inactive in this environment\n", info.Raw)
			} else {
				dir := info.Dir
				activeHooksDir = dir
				hooksDirIsSource := specHookDirIsSource(st.Root, dir)
				if hooksDirIsSource {
					fmt.Fprintln(out, "WARN  git hooks dir is .spec/hooks — spec does not install generated hooks into the repo source dir")
				}
				hooks, ignored := resolveSpecHooks(st.Root)
				manifest := loadSpecHookManifest(dir)
				for _, name := range ignored {
					fmt.Fprintf(out, "WARN  .spec/hooks/%s ignored — not a git hook filename\n", name)
				}
				for _, h := range hooks {
					if h.sourceKind == "repo" && !knownGitHookNames[h.name] {
						fmt.Fprintf(out, "WARN  .spec/hooks/%s is not a recognized git hook name — git may not invoke it\n", h.name)
					}
					if h.sourceKind == "repo" {
						payload := string(h.payload)
						switch h.name {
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
						if s := hookFileState(dir, h.name, h.payload, manifest.Hooks); s != "installed" {
							fmt.Fprintf(out, "WARN  %s hook %s — 'spec sync' installs/refreshes\n", h.name, s)
						}
					}
				}
			}
		}
		if dir := accidentalNullHookOutput(st.Root, activeHooksDir); dir != "" {
			fmt.Fprintf(out, "WARN  %s contains accidental spec-generated hook output from the null-hooksPath bug — remove it manually after inspection\n", dir)
		}
		// drift (FEAT-012): warn, never fail
		if g := loadGit(st.Root); g != nil {
			stale, _, _ := g.SystemDrift(st, loadConfig(st.Root))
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
