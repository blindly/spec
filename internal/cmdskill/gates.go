package cmdskill

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

// ReportDormantSkillGates advises on installed hooks without counting failures
// or changing config. A repository uses its effective config and source
// precedence, including inherited global installs; an empty root is global-only.
func ReportDormantSkillGates(st spec.Store, cfg config.Config, out io.Writer) {
	if config.LintIgnored(cfg.LintIgnore, "dormant-skill-gate") {
		return
	}
	enabled := map[string]bool{}
	for _, names := range [][]string{cfg.PreApplySkills, cfg.PreAcceptSkills} {
		for _, name := range names {
			enabled[strings.TrimSpace(name)] = true
		}
	}

	globalNames := config.UnionStrings(managedGlobalSkillNames, config.ConfigFileSkills(config.GlobalConfigPath()))
	globalSet, globalTargets := StringSet(globalNames), SkillGlobalTargets()
	var repoSet map[string]bool
	var repoTargets []string
	names := globalNames
	if st.Root != "" {
		repoSet, repoTargets = StringSet(repoSkillNames(st)), SkillTargets(cfg)
		names = SkillNames(st, cfg)
	} else {
		sort.Strings(names)
	}
	for _, name := range names {
		if enabled[name] || !repo.PersonaNamePattern.MatchString(name) {
			continue
		}
		var src SkillSource
		if st.Root == "" {
			src = ResolveGlobalSkill(name)
		} else {
			src = ResolveSkill(st, cfg, name)
		}
		// A repo source shadows the library for hook execution, so an
		// install of a shadowed global source doesn't count for this repo.
		if (repoSet[name] && installedSkillGate(st.Root, src, repoTargets)) ||
			(globalSet[name] && src.Kind != "repo" && installedSkillGate("", src, globalTargets)) {
			fmt.Fprintf(out, "WARN  skill gate %q is installed but not enabled — add it to pre_apply_skills: or pre_accept_skills: to activate\n", name)
		}
	}
}

func installedSkillGate(root string, src SkillSource, targets []string) bool {
	if src.Dir == "" {
		return false // an embedded fallback without its library source cannot run
	}
	hook, err := os.Stat(filepath.Join(src.Dir, "pre-invoke.py"))
	if err != nil || !hook.Mode().IsRegular() {
		return false
	}
	source, err := os.Stat(src.Dir)
	if err != nil {
		return false
	}
	var files map[string][]byte
	for _, target := range targets {
		dst := JoinTarget(root, target, src.Name)
		info, err := os.Lstat(dst)
		if err != nil {
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			// Global installs may link to a canonicalized library path.
			if linked, err := os.Stat(dst); err == nil && os.SameFile(source, linked) {
				return true
			}
		} else if info.IsDir() {
			if files == nil {
				files, err = SkillFilesForSource(src)
				if err != nil || files == nil {
					return false
				}
			}
			if status := SkillInstallStatus(root, dst, src, files); status == "copied" || status == "current" {
				return true
			}
		}
	}
	return false
}
