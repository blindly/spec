package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// applyInWorktree runs one apply target in a temporary detached worktree and
// imports only the proven diff back into the main work tree (FEAT-059).
func applyInWorktree(st Store, cfg Config, ag *agent, s Spec, opts applyOpts, out, errOut io.Writer) (string, bool, []string) {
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
	_, runErr := ag.runLive(prompt, dir, cfg.AgentTimeout, out)
	outcome, ok := applyOutcome(wt, cfg, s.ID(), runErr, opts, out, errOut)
	if !ok {
		return outcome, false, nil
	}
	patch, changed, err := worktreePatch(dir, base)
	if err != nil {
		return "failed: " + err.Error(), false, nil
	}
	if strings.TrimSpace(patch) == "" {
		return "failed: agent marked the target implemented without changing files", false, nil
	}
	if err := applyPatch(st.Root, patch); err != nil {
		return "failed: could not apply worktree diff: " + err.Error(), false, nil
	}
	return outcome, true, changed
}

func newApplyWorktree(root string) (string, string, error) {
	if out, err := gitOut(root, "rev-parse", "--is-inside-work-tree"); err != nil || strings.TrimSpace(out) != "true" {
		return "", "", fmt.Errorf("--worktree requires a git repository")
	}
	if out, err := gitOut(root, "status", "--porcelain=v1"); err != nil {
		return "", "", fmt.Errorf("could not inspect git status: %w", err)
	} else if strings.TrimSpace(out) != "" {
		return "", "", fmt.Errorf("--worktree requires a clean git work tree")
	}
	head, err := gitOut(root, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", "", fmt.Errorf("could not resolve worktree base: %s", strings.TrimSpace(head))
	}
	base := strings.TrimSpace(head)
	dir, err := os.MkdirTemp("", "spec-apply-*")
	if err != nil {
		return "", "", err
	}
	if out, err := gitOut(root, "worktree", "add", "--detach", dir, base); err != nil {
		// Git may fail before registering the worktree or after checking it out.
		removeApplyWorktree(root, dir, io.Discard)
		return "", "", fmt.Errorf("git worktree add failed: %s", strings.TrimSpace(out))
	}
	return dir, base, nil
}

func removeApplyWorktree(root, dir string, errOut io.Writer) {
	if out, err := gitOut(root, "worktree", "remove", "--force", dir); err != nil {
		fmt.Fprintf(errOut, "warning: could not remove temporary worktree %s: %s\n", dir, strings.TrimSpace(out))
	}
	_ = os.RemoveAll(filepath.Clean(dir))
}

// worktreePatch stages the final tree, including untracked files, and diffs
// against the original base to include any commits made by the agent.
func worktreePatch(dir, base string) (string, []string, error) {
	if out, err := gitOut(dir, "add", "-A"); err != nil {
		return "", nil, fmt.Errorf("git add failed: %s", strings.TrimSpace(out))
	}
	changedText, err := gitOut(dir, "diff", "--cached", "--name-only", "--relative", base, "--")
	if err != nil {
		return "", nil, fmt.Errorf("git diff --name-only failed: %s", strings.TrimSpace(changedText))
	}
	var changed []string
	for _, line := range strings.Split(changedText, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			changed = append(changed, filepath.ToSlash(line))
		}
	}
	patch, err := gitOut(dir, "diff", "--cached", "--binary", "--full-index", base, "--")
	if err != nil {
		return "", nil, fmt.Errorf("git diff failed: %s", strings.TrimSpace(patch))
	}
	return patch, changed, nil
}

func applyPatch(root, patch string) error {
	cmd := exec.Command("git", "apply", "--whitespace=nowarn")
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(patch)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
