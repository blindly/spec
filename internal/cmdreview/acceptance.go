package cmdreview

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

const (
	acceptanceSatisfied     = "satisfied"
	acceptanceUnsatisfiable = "unsatisfiable"
	acceptanceFailed        = "failed"

	metaAcceptance      = "acceptance"
	metaAcceptanceAt    = "acceptance_at"
	metaAcceptanceAgent = "acceptance_agent"
)

var acceptanceVerdictLine = regexp.MustCompile(`(?im)^\s*acceptance:\s*(satisfied|unsatisfiable|failed)\s*$`)

// parseAcceptanceVerdict takes the last verdict line; ok=false means the
// reviewer gave none (recorded as failed, never as success).
func parseAcceptanceVerdict(output string) (verdict string, ok bool) {
	matches := acceptanceVerdictLine.FindAllStringSubmatch(output, -1)
	if len(matches) == 0 {
		return "", false
	}
	return strings.ToLower(matches[len(matches)-1][1]), true
}

type acceptanceResult struct {
	Spec    spec.Spec
	Verdict string
	Agent   string
	Report  string
	Detail  string
}

// acceptanceReportPath is a gitignored report path for one spec's review.
func acceptanceReportPath(root, id string) string {
	return filepath.Join(root, repo.ConfigDir, "tmp", "acceptance", id+".md")
}

func writeAcceptanceReport(root, id, text string) (string, error) {
	path := acceptanceReportPath(root, id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := ensureDirGitignore(filepath.Dir(path), "*\n"); err != nil {
		return "", err
	}
	if err := spec.WriteFileAtomic(path, []byte(text), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func ensureDirGitignore(dir, body string) error {
	path := filepath.Join(dir, ".gitignore")
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return spec.WriteFileAtomic(path, []byte(body), 0o644)
}

// acceptancePrompt builds the reviewer instruction. It grounds findings in
// specific criteria and asks for one final verdict line.
func acceptancePrompt(st spec.Store, s spec.Spec, diff string, changed []string, verifyOutcome string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `You are independently reviewing whether an implementation meets a
specification's acceptance criteria in this repository. You did not write
this code; judge it skeptically and only from the evidence below.

## Spec %s — %s

%s

## Changed files

%s

## Verification outcome

%s
`, s.ID(), s.Title(), strings.TrimSpace(s.Body), strings.Join(changed, "\n"), verifyOutcome)
	if diff != "" {
		b.WriteString("\n## Diff\n\n```diff\n" + diff + "\n```\n\n")
	} else {
		b.WriteString("\n(No diff was available; judge from the criteria and verification only, and prefer unsatisfiable over guessing.)\n\n")
	}
	b.WriteString(`## Output contract

For each acceptance criterion, state briefly whether the evidence satisfies it,
and cite the criterion. If a criterion cannot be verified from the evidence
(no test, manual step, or the evidence predates the work), say so explicitly.

End your reply with exactly one verdict line:
acceptance: satisfied
acceptance: unsatisfiable
acceptance: failed
`)
	return b.String()
}

// runAcceptanceReview reviews one implemented spec and records the verdict.
// A reviewer or agent failure is reported but never panics; the returned
// result always carries a verdict (failed on inconclusive outcomes).
func runAcceptanceReview(st spec.Store, cfg config.Config, ag *agent.Agent, s spec.Spec, diff string, changed []string, verifyOutcome string) acceptanceResult {
	res := acceptanceResult{Spec: s, Agent: ag.Name}
	prompt := acceptancePrompt(st, s, diff, changed, verifyOutcome)
	output, err := ag.Run(prompt, st.Root, cfg.AgentTimeout)
	if err != nil {
		res.Verdict = acceptanceFailed
		res.Detail = "review agent failed: " + err.Error()
	} else if v, ok := parseAcceptanceVerdict(output); ok {
		res.Verdict = v
	} else {
		res.Verdict = acceptanceFailed
		res.Detail = "reviewer gave no acceptance verdict"
	}
	reportText := output
	if output == "" {
		reportText = res.Detail
	}
	if path, werr := writeAcceptanceReport(st.Root, s.ID(), reportText); werr == nil {
		res.Report = repo.RelSlash(st.Root, path)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if err := repo.SetSpecMeta(&s, map[string][]string{
		metaAcceptance:      {res.Verdict},
		metaAcceptanceAt:    {now},
		metaAcceptanceAgent: {ag.Name},
	}); err != nil && res.Detail == "" {
		res.Detail = err.Error()
	}
	return res
}

// AcceptanceOptions holds the apply choices that affect the post-apply review.
type AcceptanceOptions struct {
	NoReview bool
	Yes      bool
}

// MaybeAcceptanceReview runs the post-apply pass for the just-implemented
// specs according to policy. Returns results for reporting. It never blocks
// the apply: missing agents and skips are notes, not errors.
func MaybeAcceptanceReview(in io.Reader, out, errOut io.Writer, st spec.Store, cfg config.Config, targets []spec.Spec, changedFor func(string) []string, verifyOutcome string, opts AcceptanceOptions) []acceptanceResult {
	if opts.NoReview || cfg.AcceptanceReview == "off" {
		return nil
	}
	var implemented []spec.Spec
	for _, s := range targets {
		if cur := st.Get(s.ID()); cur != nil && cur.Status() == "implemented" {
			implemented = append(implemented, *cur)
		}
	}
	if len(implemented) == 0 {
		return nil
	}
	ag, err := agent.ResolveFor(cfg, config.ReviewAgent)
	if err != nil {
		fmt.Fprintf(errOut, "acceptance review skipped: %v\n", err)
		return nil
	}
	if ag == nil {
		fmt.Fprintln(errOut, "acceptance review skipped: no review agent configured")
		return nil
	}
	if cfg.AcceptanceReview == "ask" && !opts.Yes {
		if !cli.StdinIsTerminal() {
			fmt.Fprintln(errOut, "acceptance review skipped: not interactive (set acceptance_review: auto)")
			return nil
		}
		fmt.Fprintf(out, "Review acceptance criteria for %d spec(s) via %s? [y/N] ", len(implemented), ag.Name)
		answer, _ := bufio.NewReader(in).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
			return nil
		}
	}
	diff := ""
	if d, derr := collectGitDiff(st.Root, diffSelection{}, true); derr == nil {
		diff, _ = truncateReviewDiff(d.patch)
	}
	var results []acceptanceResult
	for _, s := range implemented {
		fmt.Fprintf(out, "Reviewing acceptance criteria for %s via %s…\n", s.ID(), ag.Name)
		res := runAcceptanceReview(st, cfg, ag, s, diff, changedFor(s.ID()), verifyOutcome)
		printAcceptanceResult(out, res)
		results = append(results, res)
	}
	return results
}

func printAcceptanceResult(out io.Writer, res acceptanceResult) {
	fmt.Fprintf(out, "acceptance: %s  %s\n", res.Verdict, res.Spec.ID())
	if res.Report != "" {
		fmt.Fprintf(out, "  evidence: %s\n", res.Report)
	}
	if res.Detail != "" {
		fmt.Fprintf(out, "  %s\n", res.Detail)
	}
}

type acceptanceJSON struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Verdict      string `json:"verdict"`
	Agent        string `json:"agent"`
	Report       string `json:"report"`
	Verification string `json:"verification,omitempty"`
	Source       string `json:"source"`
	Detail       string `json:"detail,omitempty"`
}

// CmdAcceptance reviews named implemented specs against the working tree (or
// commits since --base). Exits non-zero when any verdict is not satisfied.
func CmdAcceptance(in io.Reader, out, errOut io.Writer, args []string) error {
	base, asJSON := "", false
	var ids []string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--json":
			asJSON = true
		case args[i] == "--base" || strings.HasPrefix(args[i], "--base="):
			if base != "" {
				return fmt.Errorf("--base may only be specified once")
			}
			if args[i] == "--base" {
				i++
				if i >= len(args) {
					return fmt.Errorf("--base requires a ref")
				}
				base = args[i]
			} else {
				base = strings.TrimPrefix(args[i], "--base=")
			}
		case strings.HasPrefix(args[i], "--"):
			return fmt.Errorf("unknown flag %s", args[i])
		default:
			ids = append(ids, args[i])
		}
	}
	if len(ids) == 0 {
		return fmt.Errorf("usage: spec acceptance [--base <ref>] [--json] <id>...")
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	ag, err := agent.ResolveFor(cfg, config.ReviewAgent)
	if err != nil {
		return err
	}
	if ag == nil {
		return fmt.Errorf("spec acceptance needs an LLM agent (set review_agent/review_agent_cmd or agent/agent_cmd in .spec/config.yml)")
	}
	d, err := collectGitDiff(st.Root, diffSelection{base: base}, true)
	if err != nil {
		return fmt.Errorf("could not collect the diff: %w", err)
	}
	diff, _ := truncateReviewDiff(d.patch)
	var changed []string
	for _, p := range d.paths {
		changed = append(changed, p.path)
	}
	verifyOutcome := "verification not run for this on-demand review"
	var results []acceptanceResult
	failed := 0
	for _, id := range ids {
		s := st.Get(id)
		if s == nil {
			return fmt.Errorf("no spec with id %s", id)
		}
		if s.Status() != "implemented" {
			return fmt.Errorf("%s is %s — acceptance review targets implemented specs", id, s.Status())
		}
		progress := out
		if asJSON {
			progress = errOut
		}
		fmt.Fprintf(progress, "Reviewing acceptance criteria for %s via %s…\n", id, ag.Name)
		res := runAcceptanceReview(st, cfg, ag, *s, diff, changed, verifyOutcome)
		if res.Verdict != acceptanceSatisfied {
			failed++
		}
		results = append(results, res)
		if !asJSON {
			printAcceptanceResult(out, res)
		}
	}
	if asJSON {
		type obj struct {
			Base    string           `json:"base"`
			Source  string           `json:"source"`
			Results []acceptanceJSON `json:"results"`
		}
		o := obj{Base: base, Source: "working tree", Results: []acceptanceJSON{}}
		if base != "" {
			o.Source = "commits since " + base
		}
		for _, res := range results {
			o.Results = append(o.Results, acceptanceJSON{
				ID: res.Spec.ID(), Title: res.Spec.Title(), Verdict: res.Verdict,
				Agent: res.Agent, Report: res.Report, Detail: res.Detail,
				Verification: "", Source: o.Source,
			})
		}
		if err := repo.WriteJSON(out, o); err != nil {
			return err
		}
	}
	if failed > 0 {
		return &cli.ExitCodeError{Code: 1}
	}
	return nil
}

// SortedChanged is a small helper for deterministic evidence lists.
func SortedChanged(in []string) []string {
	out := append([]string{}, in...)
	sort.Strings(out)
	return out
}
