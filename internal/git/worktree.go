package git

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// NewApplyWorktree creates a temporary detached worktree at HEAD and returns
// its directory and base commit. The repository must be clean.
func NewApplyWorktree(root string) (string, string, error) {
	if out, err := Out(root, "rev-parse", "--is-inside-work-tree"); err != nil || strings.TrimSpace(out) != "true" {
		return "", "", fmt.Errorf("--worktree requires a git repository")
	}
	if out, err := Out(root, "status", "--porcelain=v1"); err != nil {
		return "", "", fmt.Errorf("could not inspect git status: %w", err)
	} else if strings.TrimSpace(out) != "" {
		return "", "", fmt.Errorf("--worktree requires a clean git work tree")
	}
	head, err := Out(root, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", "", fmt.Errorf("could not resolve worktree base: %s", strings.TrimSpace(head))
	}
	base := strings.TrimSpace(head)
	dir, err := os.MkdirTemp("", "spec-apply-*")
	if err != nil {
		return "", "", err
	}
	if out, err := Out(root, "worktree", "add", "--detach", dir, base); err != nil {
		// Git may fail before registering the worktree or after checking it out.
		RemoveApplyWorktree(root, dir, io.Discard)
		return "", "", fmt.Errorf("git worktree add failed: %s", strings.TrimSpace(out))
	}
	return dir, base, nil
}

// RemoveApplyWorktree removes a temporary worktree and cleans up its directory.
func RemoveApplyWorktree(root, dir string, errOut io.Writer) {
	if out, err := Out(root, "worktree", "remove", "--force", dir); err != nil {
		fmt.Fprintf(errOut, "warning: could not remove temporary worktree %s: %s\n", dir, strings.TrimSpace(out))
	}
	_ = os.RemoveAll(filepath.Clean(dir))
}

// WorktreePatch stages the final tree, including untracked files, and diffs
// against the original base to include any commits made by the agent.
func WorktreePatch(dir, base string) (string, []string, error) {
	if out, err := Out(dir, "add", "-A"); err != nil {
		return "", nil, fmt.Errorf("git add failed: %s", strings.TrimSpace(out))
	}
	changedText, err := Out(dir, "diff", "--cached", "--name-only", "--relative", base, "--")
	if err != nil {
		return "", nil, fmt.Errorf("git diff --name-only failed: %s", strings.TrimSpace(changedText))
	}
	var changed []string
	for _, line := range strings.Split(changedText, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			changed = append(changed, filepath.ToSlash(line))
		}
	}
	patch, err := Out(dir, "diff", "--cached", "--binary", "--full-index", base, "--")
	if err != nil {
		return "", nil, fmt.Errorf("git diff failed: %s", strings.TrimSpace(patch))
	}
	return patch, changed, nil
}

// ApplyPatch applies a binary git patch to the working tree at root.
func ApplyPatch(root, patch string) error {
	cmd := exec.Command("git", "apply", "--whitespace=nowarn")
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(patch)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
