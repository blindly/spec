package cmdreview

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

const noGitMsg = "Drift detection needs git (this isn't a git repository)."

// splitFlags separates --flags from positional args, rejecting unknown ones.
func splitFlags(args []string, known ...string) (pos []string, flags map[string]bool, err error) {
	flags = map[string]bool{}
	for _, a := range args {
		if !strings.HasPrefix(a, "--") {
			pos = append(pos, a)
			continue
		}
		if !git.ContainsStr(known, a) {
			return nil, nil, fmt.Errorf("unknown flag %s", a)
		}
		flags[a] = true
	}
	return pos, flags, nil
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func printDrift(out io.Writer, d *git.Info) {
	if d.OnlyInferred {
		var inf []string
		for _, f := range d.InferredFiles {
			inf = append(inf, f+" (inferred)")
		}
		fmt.Fprintf(out, "%-9s coverage gap — %s changed with strong inferred evidence but isn't in covers:\n", d.Spec.ID(), strings.Join(inf, ", "))
		fmt.Fprintf(out, "            add with: spec covers --infer %s\n", d.Spec.ID())
		return
	}
	var files []string
	for _, f := range d.Files {
		files = append(files, f+" (explicit)")
	}
	fmt.Fprintf(out, "%-9s may be stale — %s changed since it was last updated\n", d.Spec.ID(), strings.Join(files, ", "))
	if len(d.InferredFiles) > 0 {
		var inf []string
		for _, f := range d.InferredFiles {
			inf = append(inf, f+" (inferred)")
		}
		fmt.Fprintf(out, "            uncovered change with strong inferred evidence: %s\n", strings.Join(inf, ", "))
	}
	for _, c := range d.Commits {
		fmt.Fprintf(out, "            %s %s %s\n", short(c.SHA), c.Date, c.Subject)
	}
	if len(d.Uncommitted) > 0 {
		fmt.Fprintf(out, "            (uncommitted changes: %s)\n", strings.Join(d.Uncommitted, ", "))
	}
}

func CmdDrift(in io.Reader, out, errOut io.Writer, args []string) error {
	ids, flags, err := splitFlags(args, "--review", "--yes", "--no-auto-apply", "--json")
	if err != nil {
		return err
	}
	if flags["--yes"] && flags["--no-auto-apply"] {
		return fmt.Errorf("--yes and --no-auto-apply are mutually exclusive")
	}
	asJSON := flags["--json"]
	if asJSON && flags["--review"] {
		return fmt.Errorf("--json cannot be combined with --review")
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ConfigError(); err != nil {
		return err
	}
	// Full-diff expansion lets drift see code files a spec doesn't cover yet,
	// so it can surface strong inferred-but-uncovered changes as advice. The
	// loader stays scoped to specs/ and covered paths, never the whole repo.
	g := git.LoadDrift(st.Root)
	if g == nil {
		if asJSON {
			return repo.WriteJSON(out, driftJSON{Git: false, Specs: []jsonDriftSpec{}, CoverageGaps: []jsonDriftSpec{}, Uncovered: []string{}})
		}
		fmt.Fprintln(out, noGitMsg)
		return nil
	}
	for _, id := range ids {
		if st.Get(id) == nil {
			return fmt.Errorf("no spec with id %s", id)
		}
	}
	wanted := func(id string) bool { return len(ids) == 0 || git.ContainsStr(ids, id) }
	all, gaps, uncovered := g.SystemDrift(st, cfg)
	var stale []*git.Info
	for _, d := range all {
		if wanted(d.Spec.ID()) {
			stale = append(stale, d)
		}
	}
	var shownGaps []*git.Info
	for _, d := range gaps {
		if wanted(d.Spec.ID()) {
			shownGaps = append(shownGaps, d)
		}
	}
	if flags["--review"] {
		yes := flags["--yes"] || (cfg.DriftReview == "auto" && !flags["--no-auto-apply"])
		return ReviewDrift(in, out, errOut, st, cfg, g, stale, yes)
	}
	if asJSON {
		var unc []string
		for _, id := range uncovered {
			if wanted(id) {
				unc = append(unc, id)
			}
		}
		return repo.WriteJSON(out, buildDriftJSON(g, stale, shownGaps, unc))
	}
	for _, d := range stale {
		printDrift(out, d)
	}
	for _, d := range shownGaps {
		printDrift(out, d)
	}
	var unc []string
	for _, id := range uncovered {
		if wanted(id) {
			unc = append(unc, id)
		}
	}
	if len(unc) > 0 {
		fmt.Fprintf(out, "No coverage, can't check (run spec covers --infer): %s\n", strings.Join(unc, ", "))
	}
	if len(stale) == 0 {
		if len(shownGaps) == 0 {
			fmt.Fprintln(out, "No drift detected.")
		} else {
			fmt.Fprintf(out, "\n%d coverage gap(s) — advisory, not drift. Add coverage: spec covers --infer <id>\n", len(shownGaps))
		}
		return nil
	}
	fmt.Fprintf(out, "\n%d spec(s) may be stale. Review: spec drift --review [id...] · mark accurate: spec verified <id>\n", len(stale))
	return nil
}

const driftReviewPromptFmt = `You are checking whether a spec still describes the system accurately.

Spec %s (%s):

%s

Files this spec covers changed since the spec was last updated. Diff since then:

%s

Decide whether the spec is still accurate. Only behavior the spec actually
describes matters — unrelated changes to the same files don't make it stale.
Never "fix" drift by removing files from the spec's covers: — coverage lists
what the spec describes, not what changed recently; shrinking it silences
future drift checks for that file.

Reply in exactly this format:
VERDICT: accurate|stale
REASON: <one sentence>

If stale, follow with the complete updated spec body (markdown, no
frontmatter). Keep every "## " section and change only what is now untrue.`

var (
	verdictPattern = regexp.MustCompile(`(?im)^\s*VERDICT:\s*(accurate|stale)\b`)
	reasonPattern  = regexp.MustCompile(`(?im)^\s*REASON:\s*(.+)$`)
)

// gitDiff returns the diff of files from commit to the working tree,
// truncated so a big change can't flood the prompt.
func gitDiff(root, commit string, files []string) string {
	out, _ := git.Run(root, append([]string{"diff", commit, "--"}, files...)...)
	const max = 30000
	if len(out) > max {
		return string(out[:max]) + "\n… (diff truncated)"
	}
	return string(out)
}

// textDiff shows a unified diff between two texts via git diff --no-index.
func textDiff(a, b string) string {
	dir, err := os.MkdirTemp("", "spec-drift-")
	if err != nil {
		return ""
	}
	defer os.RemoveAll(dir)
	pa, pb := filepath.Join(dir, "current"), filepath.Join(dir, "proposed")
	os.WriteFile(pa, []byte(a), 0o644)
	os.WriteFile(pb, []byte(b), 0o644)
	out, _ := git.Run(dir, "diff", "--no-index", "--no-color", "current", "proposed")
	return string(out)
}

func ReviewDrift(in io.Reader, out, errOut io.Writer, st spec.Store, cfg config.Config, g *git.Repo, stale []*git.Info, yes bool) error {
	if len(stale) == 0 {
		fmt.Fprintln(out, "No drift detected — nothing to review.")
		return nil
	}
	ag, err := agent.Resolve(cfg)
	if err != nil {
		return err
	}
	if ag == nil {
		return fmt.Errorf("spec drift --review needs an LLM agent (set agent/agent_cmd in .spec/config.yml)")
	}
	reader := bufio.NewReader(in)
	var failed []string
	for _, d := range stale {
		s := d.Spec
		prompt := fmt.Sprintf(driftReviewPromptFmt, s.ID(), s.Title(), s.Body, gitDiff(st.Root, d.Checkpoint, d.Files))
		if repo.LoadRole(st.Root) != "" {
			prompt += "\n" + repo.RepoContext(st, 50)
		}
		fmt.Fprintf(out, "Reviewing %s against %d change(s) via %s…\n", s.ID(), len(d.Commits)+len(d.Uncommitted), ag.Name)
		output, err := ag.Run(prompt, st.Root, cfg.AgentTimeout)
		if err != nil {
			fmt.Fprintf(errOut, "%s: review failed: %v\n", s.ID(), err)
			failed = append(failed, s.ID())
			continue
		}
		m := verdictPattern.FindStringSubmatch(output)
		reason := ""
		if r := reasonPattern.FindStringSubmatch(output); r != nil {
			reason = strings.TrimSpace(r[1])
		}
		if m == nil {
			agent.DumpOutput(errOut, output)
			fmt.Fprintf(out, "%s: agent gave no VERDICT — left unchanged\n", s.ID())
			continue
		}
		if strings.EqualFold(m[1], "accurate") {
			if err := repo.SetSpecMeta(&s, map[string][]string{"verified": {g.Head}}); err != nil {
				fmt.Fprintf(errOut, "%s: %v\n", s.ID(), err)
				failed = append(failed, s.ID())
				continue
			}
			fmt.Fprintf(out, "%s: ACCURATE — %s\n  stamped verified: %s\n", s.ID(), reason, short(g.Head))
			continue
		}
		fmt.Fprintf(out, "%s: STALE — %s\n", s.ID(), reason)
		rest := output
		if loc := reasonPattern.FindStringIndex(output); loc != nil {
			rest = output[loc[1]:]
		}
		body := agent.Body(rest)
		if !strings.Contains(body, "# ") {
			fmt.Fprintf(out, "  agent proposed no updated body — update %s by hand\n", s.ID())
			continue
		}
		fmt.Fprint(out, textDiff(s.Body, body))
		apply := yes
		if !yes {
			if !cli.StdinIsTerminal() {
				hint := "run interactively, pass --yes, or set drift_review: auto"
				if cfg.DriftReview == "auto" {
					hint = "run interactively or pass --yes"
				}
				fmt.Fprintf(out, "  not applied (%s)\n", hint)
				continue
			}
			fmt.Fprintf(out, "Apply this update to %s? [y/N] ", s.ID())
			answer, _ := reader.ReadString('\n')
			a := strings.ToLower(strings.TrimSpace(answer))
			apply = a == "y" || a == "yes"
		}
		if !apply {
			fmt.Fprintf(out, "  not applied\n")
			continue
		}
		s.Body = body
		if err := repo.SetSpecMeta(&s, map[string][]string{"verified": {g.Head}}); err != nil {
			fmt.Fprintf(errOut, "%s: %v\n", s.ID(), err)
			failed = append(failed, s.ID())
			continue
		}
		fmt.Fprintf(out, "  updated %s\n", repo.RelPath(st, s.Path))
	}
	if len(failed) > 0 {
		return fmt.Errorf("%d spec(s) could not be reviewed: %s", len(failed), strings.Join(failed, ", "))
	}
	return nil
}

// TrackCoverage runs after an apply: it merges the code files the agent
// changed into the applied spec's covers (when it reached implemented), and
// warns about other system specs covering those files whose spec files the
// run didn't update.
func TrackCoverage(out io.Writer, st spec.Store, cfg config.Config, id string, changed []string, implemented bool) []string {
	if len(changed) == 0 {
		return nil
	}
	changedSet := map[string]bool{}
	var code []string
	for _, f := range changed {
		changedSet[f] = true
		if git.IsCodeFile(f) {
			code = append(code, f)
		}
	}
	if len(code) == 0 {
		return nil
	}
	if s := st.Get(id); s != nil && implemented {
		covers := s.Field("covers")
		added := false
		for _, f := range code {
			if !git.CoveredBy(covers, f) && git.CountCoverers(st, f) < git.SharedFileCoverers {
				covers = append(covers, f)
				added = true
			}
		}
		if added {
			if err := repo.SetSpecMeta(s, map[string][]string{"covers": covers}); err == nil {
				fmt.Fprintf(out, "%s now covers: %s\n", id, strings.Join(covers, ", "))
			}
		}
	}
	var others []string
	var otherIDs []string
	for _, o := range st.Specs() {
		if o.ID() == id || !git.SystemSpec(cfg, o) {
			continue
		}
		rel, _ := filepath.Rel(st.Root, o.Path)
		if changedSet[filepath.ToSlash(rel)] {
			continue // updated in this run
		}
		var hit []string
		for _, f := range code {
			if git.CoveredBy(o.Field("covers"), f) {
				hit = append(hit, f)
			}
		}
		if len(hit) > 0 {
			others = append(others, fmt.Sprintf("%s (%s)", o.ID(), strings.Join(hit, ", ")))
			otherIDs = append(otherIDs, o.ID())
		}
	}
	if len(others) > 0 {
		fmt.Fprintf(out, "\nOther specs cover files this run changed but weren't updated:\n  %s\n",
			strings.Join(others, "\n  "))
	}
	return otherIDs
}

func CmdCovers(out io.Writer, args []string) error {
	ids, flags, err := splitFlags(args, "--infer")
	if err != nil {
		return err
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	var targets []spec.Spec
	if len(ids) == 0 {
		for _, s := range st.Specs() {
			if git.SystemSpec(cfg, s) {
				targets = append(targets, s)
			}
		}
	} else {
		for _, id := range ids {
			s := st.Get(id)
			if s == nil {
				return fmt.Errorf("no spec with id %s", id)
			}
			targets = append(targets, *s)
		}
	}
	if !flags["--infer"] {
		for _, s := range targets {
			covers := strings.Join(s.Field("covers"), ", ")
			if covers == "" {
				covers = "(none)"
			}
			fmt.Fprintf(out, "%-9s %s\n", s.ID(), covers)
		}
		return nil
	}
	g := git.LoadFull(st.Root)
	if g == nil {
		return fmt.Errorf("spec covers --infer needs git (this isn't a git repository)")
	}
	for _, s := range targets {
		if len(s.Field("covers")) > 0 {
			if len(ids) > 0 {
				fmt.Fprintf(out, "%-9s already has covers — edit the spec to change it\n", s.ID())
			}
			continue
		}
		cands := g.InferCandidates(s)
		if len(cands) == 0 {
			fmt.Fprintf(out, "%-9s no code found in the commits that touched it — add covers: by hand\n", s.ID())
			continue
		}
		// Naming an id is confirmation to write its full inference; the bare
		// whole-repo sweep only auto-writes strong evidence (a file that
		// repeatedly travels with the spec) and leaves moderate and weak
		// candidates as visible suggestions.
		var files, shown, suggested []string
		for _, c := range cands {
			label := fmt.Sprintf("%s (%s, %d co-change(s))", c.Path, c.Tier.Name(), c.CoChanges)
			if len(ids) == 0 && c.Tier != git.TierStrong {
				suggested = append(suggested, label)
				continue
			}
			files = append(files, c.Path)
			shown = append(shown, label)
		}
		if len(suggested) > 0 {
			fmt.Fprintf(out, "%-9s suggested (not written): %s — confirm with spec covers --infer %s\n", s.ID(), strings.Join(suggested, ", "), s.ID())
		}
		if len(files) == 0 {
			fmt.Fprintf(out, "%-9s no strong evidence yet — add covers: by hand or confirm suggestions with spec covers --infer %s\n", s.ID(), s.ID())
			continue
		}
		s := s
		if err := repo.SetSpecMeta(&s, map[string][]string{"covers": files}); err != nil {
			return err
		}
		fmt.Fprintf(out, "%-9s covers %s\n", s.ID(), strings.Join(shown, ", "))
	}
	return nil
}

func CmdVerified(out io.Writer, ids []string) error {
	if len(ids) == 0 {
		return fmt.Errorf("usage: spec verified <id>...")
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	g := git.Load(st.Root)
	if g == nil || g.Head == "" {
		return fmt.Errorf("spec verified needs a git repository with at least one commit")
	}
	for _, id := range ids {
		s := st.Get(id)
		if s == nil {
			return fmt.Errorf("no spec with id %s", id)
		}
		if err := repo.SetSpecMeta(s, map[string][]string{"verified": {g.Head}}); err != nil {
			return err
		}
		fmt.Fprintf(out, "Verified %s at %s\n", id, short(g.Head))
	}
	return nil
}
