package cmdspec

import (
	"io"
	"strings"
	"time"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

// applyInWorktree runs one apply target in a temporary detached worktree and
// imports only the proven diff back into the main work tree (FEAT-059).
func applyInWorktree(st spec.Store, cfg config.Config, ag *agent.Agent, s spec.Spec, opts ApplyOpts, out, errOut io.Writer) (string, bool, []string) {
	model := ""
	if settings, err := cfg.AgentSettings(config.ImplementationAgent); err == nil {
		model = settings.Model
	}
	dir, base, err := newApplyWorktree(st.Root)
	if err != nil {
		return "failed: " + err.Error(), false, nil
	}
	defer removeApplyWorktree(st.Root, dir, errOut)

	wt := spec.Store{Root: dir}
	if err := runPreApplyHooks(wt, cfg, []string{s.ID()}, out, errOut); err != nil {
		return "failed: " + err.Error(), false, nil
	}
	fresh := wt.Get(s.ID())
	if fresh == nil {
		return "failed: pre-apply hooks removed apply target " + s.ID(), false, nil
	}
	prompt := repo.ApplyPrompt(wt, *fresh, applyVerifyNote(wt, cfg))
	start := time.Now()
	_, runErr := ag.RunLive(prompt, dir, cfg.AgentTimeout, out)
	end := time.Now()
	outcome, ok := applyOutcome(wt, cfg, s.ID(), runErr, opts, out, errOut)
	if !ok {
		recordApplyJournal(st, s.ID(), ag.Name, model, prompt, start, end, true, dir, nil, outcome, false)
		return outcome, false, nil
	}
	patch, changed, err := worktreePatch(dir, base)
	if err != nil {
		recordApplyJournal(st, s.ID(), ag.Name, model, prompt, start, end, true, dir, nil, "failed: "+err.Error(), false)
		return "failed: " + err.Error(), false, nil
	}
	if strings.TrimSpace(patch) == "" {
		recordApplyJournal(st, s.ID(), ag.Name, model, prompt, start, end, true, dir, nil, "failed: no file changes", false)
		return "failed: agent marked the target implemented without changing files", false, nil
	}
	if err := applyPatch(st.Root, patch); err != nil {
		recordApplyJournal(st, s.ID(), ag.Name, model, prompt, start, end, true, dir, changed, "failed: "+err.Error(), false)
		return "failed: could not apply worktree diff: " + err.Error(), false, nil
	}
	recordApplyJournal(st, s.ID(), ag.Name, model, prompt, start, end, true, dir, changed, outcome, true)
	return outcome, true, changed
}

func newApplyWorktree(root string) (string, string, error) {
	return git.NewApplyWorktree(root)
}

func removeApplyWorktree(root, dir string, errOut io.Writer) {
	git.RemoveApplyWorktree(root, dir, errOut)
}

// worktreePatch stages the final tree, including untracked files, and diffs
// against the original base to include any commits made by the agent.
func worktreePatch(dir, base string) (string, []string, error) {
	return git.WorktreePatch(dir, base)
}

func applyPatch(root, patch string) error {
	return git.ApplyPatch(root, patch)
}
