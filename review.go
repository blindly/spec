package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// exitCodeError carries a process exit code through the command error
// channel. err nil means a nonzero exit without an error message — the
// command already printed its outcome (review findings).
type exitCodeError struct {
	code int
	err  error
}

func (e *exitCodeError) Error() string {
	if e.err != nil {
		return e.err.Error()
	}
	return ""
}

func (e *exitCodeError) Unwrap() error { return e.err }

func reviewOpFailure(format string, args ...any) error {
	return &exitCodeError{code: 2, err: fmt.Errorf(format, args...)}
}

// patternIndex returns the contents of .spec/patterns/README.md, trimmed,
// or "" when the repo has no pattern index.
func patternIndex(root string) string {
	b, err := os.ReadFile(filepath.Join(root, configDir, "patterns", "README.md"))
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
	specs     []Spec
	inferred  bool
	uncovered []string
}

func cmdReview(in io.Reader, out, errOut io.Writer, args []string) error {
	var opts reviewOpts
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

	st, err := mustStore()
	if err != nil {
		return err
	}
	return reviewChanges(out, errOut, st, ids, opts)
}

type reviewOpts struct {
	staged        bool
	base          string
	print         bool
	skipEmpty     bool // flow treats an empty working tree as a successful skip
	findingsError bool // flow needs an explicit failure cause
}

func reviewChanges(out, errOut io.Writer, st Store, ids []string, opts reviewOpts) error {
	cfg := loadConfig(st.Root)
	rd, err := collectReviewDiff(st.Root, opts.staged, opts.base)
	if err != nil {
		if !opts.print {
			return reviewOpFailure("could not collect the diff: %v", err)
		}
		fmt.Fprintf(errOut, "review preview: could not collect the current diff: %v\n", err)
		rd = reviewDiff{source: "working tree", diff: "[Current diff unavailable.]"}
	}
	if strings.TrimSpace(rd.diff) == "" {
		switch {
		case opts.skipEmpty:
			fmt.Fprintln(out, "review: skipped (nothing to review)")
			return nil
		case opts.print:
			rd.diff = "[No current diff; collected after the preceding stages.]"
		default:
			return reviewOpFailure("no changes to review — the %s is empty", rd.source)
		}
	}

	scope, err := selectReviewSpecs(st, ids, rd.files)
	if err != nil {
		return err
	}

	if opts.print {
		fmt.Fprintf(out, "# ---- review prompt for %s ----\n\n%s\n\n", strings.Join(ids, ", "), reviewPrompt(st, cfg, rd, scope))
		return nil
	}

	ag, err := resolveAgentFor(cfg, reviewAgent)
	if err != nil {
		return err
	}
	if ag == nil {
		return reviewOpFailure("spec review needs an LLM agent (set agent/agent_cmd or review_agent/review_agent_cmd in .spec/config.yml)")
	}

	printReviewScope(out, rd, scope, ag)
	output, err := ag.Run(reviewPrompt(st, cfg, rd, scope), st.Root, cfg.AgentTimeout)
	if err != nil {
		return reviewOpFailure("review agent failed: %v", err)
	}
	reportPath, err := writeReviewReport(st.Root, rd, scope, ag, output)
	if err != nil {
		return reviewOpFailure("could not write review report: %v", err)
	}
	fmt.Fprintf(out, "Review report: %s\n", reportPath)

	clean, ok := parseReviewVerdict(output)
	verdict := "findings"
	if clean {
		verdict = "clean"
	}
	fmt.Fprintf(out, "verdict: %s\n", verdict)
	if !ok {
		fmt.Fprintln(errOut, "warning: reviewer gave no verdict line — treating as findings")
	}
	if clean {
		return nil
	}
	if opts.findingsError {
		return fmt.Errorf("findings (see %s)", reportPath)
	}
	return &exitCodeError{code: 1}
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
func selectReviewSpecs(st Store, ids, files []string) (reviewScope, error) {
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
			if coveredBy(covers, f) {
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
	return strings.HasPrefix(rel, specDir+"/") || strings.HasPrefix(rel, configDir+"/")
}

func printReviewScope(out io.Writer, rd reviewDiff, scope reviewScope, ag *agent) {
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
func writeReviewReport(root string, rd reviewDiff, scope reviewScope, ag *agent, output string) (string, error) {
	dir := filepath.Join(root, configDir, "tmp")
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
		if err := writeFileAtomic(ignore, []byte("*\n"), 0o644); err != nil {
			return "", err
		}
	}
	rel := reviewReportRelPath(scope)
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := writeFileAtomic(path, []byte(reviewReport(rd, scope, ag, output)), 0o600); err != nil {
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
		return configDir + "/tmp/REVIEW_UNSCOPED.md"
	}
	joined := strings.Join(ids, "_")
	name := "REVIEW_" + joined + ".md"
	if len(name) <= reviewReportNameBudget {
		return configDir + "/tmp/" + name
	}
	first := ids[0]
	if len(first) > 32 {
		first = first[:32]
	}
	digest := sha256.Sum256([]byte(joined))
	name = fmt.Sprintf("REVIEW_%s_%d-specs-%x.md", first, len(ids), digest[:8])
	return configDir + "/tmp/" + name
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

func reviewReport(rd reviewDiff, scope reviewScope, ag *agent, output string) string {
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
	b.WriteString("\n## Reviewer output\n\n")
	b.WriteString(output)
	return b.String()
}

func reviewPrompt(st Store, cfg Config, rd reviewDiff, scope reviewScope) string {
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
	if index := patternIndex(st.Root); index != "" {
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
	if loadRole(st.Root) != "" {
		b.WriteString("\n" + repoContext(st, 50))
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
