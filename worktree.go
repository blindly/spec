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
func applyInWorktree(st Store, cfg Config, ag *agent, s Spec, prompt string, opts applyOpts, out, errOut io.Writer) (string, bool, []string) {
	dir, err := newApplyWorktree(st.Root)
	if err != nil {
		return "failed: " + err.Error(), false, nil
	}
	defer removeApplyWorktree(st.Root, dir, errOut)

	_, runErr := ag.runLive(prompt, dir, cfg.AgentTimeout, out)
	wt := Store{Root: dir}
	outcome, ok := applyOutcome(wt, cfg, s.ID(), runErr, opts, out, errOut)
	if !ok {
		return outcome, false, nil
	}
	patch, changed, err := worktreePatch(dir)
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

func newApplyWorktree(root string) (string, error) {
	if out, err := gitOut(root, "rev-parse", "--is-inside-work-tree"); err != nil || strings.TrimSpace(out) != "true" {
		return "", fmt.Errorf("--worktree requires a git repository")
	}
	if out, err := gitOut(root, "status", "--porcelain=v1"); err != nil {
		return "", fmt.Errorf("could not inspect git status: %w", err)
	} else if strings.TrimSpace(out) != "" {
		return "", fmt.Errorf("--worktree requires a clean git work tree")
	}
	dir, err := os.MkdirTemp("", "spec-apply-*")
	if err != nil {
		return "", err
	}
	os.Remove(dir) // git worktree add creates the leaf itself
	if out, err := gitOut(root, "worktree", "add", "--detach", dir, "HEAD"); err != nil {
		return "", fmt.Errorf("git worktree add failed: %s", strings.TrimSpace(out))
	}
	return dir, nil
}

func removeApplyWorktree(root, dir string, errOut io.Writer) {
	if out, err := gitOut(root, "worktree", "remove", "--force", dir); err != nil {
		fmt.Fprintf(errOut, "warning: could not remove temporary worktree %s: %s\n", dir, strings.TrimSpace(out))
	}
	_ = os.RemoveAll(filepath.Clean(dir))
}

// worktreePatch stages the isolated changes so untracked source files are
// included, then returns their binary-safe patch and file list.
func worktreePatch(dir string) (string, []string, error) {
	if out, err := gitOut(dir, "add", "-A"); err != nil {
		return "", nil, fmt.Errorf("git add failed: %s", strings.TrimSpace(out))
	}
	changedText, err := gitOut(dir, "diff", "--cached", "--name-only", "--relative")
	if err != nil {
		return "", nil, fmt.Errorf("git diff --name-only failed: %s", strings.TrimSpace(changedText))
	}
	var changed []string
	for _, line := range strings.Split(changedText, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			changed = append(changed, filepath.ToSlash(line))
		}
	}
	patch, err := gitOut(dir, "diff", "--cached", "--binary", "--full-index")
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
