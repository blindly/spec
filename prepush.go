package main

import (
	"fmt"
	"io"

	gitpkg "github.com/blindly/spec/internal/git"
)

type hookPushUpdate = gitpkg.HookPushUpdate
type gitHooksDirResolution = gitpkg.GitHooksDirResolution

const specHookMarker = gitpkg.SpecHookMarker

const (
	prePushHook   = gitpkg.PrePushHook
	commitMsgHook = gitpkg.CommitMsgHook
	preCommitHook = gitpkg.PreCommitHook
)

var specHookScripts = func() []struct{ name, script string } {
	hooks := make([]struct{ name, script string }, len(gitpkg.SpecHookScripts))
	for i, h := range gitpkg.SpecHookScripts {
		hooks[i].name, hooks[i].script = h.Name, h.Script
	}
	return hooks
}()

// cmdHook is the hidden implementation backing the portable hook
// trampolines. Keeping the logic here gives the hooks identical semantics
// without bash, grep, or other POSIX-userland assumptions beyond /bin/sh.
func cmdHook(in io.Reader, _, errOut io.Writer, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: spec hook <pre-push|commit-msg>")
	}
	st, err := mustStore()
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
	return gitpkg.ParseHookPushUpdates(data)
}

func zeroObjectID(sha string) bool { return gitpkg.ZeroObjectID(sha) }

// hookPrePush enforces the same coverage rule as spec push, using the ref
// updates git passes to a pre-push hook on stdin. Existing refs use the
// net remote..local diff; new refs use commits not on any remote.
func hookPrePush(root string, in io.Reader, errOut io.Writer) error {
	return gitpkg.HookPrePush(root, in, errOut)
}

func hookCommitMsg(root, messageFile string) error {
	return gitpkg.HookCommitMsg(root, messageFile)
}

func checkCommitCoverage(outside, covered bool, message string) error {
	return gitpkg.CheckCommitCoverage(outside, covered, message)
}

func nullHooksPath(raw, goos string) bool { return gitpkg.NullHooksPath(raw, goos) }

// resolveGitHooksDir resolves the repo's hooks dir via git (worktree-aware).
// Git already knows how to canonicalize relative hooks paths; asking it for
// an absolute path also avoids treating POSIX-rooted values as repo-relative
// on Windows. Null-device paths mean hooks are deliberately disabled.
func resolveGitHooksDir(root string) (gitHooksDirResolution, bool) {
	return gitpkg.ResolveGitHooksDir(root)
}
