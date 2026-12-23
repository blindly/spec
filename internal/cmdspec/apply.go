package cmdspec

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/cmdreview"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/maintenance"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

// applyableStatus reports whether a spec is eligible for `spec apply`
// without --force: accepted/proposed projects, features, or tasks.
func applyableStatus(s spec.Spec) bool {
	t := s.Type()
	return (t == "feature" || t == "project" || t == "task") &&
		(s.Status() == "accepted" || s.Status() == "proposed")
}

type ApplyOpts struct {
	Print    bool // output prompts instead of running the agent
	Force    bool // allow explicit ids with non-applyable status
	Yes      bool // skip the confirmation for implicit (no-id) runs
	NoVerify bool // skip verify commands after an agent run
	NoReview bool // skip the post-apply drift review of other affected specs
	Worktree bool // run one explicit target in a temporary git worktree

	Flow          bool // flow owns verification and the final status transition
	allowDeferred bool // flow --force; not an apply gate override
}

func CmdApply(in io.Reader, out, errOut io.Writer, ids []string, opts ApplyOpts) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	var targets []spec.Spec
	if len(ids) == 0 {
		// implicit scope: only approved (accepted) specs, never proposed
		for _, s := range st.Specs() {
			if !s.Archived && applyableStatus(s) && s.Status() == "accepted" {
				if !opts.Force {
					if findings := cmdcheck.UnresolvedPlaceholders(s.Body); len(findings) > 0 {
						fmt.Fprintf(out, "skipping %s: %d unresolved template placeholder(s) (see spec check)\n", s.ID(), len(findings))
						continue
					}
				}
				targets = append(targets, s)
			}
		}
		if len(targets) == 0 {
			fmt.Fprintln(out, "No accepted projects, features, or tasks to apply (name proposed specs explicitly: spec apply <id>).")
			return nil
		}
	} else {
		for _, id := range ids {
			s := st.Get(id)
			if s == nil {
				return fmt.Errorf("no spec with id %s", id)
			}
			if s.Archived {
				return fmt.Errorf("%s is archived — run spec unarchive %s first", s.ID(), s.ID())
			}
			if s.IsIdea() {
				return fmt.Errorf("%s is an idea — promote it to a spec first (spec promote %s <project|feature|task|adr>)", s.ID(), s.ID())
			}
			if !applyableStatus(*s) && !opts.Force {
				return fmt.Errorf("%s is %s (type %s) — apply targets accepted/proposed projects, features, or tasks (use --force to override)", s.ID(), s.Status(), s.Type())
			}
			if findings := cmdcheck.UnresolvedPlaceholders(s.Body); len(findings) > 0 && !opts.Force {
				return fmt.Errorf("%s has unresolved template placeholder(s) — fix them or use --force:%s", s.ID(), cmdcheck.FormatPlaceholderFindings(findings))
			}
			targets = append(targets, *s)
		}
	}
	if opts.Worktree {
		if opts.Print {
			return fmt.Errorf("--worktree cannot be combined with --print")
		}
		if len(ids) != 1 || len(targets) != 1 {
			return fmt.Errorf("--worktree requires exactly one explicit project, feature, or task id")
		}
	}

	var ag *agent.Agent
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	if !opts.Print {
		var aerr error
		ag, aerr = agent.ResolveFor(cfg, config.ImplementationAgent)
		if aerr != nil {
			return aerr
		}
		if ag == nil {
			return fmt.Errorf("apply needs an LLM agent (set implementation_agent/implementation_agent_cmd or agent/agent_cmd, or use --print to output the prompts)")
		}
		// implicit scope starts agent runs nobody named — confirm first
		if len(ids) == 0 && !opts.Yes {
			if !cli.StdinIsTerminal() {
				return fmt.Errorf("spec apply with no ids would run %s on %d spec(s); pass ids or --yes when not interactive", ag.Name, len(targets))
			}
			fmt.Fprintln(out, "Specs to apply:")
			for _, s := range targets {
				fmt.Fprintf(out, "  %s  %s\n", s.ID(), s.Title())
			}
			fmt.Fprintf(out, "Apply %d spec(s) via %s? [y/N] ", len(targets), ag.Name)
			answer, _ := bufio.NewReader(in).ReadString('\n')
			if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
				return fmt.Errorf("aborted; no agent was run")
			}
		}
	}

	// Pre-apply hooks prepare the specs before prompt construction. Worktree
	// apply runs them inside the temporary worktree instead (see
	// applyInWorktree) so their edits are part of the imported diff.
	if !opts.Worktree && !opts.Print {
		if err := runPreApplyHooks(st, cfg, specIDList(targets), out, errOut); err != nil {
			return err
		}
		var err error
		targets, err = refreshApplyTargets(st, targets)
		if err != nil {
			return err
		}
		if opts.Flow {
			for _, s := range targets {
				if _, err := flowTarget(st, config.LoadConfig(st.Root), s.ID(), opts.allowDeferred); err != nil {
					return err
				}
				if !applyableStatus(s) {
					return fmt.Errorf("pre-apply hooks left %s at %s (type %s), not an apply target", s.ID(), s.Status(), s.Type())
				}
			}
		}
	}

	verifyNote := applyVerifyNote(st, cfg)
	if opts.Print {
		for _, s := range targets {
			printApplyPrompt(out, st, s, verifyNote, opts)
		}
		fmt.Fprintln(out, "# Paste the prompt(s) above into your agent CLI, or drop --print to run the configured agent directly.")
		return nil
	}

	type result struct {
		id, outcome string
		ok          bool
		changed     []string
	}
	var results []result
	var affected []string
	journalModel := ""
	if s, err := cfg.AgentSettings(config.ImplementationAgent); err == nil {
		journalModel = s.Model
	}
	for _, s := range targets {
		fmt.Fprintf(out, "Applying %s via %s…\n", s.ID(), ag.Name)
		var outcome string
		var changed []string
		var ok bool
		if opts.Worktree {
			outcome, ok, changed = applyInWorktree(st, cfg, ag, s, opts, out, errOut)
		} else {
			prompt := buildApplyPrompt(st, s, verifyNote, opts)
			snap := git.SnapshotTree(st.Root)
			start := time.Now()
			output, runErr := ag.RunLive(prompt, st.Root, cfg.AgentTimeout, out)
			end := time.Now()
			if opts.Flow {
				outcome, ok = flowApplyOutcome(st, cfg, s, output, runErr, opts, out, errOut)
			} else {
				outcome, ok = applyOutcome(st, cfg, s.ID(), runErr, opts, out, errOut)
			}
			changed = git.ChangedSince(st.Root, snap)
			recordApplyJournal(st, s.ID(), ag.Name, journalModel, prompt, start, end, false, "", changed, outcome, ok)
		}
		fmt.Fprintf(out, "\n%s: %s\n", s.ID(), outcome)
		// Standalone apply still inspects drift after failed runs. Flow stops
		// at the failed gate instead of launching a post-apply review agent.
		if ok || !opts.Flow {
			affected = append(affected, cmdreview.TrackCoverage(out, st, cfg, s.ID(), changed, ok)...)
		}
		results = append(results, result{s.ID(), outcome, ok, changed})
	}
	failed := 0
	for _, r := range results {
		if !r.ok {
			failed++
		}
	}
	if len(results) > 1 {
		fmt.Fprintln(out, "\nSummary:")
		for _, r := range results {
			fmt.Fprintf(out, "  %-10s %s\n", r.id, r.outcome)
		}
	}
	// Independent acceptance review (FEAT-108): advisory, after success and
	// before drift review. Never changes an apply outcome.
	if len(results) > 0 {
		changedByID := map[string][]string{}
		var accepted []spec.Spec
		for _, r := range results {
			if r.ok {
				changedByID[r.id] = r.changed
				if s := st.Get(r.id); s != nil {
					accepted = append(accepted, *s)
				}
			}
		}
		if len(accepted) > 0 {
			if ars := cmdreview.MaybeAcceptanceReview(in, out, errOut, st, cfg, accepted, func(id string) []string {
				return cmdreview.SortedChanged(changedByID[id])
			}, "verification passed", cmdreview.AcceptanceOptions{NoReview: opts.NoReview, Yes: opts.Yes || opts.Flow}); len(ars) > 0 {
				fmt.Fprintln(out)
			}
		}
	}
	// The drift check isn't optional: other specs covering files the run
	// changed get reviewed against the diff. Verified stamping is
	// automatic; a stale-verdict rewrite still confirms per drift
	// --review's contract (or applies under --yes/configured auto-apply).
	if !opts.NoReview && cfg.DriftReview != "none" && len(affected) > 0 {
		if g := git.Load(st.Root); g != nil {
			stale, _, _ := g.SystemDrift(st, cfg)
			want := map[string]bool{}
			for _, id := range affected {
				want[id] = true
			}
			var toReview []*git.Info
			for _, d := range stale {
				if want[d.Spec.ID()] {
					toReview = append(toReview, d)
				}
			}
			if len(toReview) > 0 {
				fmt.Fprintf(out, "\nReviewing %d spec(s) covering files this run changed…\n", len(toReview))
				if err := cmdreview.ReviewDrift(in, out, errOut, st, cfg, g, toReview, opts.Yes || cfg.DriftReview == "auto"); err != nil {
					fmt.Fprintf(errOut, "%v\n", err)
				}
			}
		}
	}
	if failed > 0 {
		if opts.Flow && len(results) == 1 {
			return errors.New(results[0].outcome)
		}
		var ids []string
		for _, r := range results {
			if !r.ok {
				ids = append(ids, r.id)
			}
		}
		return fmt.Errorf("%d of %d spec(s) not implemented: %s", failed, len(results), strings.Join(ids, ", "))
	}
	return nil
}

// applyVerifyNote builds the verification and existing-drift guidance added
// to every apply prompt. It is computed after pre-apply hooks so their edits
// and any drift they caused are reflected accurately.
func applyVerifyNote(st spec.Store, cfg config.Config) string {
	note := ""
	if len(cfg.Verify) > 0 {
		note = "\n- Before finishing, run the repo verification commands — all must pass: " +
			strings.Join(config.VerifyCommands(cfg.Verify), "; ")
	}
	// FEAT-012: tell the agent which specs are already possibly stale
	if g := git.Load(st.Root); g != nil {
		if stale, _, _ := g.SystemDrift(st, cfg); len(stale) > 0 {
			var parts []string
			for _, d := range stale {
				parts = append(parts, fmt.Sprintf("%s (%s)", d.Spec.ID(), strings.Join(d.Files, ", ")))
			}
			note += "\n- These specs may already be out of date — code they cover changed since they were last updated: " +
				strings.Join(parts, "; ") + ". If your work touches these areas, check them and bring them up to date."
		}
	}
	return note
}

// applyOutcome judges one agent run by the spec's status on disk and the
// verify commands — not by the agent's exit code. ok is true only when the
// spec reached implemented (and verify passed, if configured).
func applyOutcome(st spec.Store, cfg config.Config, id string, runErr error, opts ApplyOpts, out, errOut io.Writer) (string, bool) {
	var timeout *agent.TimeoutError
	timedOut := errors.As(runErr, &timeout)
	if runErr != nil && !timedOut {
		return "failed: " + runErr.Error(), false
	}
	s := st.Get(id)
	if s == nil {
		return "not implemented: spec no longer found after the agent run", false
	}
	if s.Status() != "implemented" {
		if timedOut {
			return fmt.Sprintf("timed out after %ds (status still %s)", timeout.Secs, s.Status()), false
		}
		return fmt.Sprintf("not implemented: agent finished but %s is still %s", id, s.Status()), false
	}
	if err := verifyApply(st, cfg, id, opts, out, errOut); err != nil {
		return "verify failed: " + err.Error(), false
	}
	if timedOut {
		return fmt.Sprintf("implemented (warning: agent timed out after %ds, but had already finished)", timeout.Secs), true
	}
	return "implemented", true
}

func verifyApply(st spec.Store, cfg config.Config, id string, opts ApplyOpts, out, errOut io.Writer) error {
	if opts.NoVerify || (len(cfg.Verify) == 0 && cfg.VerifyErr == nil) {
		return nil
	}
	fmt.Fprintf(out, "\nVerifying %s…\n", id)
	return maintenance.RunVerify(st.Root, cfg, out, errOut)
}

func buildApplyPrompt(st spec.Store, s spec.Spec, verifyNote string, opts ApplyOpts) string {
	if opts.Flow {
		return flowApplyPrompt(st, s, verifyNote)
	}
	return repo.ApplyPrompt(st, s, verifyNote)
}

func printApplyPrompt(out io.Writer, st spec.Store, s spec.Spec, verifyNote string, opts ApplyOpts) {
	fmt.Fprintf(out, "# ---- apply prompt for %s ----\n\n%s\n\n", s.ID(), buildApplyPrompt(st, s, verifyNote, opts))
}
