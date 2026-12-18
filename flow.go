package main

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strings"
)

type flowStage string

const (
	flowRefine flowStage = "refine"
	flowAccept flowStage = "accept"
	flowApply  flowStage = "apply"
	flowReview flowStage = "review"
)

var flowStages = []flowStage{flowRefine, flowAccept, flowApply, flowReview}

type flowOpts struct {
	from, to              flowStage
	yes, print, force     bool
	noRefine, forceRefine bool
}

func parseFlowArgs(args []string) (id string, opts flowOpts, err error) {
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
			opts.noRefine = true
		case "--force-refine":
			opts.forceRefine = true
		default:
			flag, value, inline := strings.Cut(arg, "=")
			if flag == "--from" || flag == "--to" {
				if !inline && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
					i++
					value = args[i]
				}
				stage := flowStage(value)
				if !slices.Contains(flowStages, stage) {
					return "", opts, fmt.Errorf("%s requires a stage (refine, accept, apply, review), got %q", flag, value)
				}
				if flag == "--from" {
					opts.from = stage
				} else {
					opts.to = stage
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
	if opts.from != "" && opts.to != "" && slices.Index(flowStages, opts.from) > slices.Index(flowStages, opts.to) {
		return "", opts, fmt.Errorf("--from %s is after --to %s", opts.from, opts.to)
	}
	return id, opts, nil
}

func flowTarget(st Store, cfg Config, id string, allowDeferred bool) (*Spec, error) {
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

func planFlow(s Spec, opts flowOpts, needsRefine bool) []flowStage {
	first, last := 0, len(flowStages)-1
	switch s.Status() {
	case "accepted":
		first = slices.Index(flowStages, flowApply)
	case "implemented":
		first = slices.Index(flowStages, flowReview)
	}
	if opts.from != "" {
		first = slices.Index(flowStages, opts.from)
	}
	if opts.to != "" {
		last = slices.Index(flowStages, opts.to)
	}
	var plan []flowStage
	for i := first; i <= last; i++ {
		stage := flowStages[i]
		if stage == flowRefine && (opts.noRefine || !needsRefine || s.Status() == "accepted" || s.Status() == "implemented") {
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
func flowReadinessIssue(st Store, cfg Config, s Spec) string {
	if len(unresolvedPlaceholders(s.Body)) > 0 {
		return "unresolved template placeholders"
	}
	if !slices.Contains(cfg.PreAcceptSkills, "spec-ready") && !slices.Contains(cfg.PreApplySkills, "spec-ready") {
		return ""
	}
	for _, section := range requiredSectionsFor(st.Root, s.Type()) {
		if _, found := specSectionBody(s.Body, section); !found {
			return fmt.Sprintf("missing section %q", section)
		}
	}
	switch s.Type() {
	case "feature":
		if len(s.Field("covers")) == 0 {
			return "missing covers: declaration"
		}
		text, _ := specSectionBody(s.Body, "Acceptance Criteria")
		if _, count := uncheckedCriteria(text); count == 0 {
			return "missing checkbox acceptance criteria"
		}
		refs := reqPattern.FindAllString(s.Body, -1)
		if len(refs) > 0 {
			defined := map[string]bool{}
			for _, project := range st.Specs() {
				if project.Type() == "project" {
					for _, req := range reqPattern.FindAllString(project.Body, -1) {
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
		text, _ := specSectionBody(s.Body, "Spec Impact")
		if strings.TrimSpace(text) == "" {
			return "missing Spec Impact content"
		}
	}
	return ""
}

func cmdFlow(in io.Reader, out, errOut io.Writer, args []string) error {
	id, opts, err := parseFlowArgs(args)
	if err != nil {
		return err
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	s, err := flowTarget(st, cfg, id, opts.force)
	if err != nil {
		return err
	}
	id = s.ID()
	plan := planFlow(*s, opts, true)
	if slices.Contains(plan, flowRefine) {
		reason := flowReadinessIssue(st, cfg, *s)
		switch {
		case opts.forceRefine:
			reason = "--force-refine"
		case reason != "":
			ag, err := resolveAgentFor(cfg, designAgent)
			if ag == nil && err == nil && !opts.print {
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
		role := map[flowStage]string{flowRefine: "design", flowAccept: "—", flowApply: "implementation", flowReview: "review"}[stage]
		agents = append(agents, role)
	}
	fmt.Fprintf(out, "Plan: %s (agents: %s)\n", strings.Join(stages, " → "), strings.Join(agents, ", "))
	if slices.Contains(plan, flowApply) {
		if cfg.AcceptanceReview != "off" {
			fmt.Fprintln(out, "Apply includes configured acceptance review (no separate confirmation).")
		}
		if cfg.DriftReview != "none" {
			fmt.Fprintln(out, "Apply includes drift review; any suggested spec rewrites are applied without a separate confirmation.")
		}
	}
	if opts.print {
		return printFlow(st, cfg, *s, plan, out, errOut)
	}
	if !opts.yes {
		if !stdinIsTerminal() {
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

func runFlowStage(st Store, id string, stage flowStage, opts flowOpts, in io.Reader, out, errOut io.Writer) error {
	cfg := loadConfig(st.Root)
	s, err := flowTarget(st, cfg, id, opts.force)
	if err != nil {
		return err
	}
	ids := []string{id}
	switch stage {
	case flowRefine:
		if s.Status() == "accepted" || s.Status() == "implemented" || (!opts.forceRefine && flowReadinessIssue(st, cfg, *s) == "") {
			fmt.Fprintln(out, "refine: skipped (no longer needed)")
			return nil
		}
		if err := refine(out, errOut, id, false); err != nil {
			return err
		}
		if fresh := st.Get(id); fresh != nil {
			if issue := flowReadinessIssue(st, loadConfig(st.Root), *fresh); issue != "" {
				fmt.Fprintf(out, "refine: %s still has %s; downstream gates will check it\n", id, issue)
			}
		}
	case flowAccept:
		return cmdAccept(out, errOut, ids)
	case flowApply:
		return cmdApply(in, out, errOut, ids, applyOpts{Yes: true, flow: true, allowDeferred: opts.force})
	case flowReview:
		return reviewChanges(out, errOut, st, ids, reviewOpts{skipEmpty: true, findingsError: true})
	}
	return nil
}

func printFlow(st Store, cfg Config, s Spec, plan []flowStage, out, errOut io.Writer) error {
	fmt.Fprintln(out, "Preview uses the current spec and diff. Hooks and post-apply reviews are not run; their results can change later prompts.")
	specWillChange := false
	for _, stage := range plan {
		switch stage {
		case flowRefine:
			prompt := buildRefinePrompt(st, cfg, s)
			fmt.Fprintf(out, "# ---- refine prompt for %s ----\n\n%s\n\n", s.ID(), prompt)
		case flowAccept:
			fmt.Fprintln(out, "accept: no agent prompt (checks and status transition)")
			specWillChange = true
		case flowApply:
			printApplyPrompt(out, st, s, applyVerifyNote(st, cfg), applyOpts{flow: true})
			specWillChange = true
		case flowReview:
			if err := reviewChanges(out, errOut, st, []string{s.ID()}, reviewOpts{print: true, skipEmpty: !specWillChange}); err != nil {
				return fmt.Errorf("failed at review: %v", err)
			}
		}
	}
	return nil
}

const flowImplementationComplete = "SPEC-IMPLEMENTATION: complete"

func flowApplyPrompt(st Store, s Spec, verifyNote string) string {
	return applyPromptWithCompletion(st, s, verifyNote, `- Leave the target spec's frontmatter status unchanged. spec flow will mark it
  implemented only after verification succeeds. Do not commit your changes.
- If and only if implementation is complete, end your final message with:
  `+flowImplementationComplete)
}

// flow owns the implemented transition so an interrupted or failed verify
// cannot make the next invocation skip apply. The working-tree edits stay in
// place for the next run; no extra flow state is needed.
func flowApplyOutcome(st Store, cfg Config, before Spec, output string, runErr error, opts applyOpts, out, errOut io.Writer) (string, bool) {
	id := before.ID()
	s := st.Get(id)
	// Existing custom apply wrappers may still mark the spec implemented.
	// Treat that as their completion signal, but put verification before the
	// durable transition just as for a prompt-following agent.
	marked := s != nil && !s.Archived && s.Status() == "implemented"
	if marked {
		if err := setSpecMeta(s, map[string][]string{"status": {before.Status()}}); err != nil {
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
	if err := setSpecMeta(fresh, map[string][]string{"status": {"implemented"}}); err != nil {
		return "could not mark implemented: " + err.Error(), false
	}
	return "implemented", true
}
