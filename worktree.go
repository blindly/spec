package main

import (
	"io"
	"strings"
	"time"

	gitpkg "github.com/blindly/spec/internal/git"
)

// applyInWorktree runs one apply target in a temporary detached worktree and
// imports only the proven diff back into the main work tree (FEAT-059).
func applyInWorktree(st Store, cfg Config, ag *agent, s Spec, opts applyOpts, out, errOut io.Writer) (string, bool, []string) {
	model := ""
	if settings, err := cfg.AgentSettings(implementationAgent); err == nil {
		model = settings.Model
	}
	dir, base, err := newApplyWorktree(st.Root)
	if err != nil {
		return "failed: " + err.Error(), false, nil
	}
	defer removeApplyWorktree(st.Root, dir, errOut)

	wt := Store{Root: dir}
	if err := runPreApplyHooks(wt, cfg, []string{s.ID()}, out, errOut); err != nil {
		return "failed: " + err.Error(), false, nil
	}
	fresh := wt.Get(s.ID())
	if fresh == nil {
		return "failed: pre-apply hooks removed apply target " + s.ID(), false, nil
	}
	prompt := applyPrompt(wt, *fresh, applyVerifyNote(wt, cfg))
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
	return gitpkg.NewApplyWorktree(root)
}

func removeApplyWorktree(root, dir string, errOut io.Writer) {
	gitpkg.RemoveApplyWorktree(root, dir, errOut)
}

// worktreePatch stages the final tree, including untracked files, and diffs
// against the original base to include any commits made by the agent.
func worktreePatch(dir, base string) (string, []string, error) {
	return gitpkg.WorktreePatch(dir, base)
}

func applyPatch(root, patch string) error {
	return gitpkg.ApplyPatch(root, patch)
}
