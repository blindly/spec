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

// emptyTreeHash is git's well-known empty tree, the diff base for
// repositories with no commits yet.
const emptyTreeHash = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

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
	staged := false
	base := ""
	var ids []string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--staged":
			staged = true
		case args[i] == "--base":
			if i+1 >= len(args) {
				return fmt.Errorf("usage: spec review [--staged|--base <ref>] [id...]")
			}
			i++
			base = args[i]
		case strings.HasPrefix(args[i], "--base="):
			base = strings.TrimPrefix(args[i], "--base=")
		case strings.HasPrefix(args[i], "--"):
			return fmt.Errorf("unknown flag %s", args[i])
		default:
			ids = append(ids, args[i])
		}
	}
	if staged && base != "" {
		return fmt.Errorf("--staged and --base are mutually exclusive")
	}

	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	if out, err := gitOut(st.Root, "rev-parse", "--is-inside-work-tree"); err != nil || strings.TrimSpace(out) != "true" {
		return reviewOpFailure("spec review requires a git repository")
	}

	rd, err := collectReviewDiff(st.Root, staged, base)
	if err != nil {
		return reviewOpFailure("could not collect the diff: %v", err)
	}
	if strings.TrimSpace(rd.diff) == "" {
		return reviewOpFailure("no changes to review — the %s is empty", rd.source)
	}

	scope, err := selectReviewSpecs(st, ids, rd.files)
	if err != nil {
		return err
	}

	ag, err := resolveAgentFor(cfg, reviewAgent)
	if err != nil {
		return err
	}
	if ag == nil {
		return reviewOpFailure("spec review needs an LLM agent (set agent/agent_cmd or review_agent/review_agent_cmd in .spec/config.yml)")
	}

	printReviewScope(out, rd, scope, ag)
	output, err := ag.run(reviewPrompt(st, cfg, rd, scope), st.Root, cfg.AgentTimeout)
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
	switch {
	case !ok:
		fmt.Fprintln(errOut, "warning: reviewer gave no verdict line — treating as findings")
		return &exitCodeError{code: 1}
	case clean:
		return nil
	default:
		return &exitCodeError{code: 1}
	}
}

// collectReviewDiff gathers the unified diff for the selected source plus
// the changed file list, truncating oversized per-file sections.
func collectReviewDiff(root string, staged bool, base string) (reviewDiff, error) {
	head, headErr := gitOut(root, "rev-parse", "--verify", "HEAD")
	hasHead := headErr == nil && strings.TrimSpace(head) != ""
	rd := reviewDiff{}
	var diffArgs, nameArgs []string
	switch {
	case base != "":
		if !hasHead {
			return rd, fmt.Errorf("--base requires at least one commit")
		}
		diffArgs = []string{"diff", base + "...HEAD"}
		rd.source = "commits since " + base
	case staged:
		diffBase := emptyTreeHash
		if hasHead {
			diffBase = "HEAD"
		}
		diffArgs = []string{"diff", "--cached", diffBase}
		rd.source = "staged changes"
	default:
		diffBase := emptyTreeHash
		if hasHead {
			diffBase = "HEAD"
		}
		diffArgs = []string{"diff", diffBase}
		rd.source = "working tree (staged, unstaged, and untracked changes)"
	}
	nameArgs = append(append([]string{}, diffArgs[:1]...), "--name-only")
	nameArgs = append(nameArgs, diffArgs[1:]...)

	diff, err := gitOut(root, diffArgs...)
	if err != nil {
		return rd, fmt.Errorf("git %s: %s", strings.Join(diffArgs, " "), strings.TrimSpace(diff))
	}
	names, err := gitOut(root, nameArgs...)
	if err != nil {
		return rd, fmt.Errorf("git %s: %s", strings.Join(nameArgs, " "), strings.TrimSpace(names))
	}
	files := splitLines(names)

	if base == "" && !staged {
		// Untracked files are part of the default working-tree review but
		// never part of a --staged index diff or a --base comparison.
		untracked, err := gitOut(root, "ls-files", "--others", "--exclude-standard")
		if err == nil {
			var extra string
			for _, f := range splitLines(untracked) {
				extra += untrackedFileDiff(root, f)
				files = append(files, f)
			}
			diff += extra
		}
	}

	rd.diff, rd.truncated = truncateReviewDiff(diff)
	rd.files = uniqueStrings(files)
	return rd, nil
}

func splitLines(s string) []string {
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// untrackedFileDiff formats one untracked file as a new-file unified diff.
// Binary files are named without content.
func untrackedFileDiff(root, rel string) string {
	header := "diff --git a/" + rel + " b/" + rel + "\nnew file mode 100644\n"
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return header + "(unreadable: " + err.Error() + ")\n\n"
	}
	probe := data
	if len(probe) > 8000 {
		probe = probe[:8000]
	}
	if strings.IndexByte(string(probe), 0) >= 0 {
		return header + "Binary files /dev/null and b/" + rel + " differ\n\n"
	}
	var b strings.Builder
	b.WriteString(header)
	b.WriteString("--- /dev/null\n+++ b/" + rel + "\n")
	lines := strings.SplitAfter(string(data), "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	fmt.Fprintf(&b, "@@ -0,0 +1,%d @@\n", len(lines))
	for _, line := range lines {
		b.WriteString("+" + line)
		if !strings.HasSuffix(line, "\n") {
			b.WriteString("\n\\ No newline at end of file\n")
		}
	}
	b.WriteString("\n")
	return b.String()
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
	fmt.Fprintf(out, "Reviewing %s — %d file(s) — via %s\n", rd.source, len(rd.files), ag.name)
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
	fmt.Fprintf(&b, "- Agent: %s\n", ag.name)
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
	if index, err := os.ReadFile(filepath.Join(st.Root, configDir, "patterns", "README.md")); err == nil {
		fmt.Fprintf(&b, "## Project pattern index (.spec/patterns/README.md)\n\n%s\n\nIf any indexed pattern is relevant to these changes, read the pattern file under .spec/patterns/ when your environment permits and check the changes against it.\n\n", strings.TrimSpace(string(index)))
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
