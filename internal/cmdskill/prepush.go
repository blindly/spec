package cmdskill

import (
	"fmt"
	"io"

	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
)

type hookPushUpdate = git.HookPushUpdate

type gitHooksDirResolution = git.GitHooksDirResolution

const SpecHookMarker = git.SpecHookMarker

const (
	PrePushHook   = git.PrePushHook
	commitMsgHook = git.CommitMsgHook
	preCommitHook = git.PreCommitHook
)

var SpecHookScripts = func() []struct{ Name, script string } {
	hooks := make([]struct{ Name, script string }, len(git.SpecHookScripts))
	for i, h := range git.SpecHookScripts {
		hooks[i].Name, hooks[i].script = h.Name, h.Script
	}
	return hooks
}()

// CmdHook is the hidden implementation backing the portable hook
// trampolines. Keeping the logic here gives the hooks identical semantics
// without bash, grep, or other POSIX-userland assumptions beyond /bin/sh.
func CmdHook(in io.Reader, _, errOut io.Writer, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: spec hook <pre-push|commit-msg>")
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	switch args[0] {
	case "pre-push":
		if len(args) != 1 {
			return fmt.Errorf("usage: spec hook pre-push")
		}
		return hookPrePush(st.Root, in, errOut)
	case "commit-msg":
		if len(args) != 2 {
			return fmt.Errorf("usage: spec hook commit-msg <file>")
		}
		return hookCommitMsg(st.Root, args[1])
	default:
		return fmt.Errorf("unknown hook %q", args[0])
	}
}

func parseHookPushUpdates(data string) ([]hookPushUpdate, error) {
	return git.ParseHookPushUpdates(data)
}

func zeroObjectID(sha string) bool { return git.ZeroObjectID(sha) }

// hookPrePush enforces the same coverage rule as spec push, using the ref
// updates git passes to a pre-push hook on stdin. Existing refs use the
// net remote..local diff; new refs use commits not on any remote.
func hookPrePush(root string, in io.Reader, errOut io.Writer) error {
	return git.HookPrePush(root, in, errOut)
}

func hookCommitMsg(root, messageFile string) error {
	return git.HookCommitMsg(root, messageFile)
}

func CheckCommitCoverage(outside, covered bool, message string) error {
	return git.CheckCommitCoverage(outside, covered, message)
}

func nullHooksPath(raw, goos string) bool { return git.NullHooksPath(raw, goos) }

// ResolveGitHooksDir resolves the repo's hooks dir via git (worktree-aware).
// Git already knows how to canonicalize relative hooks paths; asking it for
// an absolute path also avoids treating POSIX-rooted values as repo-relative
// on Windows. Null-device paths mean hooks are deliberately disabled.
func ResolveGitHooksDir(root string) (gitHooksDirResolution, bool) {
	return git.ResolveGitHooksDir(root)
}
