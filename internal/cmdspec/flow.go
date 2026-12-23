package cmdspec

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/cmdreview"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

type FlowStage string

const (
	flowRefine FlowStage = "refine"
	FlowAccept FlowStage = "accept"
	FlowApply  FlowStage = "apply"
	FlowReview FlowStage = "review"
)

var FlowStages = []FlowStage{flowRefine, FlowAccept, FlowApply, FlowReview}

const (
	ReviewFindingsStop     = "stop"
	ReviewFindingsSeverity = "severity"
)

type FlowOpts struct {
	From, To              FlowStage
	yes, print, force     bool
	NoRefine, ForceRefine bool
	reviewFindings        string
}

func ParseFlowArgs(args []string) (id string, opts FlowOpts, err error) {
	opts.reviewFindings = ReviewFindingsStop
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--yes", "-y":
			opts.yes = true
		case "--print":
			opts.print = true
		case "--force":
			opts.force = true
		case "--no-refine":
			opts.NoRefine = true
		case "--force-refine":
			opts.ForceRefine = true
		default:
			flag, value, inline := strings.Cut(arg, "=")
			if flag == "--from" || flag == "--to" || flag == "--review-findings" {
				if !inline && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
					i++
					value = args[i]
				}
				if flag == "--review-findings" {
					if value != ReviewFindingsStop && value != ReviewFindingsSeverity {
						return "", opts, fmt.Errorf("%s requires stop or severity, got %q", flag, value)
					}
					opts.reviewFindings = value
					continue
				}
				stage := FlowStage(value)
				if !slices.Contains(FlowStages, stage) {
					return "", opts, fmt.Errorf("%s requires a stage (refine, accept, apply, review), got %q", flag, value)
				}
				if flag == "--from" {
					opts.From = stage
				} else {
					opts.To = stage
				}
				continue
			}
			if strings.HasPrefix(arg, "-") {
				return "", opts, fmt.Errorf("unknown flag %s", arg)
			}
			if id != "" || arg == "" {
				return "", opts, fmt.Errorf("usage: spec flow <id> [flags] (exactly one id)")
			}
			id = arg
		}
	}
	if id == "" {
		return "", opts, fmt.Errorf("usage: spec flow <id> [flags] (exactly one id)")
	}
	if opts.From != "" && opts.To != "" && slices.Index(FlowStages, opts.From) > slices.Index(FlowStages, opts.To) {
		return "", opts, fmt.Errorf("--from %s is after --to %s", opts.From, opts.To)
	}
	return id, opts, nil
}

func flowTarget(st spec.Store, cfg config.Config, id string, allowDeferred bool) (*spec.Spec, error) {
	s := st.Get(id)
	switch {
	case s == nil:
		return nil, fmt.Errorf("no spec with id %s", id)
	case s.Archived:
		return nil, fmt.Errorf("%s is archived — run spec unarchive %s first", s.ID(), s.ID())
	case s.IsIdea():
		return nil, fmt.Errorf("%s is an idea — run spec promote %s <type> first", s.ID(), s.ID())
	case cfg.IsDone(s.Status()):
		return nil, fmt.Errorf("%s has done status %s — cannot run flow", s.ID(), s.Status())
	case s.IsDeferred() && !allowDeferred:
		return nil, fmt.Errorf("%s is deferred — run spec undefer %s or pass --force", s.ID(), s.ID())
	default:
		return s, nil
	}
}

func PlanFlow(s spec.Spec, opts FlowOpts, needsRefine bool) []FlowStage {
	first, last := 0, len(FlowStages)-1
	switch s.Status() {
	case "accepted":
		first = slices.Index(FlowStages, FlowApply)
	case "implemented":
		first = slices.Index(FlowStages, FlowReview)
	}
	if opts.From != "" {
		first = slices.Index(FlowStages, opts.From)
	}
	if opts.To != "" {
		last = slices.Index(FlowStages, opts.To)
	}
	var plan []FlowStage
	for i := first; i <= last; i++ {
		stage := FlowStages[i]
		if stage == flowRefine && (opts.NoRefine || !needsRefine || s.Status() == "accepted" || s.Status() == "implemented") {
			continue
		}
		plan = append(plan, stage)
	}
	return plan
}

// flowReadinessIssue previews target-local problems that a design agent can
// fix. Never probe arbitrary hooks: they may write files and must run only
// in their own stages. The configured spec-ready hook still has the final
// say (and may also fail on repo-wide validation).
func flowReadinessIssue(st spec.Store, cfg config.Config, s spec.Spec) string {
	if len(cmdcheck.UnresolvedPlaceholders(s.Body)) > 0 {
		return "unresolved template placeholders"
	}
	if !slices.Contains(cfg.PreAcceptSkills, "spec-ready") && !slices.Contains(cfg.PreApplySkills, "spec-ready") {
		return ""
	}
	for _, section := range repo.RequiredSectionsFor(st.Root, s.Type()) {
		if _, found := cmdcheck.SpecSectionBody(s.Body, section); !found {
			return fmt.Sprintf("missing section %q", section)
		}
	}
	switch s.Type() {
	case "feature":
		if len(s.Field("covers")) == 0 {
			return "missing covers: declaration"
		}
		text, _ := cmdcheck.SpecSectionBody(s.Body, "Acceptance Criteria")
		if _, count := cmdcheck.UncheckedCriteria(text); count == 0 {
			return "missing checkbox acceptance criteria"
		}
		refs := repo.ReqPattern.FindAllString(s.Body, -1)
		if len(refs) > 0 {
			defined := map[string]bool{}
			for _, project := range st.Specs() {
				if project.Type() == "project" {
					for _, req := range repo.ReqPattern.FindAllString(project.Body, -1) {
						defined[req] = true
					}
				}
			}
			for _, req := range refs {
				if !defined[req] {
					return "undefined requirement " + req
				}
			}
		}
	case "task":
		text, _ := cmdcheck.SpecSectionBody(s.Body, "Spec Impact")
		if strings.TrimSpace(text) == "" {
			return "missing Spec Impact content"
		}
	}
	return ""
}

func CmdFlow(in io.Reader, out, errOut io.Writer, args []string) error {
	id, opts, err := ParseFlowArgs(args)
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
	s, err := flowTarget(st, cfg, id, opts.force)
	if err != nil {
		return err
	}
	id = s.ID()
	plan := PlanFlow(*s, opts, true)
	if slices.Contains(plan, flowRefine) {
		reason := flowReadinessIssue(st, cfg, *s)
		switch {
		case opts.ForceRefine:
			reason = "--force-refine"
		case reason != "":
			ag, err := agent.ResolveFor(cfg, config.DesignAgent)
			if ag == nil && err == nil {
				fmt.Fprintf(out, "refine: skipped (%s; no design agent configured)\n", reason)
				reason = ""
			}
		}
		if reason != "" {
			fmt.Fprintf(out, "Refine %s: %s\n", id, reason)
		} else {
			plan = plan[1:]
		}
	}
	if len(plan) == 0 {
		fmt.Fprintf(out, "Plan: no remaining stages for %s within the requested bounds\n", id)
		return nil
	}
	var stages, agents []string
	for _, stage := range plan {
		stages = append(stages, string(stage))
		role := map[FlowStage]string{flowRefine: "design", FlowAccept: "—", FlowApply: "implementation", FlowReview: "review"}[stage]
		agents = append(agents, role)
	}
	fmt.Fprintf(out, "Plan: %s (agents: %s)\n", strings.Join(stages, " → "), strings.Join(agents, ", "))
	if slices.Contains(plan, FlowApply) {
		if cfg.AcceptanceReview != "off" {
			fmt.Fprintln(out, "Apply includes configured acceptance review (no separate confirmation).")
		}
		if cfg.DriftReview != "none" {
			fmt.Fprintln(out, "Apply includes drift review; any suggested spec rewrites are applied without a separate confirmation.")
		}
	}
	if opts.print {
		return printFlow(st, cfg, *s, plan, opts, out, errOut)
	}
	if !opts.yes {
		if !cli.StdinIsTerminal() {
			return fmt.Errorf("spec flow %s requires --yes when not interactive", id)
		}
		fmt.Fprintf(out, "Run this plan for %s? [y/N] ", id)
		answer, _ := bufio.NewReader(in).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
			return fmt.Errorf("aborted; no stage was run")
		}
	}
	for _, stage := range plan {
		if err := runFlowStage(st, id, stage, opts, in, out, errOut); err != nil {
			return fmt.Errorf("failed at %s: %v", stage, err)
		}
	}
	fmt.Fprintf(out, "Flow finished for %s. When ready, run: spec commit\n", id)
	return nil
}

func runFlowStage(st spec.Store, id string, stage FlowStage, opts FlowOpts, in io.Reader, out, errOut io.Writer) error {
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	s, err := flowTarget(st, cfg, id, opts.force)
	if err != nil {
		return err
	}
	ids := []string{id}
	switch stage {
	case flowRefine:
		if s.Status() == "accepted" || s.Status() == "implemented" || (!opts.ForceRefine && flowReadinessIssue(st, cfg, *s) == "") {
			fmt.Fprintln(out, "refine: skipped (no longer needed)")
			return nil
		}
		if err := Refine(out, errOut, id, false); err != nil {
			return err
		}
		if fresh := st.Get(id); fresh != nil {
			if issue := flowReadinessIssue(st, config.LoadConfig(st.Root), *fresh); issue != "" {
				fmt.Fprintf(out, "refine: %s still has %s; downstream gates will check it\n", id, issue)
			}
		}
	case FlowAccept:
		return CmdAccept(out, errOut, ids)
	case FlowApply:
		return CmdApply(in, out, errOut, ids, ApplyOpts{Yes: true, Flow: true, allowDeferred: opts.force})
	case FlowReview:
		severityGate := opts.reviewFindings == ReviewFindingsSeverity
		result, err := cmdreview.ReviewChanges(out, errOut, st, ids, cmdreview.ReviewOpts{SkipEmpty: true, SeverityFormat: severityGate})
		if err != nil {
			return err
		}
		if !result.Findings {
			// A clean verdict carrying finding headings contradicts itself —
			// fail closed rather than trust the verdict line alone.
			if severityGate && !result.SeverityClean(st.Root) {
				return fmt.Errorf("contradictory review report (see %s)", result.ReportPath)
			}
			return nil
		}
		if severityGate && result.OnlyLowFindings(st.Root) {
			fmt.Fprintln(errOut, "warning: review has only low-severity findings; continuing (--review-findings=severity)")
			return nil
		}
		return fmt.Errorf("findings (see %s)", result.ReportPath)
	}
	return nil
}

func printFlow(st spec.Store, cfg config.Config, s spec.Spec, plan []FlowStage, opts FlowOpts, out, errOut io.Writer) error {
	fmt.Fprintln(out, "Preview uses the current spec and diff. Hooks and post-apply reviews are not run; their results can change later prompts.")
	specWillChange := false
	for _, stage := range plan {
		switch stage {
		case flowRefine:
			prompt := buildRefinePrompt(st, cfg, s)
			fmt.Fprintf(out, "# ---- refine prompt for %s ----\n\n%s\n\n", s.ID(), prompt)
		case FlowAccept:
			fmt.Fprintln(out, "accept: no agent prompt (checks and status transition)")
			specWillChange = true
		case FlowApply:
			printApplyPrompt(out, st, s, applyVerifyNote(st, cfg), ApplyOpts{Flow: true})
			specWillChange = true
		case FlowReview:
			if _, err := cmdreview.ReviewChanges(out, errOut, st, []string{s.ID()}, cmdreview.ReviewOpts{Print: true, SkipEmpty: !specWillChange, SeverityFormat: opts.reviewFindings == ReviewFindingsSeverity}); err != nil {
				return fmt.Errorf("failed at review: %v", err)
			}
		}
	}
	return nil
}

const flowImplementationComplete = "SPEC-IMPLEMENTATION: complete"

func flowApplyPrompt(st spec.Store, s spec.Spec, verifyNote string) string {
	return repo.ApplyPromptWithCompletion(st, s, verifyNote, `- Leave the target spec's frontmatter status unchanged. spec flow will mark it
  implemented only after verification succeeds. Do not commit your changes.
- If and only if implementation is complete, end your final message with:
  `+flowImplementationComplete)
}

// flow owns the implemented transition so an interrupted or failed verify
// cannot make the next invocation skip apply. The working-tree edits stay in
// place for the next run; no extra flow state is needed.
func flowApplyOutcome(st spec.Store, cfg config.Config, before spec.Spec, output string, runErr error, opts ApplyOpts, out, errOut io.Writer) (string, bool) {
	id := before.ID()
	s := st.Get(id)
	// Existing custom apply wrappers may still mark the spec implemented.
	// Treat that as their completion signal, but put verification before the
	// durable transition just as for a prompt-following agent.
	marked := s != nil && !s.Archived && s.Status() == "implemented"
	if marked {
		if err := repo.SetSpecMeta(s, map[string][]string{"status": {before.Status()}}); err != nil {
			return "could not restore pre-verification status: " + err.Error(), false
		}
	}
	if runErr != nil {
		return "agent failed: " + runErr.Error(), false
	}
	if !marked && !slices.ContainsFunc(strings.Split(output, "\n"), func(line string) bool {
		return strings.TrimSpace(line) == flowImplementationComplete
	}) {
		return "not implemented: agent did not report completion", false
	}
	if _, err := flowTarget(st, cfg, id, opts.allowDeferred); err != nil {
		return err.Error(), false
	}
	if err := verifyApply(st, cfg, id, opts, out, errOut); err != nil {
		return "verify failed: " + err.Error(), false
	}
	fresh, err := flowTarget(st, cfg, id, opts.allowDeferred)
	if err != nil {
		return err.Error(), false
	}
	if !applyableStatus(*fresh) || fresh.Type() != before.Type() {
		return fmt.Sprintf("cannot mark %s implemented: target is now %s (type %s)", id, fresh.Status(), fresh.Type()), false
	}
	if err := repo.SetSpecMeta(fresh, map[string][]string{"status": {"implemented"}}); err != nil {
		return "could not mark implemented: " + err.Error(), false
	}
	return "implemented", true
}
