package cmdreport

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
)

func CmdStatus(out, errOut io.Writer) error { return StatusReport(out, errOut, false) }

func statusSkillTargetProblems(root string, targets []string, name string, src cmdskill.SkillSource) int {
	problems := 0
	var srcFiles map[string][]byte
	if src.Kind != "" {
		srcFiles, _ = cmdskill.SkillFilesForSource(src)
	}
	for _, t := range targets {
		dst := cmdskill.JoinTarget(root, t, name)
		if src.Kind == "" {
			if _, err := os.Lstat(dst); err != nil {
				problems++
			}
			continue
		}
		switch cmdskill.SkillInstallStatus(root, dst, src, srcFiles) {
		case "current", "copied":
		default:
			problems++
		}
	}
	return problems
}

// writerIsTerminal reports whether out is a character device — gates
// ANSI color so piped output stays clean.
func writerIsTerminal(out io.Writer) bool {
	f, ok := out.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// colorGitState colorizes the state line of the Git block — clean is
// green, uncommitted amber, unpushed/behind red.
func colorGitState(l string) string {
	switch {
	case strings.HasPrefix(l, "clean"):
		return "\x1b[32m" + l + "\x1b[0m"
	case strings.Contains(l, "uncommitted"):
		return "\x1b[33m" + l + "\x1b[0m"
	case strings.Contains(l, "unpushed") || strings.Contains(l, "behind") || strings.Contains(l, "not on any remote"):
		return "\x1b[31m" + l + "\x1b[0m"
	}
	return l
}

func gitStatusLines(root string) []string {
	if _, err := git.Out(root, "rev-parse", "--git-dir"); err != nil {
		return nil
	}
	head := strings.TrimSpace(git.Must(root, "branch", "--show-current"))
	if head == "" {
		head = "detached HEAD " + strings.TrimSpace(git.Must(root, "rev-parse", "--short", "HEAD"))
	}
	if url := strings.TrimSpace(git.Must(root, "remote", "get-url", "origin")); url != "" {
		head += " — " + url
	}
	var files []string
	for _, l := range strings.Split(git.Must(root, "status", "--porcelain"), "\n") {
		if l != "" {
			files = append(files, l)
		}
	}
	var parts []string
	if len(files) == 0 {
		parts = append(parts, "clean")
	} else {
		noun := "files"
		if len(files) == 1 {
			noun = "file"
		}
		diff := fmt.Sprintf("%d uncommitted %s", len(files), noun)
		// +adds -dels across staged+unstaged changes vs HEAD
		var adds, dels int
		for _, l := range strings.Split(git.Must(root, "diff", "HEAD", "--numstat"), "\n") {
			var a, d int
			if _, err := fmt.Sscanf(l, "%d %d", &a, &d); err == nil {
				adds += a
				dels += d
			}
		}
		if adds+dels > 0 {
			diff += fmt.Sprintf(" (+%d -%d)", adds, dels)
		}
		parts = append(parts, diff)
	}
	if upstream := strings.TrimSpace(git.Must(root, "rev-parse", "--abbrev-ref", "@{upstream}")); upstream != "" {
		// left-right count: <upstream-only>\t<HEAD-only>
		f := strings.Fields(git.Must(root, "rev-list", "--left-right", "--count", upstream+"...HEAD"))
		var behind, ahead int
		if len(f) == 2 {
			fmt.Sscanf(f[0], "%d", &behind)
			fmt.Sscanf(f[1], "%d", &ahead)
		}
		switch {
		case ahead == 0 && behind == 0:
			parts = append(parts, "up to date with "+upstream)
		case ahead > 0 && behind > 0:
			parts = append(parts, fmt.Sprintf("%d unpushed, %d behind %s", ahead, behind, upstream))
		case ahead > 0:
			parts = append(parts, fmt.Sprintf("%d unpushed commit(s)", ahead))
		default:
			parts = append(parts, fmt.Sprintf("%d behind %s", behind, upstream))
		}
	} else if n := strings.TrimSpace(git.Must(root, "rev-list", "--count", "HEAD", "--not", "--remotes")); n != "" && n != "0" {
		parts = append(parts, n+" commit(s) not on any remote")
	} else {
		parts = append(parts, "no upstream — nothing to push")
	}
	lines := []string{head, strings.Join(parts, " · ")}
	const fileCap = 12
	for i, f := range files {
		if i == fileCap {
			lines = append(lines, fmt.Sprintf("… +%d more", len(files)-fileCap))
			break
		}
		lines = append(lines, f)
	}
	// sem: the semantic diff `inv status` shows — same PATH detection
	if len(files) > 0 {
		if sem, err := exec.LookPath("sem"); err == nil {
			cmd := exec.Command(sem)
			cmd.Dir = root
			if b, err := cmd.Output(); err == nil {
				out := ansiRe.ReplaceAllString(string(b), "")
				lines = append(lines, strings.Split(strings.TrimRight(out, "\n"), "\n")...)
			}
		}
	}
	return lines
}

var ansiRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

func StatusReport(out, errOut io.Writer, asJSON bool) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	if asJSON {
		return repo.WriteJSON(out, buildStatusJSON(st, cfg))
	}
	specs := st.Specs()

	// ideas are counted separately: they have their own statuses
	byType := map[string]int{}
	byStatus := map[string]int{}
	ideaStatus := map[string]int{}
	ideas, archived := 0, 0
	for _, s := range specs {
		if s.Archived {
			archived++
			continue
		}
		if s.IsIdea() {
			ideas++
			ideaStatus[s.Status()]++
			continue
		}
		byType[s.Type()]++
		byStatus[s.Status()]++
	}

	fmt.Fprintf(out, "Repository: %s\n\n", st.Root)
	if _, source := repo.RoleFor(st, cfg); source != "" {
		fmt.Fprintf(out, "Role: %s\n", source)
	} else if repo.PersonaMissing(cfg.Persona) {
		fmt.Fprintf(out, "Role: persona %q (MISSING — %s; create it with `spec persona new %s` or clear it)\n",
			cfg.Persona, repo.PersonaPath(cfg.Persona), cfg.Persona)
	}
	if lines := gitStatusLines(st.Root); len(lines) > 0 {
		fmt.Fprintf(out, "Git: %s\n", lines[0])
		for i, l := range lines[1:] {
			if i == 0 && writerIsTerminal(out) {
				l = colorGitState(l)
			}
			fmt.Fprintf(out, "     %s\n", l)
		}
	}
	{
		local, managed, stale := 0, 0, 0
		targets := cmdskill.SkillTargets(cfg)
		repoSet := cmdskill.StringSet(config.ConfigFileSkills(config.RepoConfigPath(st.Root)))
		globalSet := cmdskill.StringSet(config.ConfigFileSkills(config.GlobalConfigPath()))
		var globalTargets []string
		for _, name := range cmdskill.SkillNames(st, cfg) {
			src := cmdskill.ResolveSkill(st, cfg, name)
			switch src.Kind {
			case "repo":
				local++
			case "library", "built-in":
				managed++
			}
			if cmdskill.IsDir(cmdskill.RepoSkillDir(st.Root, name)) || repoSet[name] {
				stale += statusSkillTargetProblems(st.Root, targets, name, src)
			}
			if cmdskill.SkillUsesGlobalTargets(st, repoSet, globalSet, name) {
				if globalTargets == nil {
					globalTargets = cmdskill.SkillGlobalTargets()
				}
				stale += statusSkillTargetProblems(st.Root, globalTargets, name, cmdskill.ResolveGlobalSkill(name))
			}
		}
		fmt.Fprintf(out, "Skills: %d managed, %d local, %d available", managed, local, len(cmdskill.AvailableSkills(st, cfg)))
		if stale > 0 {
			fmt.Fprintf(out, ", %d stale/missing — spec sync", stale)
		}
		fmt.Fprintln(out)
	}
	if hs := cmdskill.SpecHooksSummary(st.Root); hs != "" {
		fmt.Fprintf(out, "Spec hooks: %s\n", hs)
	}
	if rs := repo.LoadReminders(st.Root); len(rs) > 0 {
		due := repo.DueReminders(st.Root)
		if len(due) > 0 {
			var ids []string
			for _, r := range due {
				ids = append(ids, r.ID)
			}
			fmt.Fprintf(out, "Reminders: %d due (%s)\n", len(due), strings.Join(ids, ", "))
		} else {
			fmt.Fprintf(out, "Reminders: %d tracked, none due\n", len(rs))
		}
	} else {
		fmt.Fprintln(out, "Reminders: none (.spec/reminders.yml)")
	}
	if ideas > 0 {
		var parts []string
		for _, status := range cfg.IdeaStatuses {
			if ideaStatus[status] > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", ideaStatus[status], status))
			}
		}
		fmt.Fprintf(out, "Inbox: %d idea(s) (%s) — spec inbox\n\n", ideas, strings.Join(parts, ", "))
	}
	fmt.Fprintf(out, "Specs: %d\n", len(specs)-ideas-archived)
	for _, t := range []string{"project", "feature", "task", "adr", "imported"} {
		if byType[t] > 0 {
			fmt.Fprintf(out, "  %-10s %d\n", t, byType[t])
		}
	}
	// active statuses first; done_statuses grouped under "finished"
	fmt.Fprintln(out, "By status:")
	printStatuses := func(done bool, indent string) {
		for _, status := range cfg.Statuses {
			if byStatus[status] > 0 && cfg.IsDone(status) == done {
				fmt.Fprintf(out, "%s%-12s %d\n", indent, status, byStatus[status])
			}
		}
	}
	printStatuses(false, "  ")
	for status, n := range byStatus {
		if !cfg.ValidStatus(status) {
			fmt.Fprintf(out, "  %-12s %d (not in config)\n", status, n)
		}
	}
	for _, status := range cfg.Statuses {
		if byStatus[status] > 0 && cfg.IsDone(status) {
			fmt.Fprintln(out, "  finished:")
			printStatuses(true, "    ")
			break
		}
	}
	if archived > 0 {
		fmt.Fprintf(out, "Archived: %d (specs/%s/)\n", archived, repo.ArchiveDirName)
	}

	// Requirement coverage
	defined := map[string]bool{}
	var order []string
	for _, s := range specs {
		if s.Type() != "project" {
			continue
		}
		for _, m := range repo.ReqPattern.FindAllString(s.Body, -1) {
			if !defined[m] {
				defined[m] = true
				order = append(order, m)
			}
		}
	}
	if len(order) > 0 {
		covered := 0
		for _, req := range order {
			for _, s := range specs {
				if s.Type() != "feature" {
					continue
				}
				if strings.Contains(strings.Join(repo.ReqPattern.FindAllString(s.Body, -1), " "), req) {
					covered++
					break
				}
			}
		}
		fmt.Fprintf(out, "\nRequirements: %d/%d traced to features\n", covered, len(order))
	}

	deps := 0
	for _, s := range specs {
		deps += len(s.Field("depends_on"))
	}
	if deps > 0 {
		fmt.Fprintf(out, "Dependencies: %d declared\n", deps)
	}
	if c := repo.FindCycle(specs); c != nil {
		fmt.Fprintf(out, "Warning: dependency cycle: %s\n", strings.Join(c, " -> "))
	}

	ag, aerr := agent.Resolve(cfg)
	switch {
	case aerr != nil:
		fmt.Fprintf(out, "Agent: error: %s\n", aerr)
	case ag != nil:
		fmt.Fprintf(out, "Agent: %s\n", ag.Name)
	default:
		fmt.Fprintln(out, "Agent: none configured")
	}
	return nil
}
