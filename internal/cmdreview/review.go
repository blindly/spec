package cmdreview

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

func reviewOpFailure(format string, args ...any) error {
	return &cli.ExitCodeError{Code: 2, Err: fmt.Errorf(format, args...)}
}

// PatternIndex returns the contents of .spec/patterns/README.md, trimmed,
// or "" when the repo has no pattern index.
func PatternIndex(root string) string {
	b, err := os.ReadFile(filepath.Join(root, repo.ConfigDir, "patterns", "README.md"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// reviewFileBudget caps one file's diff section; larger sections are
// truncated with a visible marker disclosed to the reviewer.
const reviewFileBudget = 64 * 1024

type reviewDiff struct {
	diff      string
	files     []string
	truncated []string
	source    string
}

type reviewScope struct {
	specs     []spec.Spec
	inferred  bool
	uncovered []string
}

func CmdReview(in io.Reader, out, errOut io.Writer, args []string) error {
	var opts ReviewOpts
	var ids []string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--staged":
			opts.staged = true
		case args[i] == "--base":
			if i+1 >= len(args) {
				return fmt.Errorf("usage: spec review [--staged|--base <ref>] [id...]")
			}
			i++
			opts.base = args[i]
		case strings.HasPrefix(args[i], "--base="):
			opts.base = strings.TrimPrefix(args[i], "--base=")
		case strings.HasPrefix(args[i], "--"):
			return fmt.Errorf("unknown flag %s", args[i])
		default:
			ids = append(ids, args[i])
		}
	}
	if opts.staged && opts.base != "" {
		return fmt.Errorf("--staged and --base are mutually exclusive")
	}

	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	result, err := ReviewChanges(out, errOut, st, ids, opts)
	if err != nil {
		return err
	}
	if result.Findings {
		return &cli.ExitCodeError{Code: 1}
	}
	return nil
}

type ReviewOpts struct {
	staged         bool
	base           string
	Print          bool
	SkipEmpty      bool // flow treats an empty working tree as a successful skip
	SeverityFormat bool // flow severity mode uses a strict report format
}

// ReviewResult describes a saved review. The zero result also represents a
// preview or empty-tree skip, neither of which writes a report.
type ReviewResult struct {
	ReportPath string
	Findings   bool // includes absent or invalid verdicts
}

// ReviewChanges returns completed findings separately from operational errors.
func ReviewChanges(out, errOut io.Writer, st spec.Store, ids []string, opts ReviewOpts) (ReviewResult, error) {
	cfg := config.LoadConfig(st.Root)
	rd, err := collectReviewDiff(st.Root, opts.staged, opts.base)
	if err != nil {
		if !opts.Print {
			return ReviewResult{}, reviewOpFailure("could not collect the diff: %v", err)
		}
		fmt.Fprintf(errOut, "review preview: could not collect the current diff: %v\n", err)
		rd = reviewDiff{source: "working tree", diff: "[Current diff unavailable.]"}
	}
	if strings.TrimSpace(rd.diff) == "" {
		switch {
		case opts.SkipEmpty:
			fmt.Fprintln(out, "review: skipped (nothing to review)")
			return ReviewResult{}, nil
		case opts.Print:
			rd.diff = "[No current diff; collected after the preceding stages.]"
		default:
			return ReviewResult{}, reviewOpFailure("no changes to review — the %s is empty", rd.source)
		}
	}

	scope, err := selectReviewSpecs(st, ids, rd.files)
	if err != nil {
		return ReviewResult{}, err
	}

	if opts.Print {
		fmt.Fprintf(out, "# ---- review prompt for %s ----\n\n%s\n\n", strings.Join(ids, ", "), reviewPrompt(st, cfg, rd, scope, opts.SeverityFormat))
		return ReviewResult{}, nil
	}

	ag, err := agent.ResolveFor(cfg, config.ReviewAgent)
	if err != nil {
		return ReviewResult{}, err
	}
	if ag == nil {
		return ReviewResult{}, reviewOpFailure("spec review needs an LLM agent (set agent/agent_cmd or review_agent/review_agent_cmd in .spec/config.yml)")
	}

	printReviewScope(out, rd, scope, ag)
	output, err := ag.Run(reviewPrompt(st, cfg, rd, scope, opts.SeverityFormat), st.Root, cfg.AgentTimeout)
	if err != nil {
		return ReviewResult{}, reviewOpFailure("review agent failed: %v", err)
	}
	reportPath, err := writeReviewReport(st.Root, rd, scope, ag, output)
	if err != nil {
		return ReviewResult{}, reviewOpFailure("could not write review report: %v", err)
	}
	fmt.Fprintf(out, "Review report: %s\n", reportPath)

	var clean, ok bool
	if opts.SeverityFormat {
		clean, ok = finalReviewVerdict(reviewOutputLines(output))
	} else {
		clean, ok = parseReviewVerdict(output)
	}
	verdict := "findings"
	if clean {
		verdict = "clean"
	}
	fmt.Fprintf(out, "verdict: %s\n", verdict)
	if !ok {
		if opts.SeverityFormat {
			fmt.Fprintln(errOut, "warning: reviewer gave no unambiguous final verdict line — treating as findings")
		} else {
			fmt.Fprintln(errOut, "warning: reviewer gave no verdict line — treating as findings")
		}
	}
	return ReviewResult{ReportPath: reportPath, Findings: !clean}, nil
}

// collectReviewDiff gathers the unified diff for the selected source plus
// the changed file list, truncating oversized per-file sections.
func collectReviewDiff(root string, staged bool, base string) (reviewDiff, error) {
	d, err := collectGitDiff(root, diffSelection{staged: staged, base: base}, true)
	if err != nil {
		return reviewDiff{}, err
	}
	rd := reviewDiff{source: "working tree (staged, unstaged, and untracked changes)"}
	switch {
	case base != "":
		rd.source = "commits since " + base
	case staged:
		rd.source = "staged changes"
	}
	for _, p := range d.paths {
		rd.files = append(rd.files, p.path)
	}
	rd.diff, rd.truncated = truncateReviewDiff(d.patch)
	return rd, nil
}

// truncateReviewDiff caps each per-file section of a unified diff at
// reviewFileBudget bytes, returning the truncated file list for disclosure.
func truncateReviewDiff(diff string) (string, []string) {
	const sep = "diff --git "
	sections := strings.Split(diff, sep)
	if len(sections) <= 1 {
		return diff, nil
	}
	var b strings.Builder
	var truncated []string
	b.WriteString(sections[0]) // preamble, normally empty
	for _, section := range sections[1:] {
		if len(section) <= reviewFileBudget {
			b.WriteString(sep + section)
			continue
		}
		name := section
		if i := strings.IndexByte(section, ' '); i >= 0 {
			name = section[:i]
		}
		cut := section[:reviewFileBudget]
		if i := strings.LastIndexByte(cut, '\n'); i >= 0 {
			cut = cut[:i+1] // end on a line boundary
		}
		b.WriteString(sep + cut)
		fmt.Fprintf(&b, "[spec review: file diff truncated at %d bytes — the file continues beyond this point]\n\n", reviewFileBudget)
		truncated = append(truncated, strings.TrimPrefix(name, "a/"))
	}
	return b.String(), truncated
}

// selectReviewSpecs resolves explicit ids or infers specs from covers:
// overlap with the changed files.
func selectReviewSpecs(st spec.Store, ids, files []string) (reviewScope, error) {
	var scope reviewScope
	if len(ids) > 0 {
		for _, id := range ids {
			s := st.Get(id)
			if s == nil {
				return scope, reviewOpFailure("unknown spec %s", id)
			}
			scope.specs = append(scope.specs, *s)
		}
		return scope, nil
	}
	scope.inferred = true
	matched := map[string]bool{}
	coveredFile := map[string]bool{}
	for _, s := range st.Specs() {
		if s.Archived || s.Status() == "deprecated" || s.Status() == "rejected" {
			continue
		}
		covers := s.Field("covers")
		if len(covers) == 0 {
			continue
		}
		for _, f := range files {
			if git.CoveredBy(covers, f) {
				coveredFile[f] = true
				if !matched[s.ID()] {
					matched[s.ID()] = true
					spec := s
					scope.specs = append(scope.specs, spec)
				}
			}
		}
	}
	for _, f := range files {
		if coveredFile[f] || isProcessArtifact(f) {
			continue
		}
		scope.uncovered = append(scope.uncovered, f)
	}
	sort.Slice(scope.specs, func(i, j int) bool { return scope.specs[i].ID() < scope.specs[j].ID() })
	if len(scope.specs) == 0 {
		return scope, reviewOpFailure("no active spec covers any changed file — name specs explicitly: spec review <id...>")
	}
	return scope, nil
}

// isProcessArtifact filters spec workflow files out of the uncovered
// report: they are never covers: entries, so reporting them is noise.
func isProcessArtifact(rel string) bool {
	rel = filepath.ToSlash(rel)
	return strings.HasPrefix(rel, repo.SpecDir+"/") || strings.HasPrefix(rel, repo.ConfigDir+"/")
}

func printReviewScope(out io.Writer, rd reviewDiff, scope reviewScope, ag *agent.Agent) {
	fmt.Fprintf(out, "Reviewing %s — %d file(s) — via %s\n", rd.source, len(rd.files), ag.Name)
	var ids []string
	for _, s := range scope.specs {
		ids = append(ids, s.ID())
	}
	if scope.inferred {
		fmt.Fprintf(out, "Specs: %s (inferred from covers:)\n", strings.Join(ids, ", "))
	} else {
		fmt.Fprintf(out, "Specs: %s\n", strings.Join(ids, ", "))
	}
	if len(scope.uncovered) > 0 {
		fmt.Fprintf(out, "Uncovered changes: %s — no active spec covers these; review grounding is weaker for them\n", strings.Join(scope.uncovered, ", "))
	}
	if len(rd.truncated) > 0 {
		fmt.Fprintf(out, "Truncated: %s — diff sections exceeded the per-file budget\n", strings.Join(rd.truncated, ", "))
	}
	fmt.Fprintln(out)
}

// writeReviewReport persists the completed review as the handoff artifact
// consumed by follow-up harnesses. It returns the repo-relative report path.
func writeReviewReport(root string, rd reviewDiff, scope reviewScope, ag *agent.Agent, output string) (string, error) {
	dir := filepath.Join(root, repo.ConfigDir, "tmp")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	ignore := filepath.Join(dir, ".gitignore")
	if _, err := os.Stat(ignore); err != nil {
		if !os.IsNotExist(err) {
			return "", err
		}
		// A self-ignoring tmp dir keeps generated reports out of git status
		// without editing the repository's tracked .gitignore.
		if err := spec.WriteFileAtomic(ignore, []byte("*\n"), 0o644); err != nil {
			return "", err
		}
	}
	rel := reviewReportRelPath(scope)
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := spec.WriteFileAtomic(path, []byte(reviewReport(rd, scope, ag, output)), 0o600); err != nil {
		return "", err
	}
	return rel, nil
}

// reviewReportNameBudget keeps one path component comfortably below common
// filesystem filename limits; broad inference can select dozens of specs.
const reviewReportNameBudget = 180

func reviewReportRelPath(scope reviewScope) string {
	ids := make([]string, 0, len(scope.specs))
	for _, s := range scope.specs {
		ids = append(ids, safeReviewFilenamePart(s.ID()))
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return repo.ConfigDir + "/tmp/REVIEW_UNSCOPED.md"
	}
	joined := strings.Join(ids, "_")
	name := "REVIEW_" + joined + ".md"
	if len(name) <= reviewReportNameBudget {
		return repo.ConfigDir + "/tmp/" + name
	}
	first := ids[0]
	if len(first) > 32 {
		first = first[:32]
	}
	digest := sha256.Sum256([]byte(joined))
	name = fmt.Sprintf("REVIEW_%s_%d-specs-%x.md", first, len(ids), digest[:8])
	return repo.ConfigDir + "/tmp/" + name
}

func safeReviewFilenamePart(id string) string {
	var b strings.Builder
	for _, r := range id {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "SPEC"
	}
	return b.String()
}

const reviewOutputMarker = "\n## Reviewer output\n\n"

func reviewReport(rd reviewDiff, scope reviewScope, ag *agent.Agent, output string) string {
	var ids []string
	for _, s := range scope.specs {
		ids = append(ids, s.ID())
	}
	specs := strings.Join(ids, ", ")
	if scope.inferred {
		specs += " (inferred from covers:)"
	}
	var b strings.Builder
	b.WriteString("# spec review report\n\n")
	fmt.Fprintf(&b, "- Source: %s\n", rd.source)
	fmt.Fprintf(&b, "- Agent: %s\n", ag.Name)
	fmt.Fprintf(&b, "- Specs: %s\n", specs)
	fmt.Fprintf(&b, "- Files: %s\n", strings.Join(rd.files, ", "))
	if len(scope.uncovered) > 0 {
		fmt.Fprintf(&b, "- Uncovered changes: %s\n", strings.Join(scope.uncovered, ", "))
	}
	if len(rd.truncated) > 0 {
		fmt.Fprintf(&b, "- Truncated diffs: %s\n", strings.Join(rd.truncated, ", "))
	}
	b.WriteString(reviewOutputMarker)
	b.WriteString(output)
	return b.String()
}

func reviewPrompt(st spec.Store, cfg config.Config, rd reviewDiff, scope reviewScope, severityFormat bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, `You are reviewing %s in this repository. Your job is to find
real problems in the changes, grounded in what the project says the code
must do — the specifications below — and in the project's pattern
conventions. This is an adversarial review, not a summary.

Ground every finding in the diff, a spec requirement or acceptance
criterion, or a project pattern. Cite the criterion, requirement, pattern,
or convention each finding refers to. If you suspect a problem but cannot
ground it, say so explicitly rather than inventing confidence.

## Changed files

%s

`, rd.source, strings.Join(rd.files, "\n"))
	if len(scope.uncovered) > 0 {
		fmt.Fprintf(&b, "These changed files are not covered by any active spec — judge them on general correctness only:\n%s\n\n", strings.Join(scope.uncovered, ", "))
	}
	if len(rd.truncated) > 0 {
		fmt.Fprintf(&b, "WARNING: the diff sections for these files were truncated — hedge findings that depend on their unseen portions:\n%s\n\n", strings.Join(rd.truncated, ", "))
	}
	b.WriteString("## Diff\n\n```diff\n" + rd.diff + "\n```\n\n")
	for _, s := range scope.specs {
		fmt.Fprintf(&b, "## Spec %s — %s (status: %s)\n\n%s\n\n", s.ID(), s.Title(), s.Status(), strings.TrimSpace(s.Body))
	}
	if index := PatternIndex(st.Root); index != "" {
		fmt.Fprintf(&b, "## Project pattern index (.spec/patterns/README.md)\n\n%s\n\nIf any indexed pattern is relevant to these changes, read the pattern file under .spec/patterns/ when your environment permits and check the changes against it.\n\n", index)
	}
	b.WriteString(`## Output contract

For each finding:

### <severity: high|medium|low> — <file:line> — <short title>
reference: <acceptance criterion, requirement, pattern, or convention>
<what is wrong and why it matters>

After all findings, end your reply with exactly one verdict line:
verdict: clean
or
verdict: findings
`)
	if severityFormat {
		b.WriteString(`
Flow's severity gate needs a flat findings list. Use the exact headings
above with a lowercase severity and a plain file:line location. Under each
heading, give the reference and one plain-text explanation paragraph, not a
list, code block, or additional heading. For a findings verdict do not add
a preamble or summary. Report all findings and end with a single verdict.
`)
	}
	if repo.LoadRole(st.Root) != "" {
		b.WriteString("\n" + repo.RepoContext(st, 50))
	}
	return b.String()
}

var reviewVerdictLine = regexp.MustCompile(`(?im)^\s*verdict:\s*(clean|findings)\s*$`)

// parseReviewVerdict scans for the verdict line, taking the last match so
// an agent that restates its verdict mid-output is judged by its final one.
func parseReviewVerdict(output string) (clean, ok bool) {
	matches := reviewVerdictLine.FindAllStringSubmatch(output, -1)
	if len(matches) == 0 {
		return false, false
	}
	last := matches[len(matches)-1]
	return strings.EqualFold(last[1], "clean"), true
}
