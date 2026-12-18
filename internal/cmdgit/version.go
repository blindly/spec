package cmdgit

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/blindly/spec/internal/buildinfo"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
)

// reusableReleaseStamp recognizes the interrupted-release shape: VERSION
// already carries a stamp whose local tag points at HEAD. In that case a
// later rerun must reuse the stamp instead of advancing to a new one.
func reusableReleaseStamp(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		return ""
	}
	stamp := strings.TrimPrefix(strings.TrimSpace(string(data)), "v")
	if stamp == "" {
		return ""
	}
	tagTarget := localTagTarget(root, "v"+stamp)
	head := strings.TrimSpace(git.Must(root, "rev-parse", "HEAD"))
	if tagTarget != "" && tagTarget == head {
		return stamp
	}
	return ""
}

func localTagTarget(root, tag string) string {
	out, err := git.Out(root, "rev-parse", "--verify", "--quiet", tag+"^{}")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func remoteTagExists(root, remote, tag string) (bool, error) {
	out, err := git.Out(root, "ls-remote", "--tags", remote, "refs/tags/"+tag)
	if err != nil {
		return false, fmt.Errorf("ls-remote %s: %s", remote, strings.TrimSpace(out))
	}
	return strings.Contains(out, "refs/tags/"+tag), nil
}

// CmdRelease coverage-gates the pending branch, stamps VERSION, commits
// it alone as "chore: bump <stamp>" (the prefix self-attests — no trailer
// needed), pushes the current branch, and tags v<stamp>. The tag triggers
// the release workflow.
func CmdRelease(out, errOut io.Writer, args []string) error {
	fs := flag.NewFlagSet("release", flag.ContinueOnError)
	fs.SetOutput(errOut)
	major := fs.Int("major", 0, "set the major explicitly")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if !cfg.Release {
		return fmt.Errorf("release not enabled — set release: true in .spec/config.yml")
	}
	if dirty := strings.TrimSpace(git.Must(st.Root, "status", "--porcelain")); dirty != "" {
		return fmt.Errorf("uncommitted changes — spec commit first")
	}
	branch := strings.TrimSpace(git.Must(st.Root, "branch", "--show-current"))
	if branch == "" {
		return fmt.Errorf("detached HEAD — nothing to push")
	}
	// Gate the commits already pending before stamping/committing VERSION:
	// the release-created commit is always an attested chore:, so a refusal
	// can still leave the repo untouched.
	if os.Getenv("SPEC_SKIP") == "1" {
		fmt.Fprintln(errOut, "note: SPEC_SKIP=1 — coverage check bypassed")
	} else if err := specCoverageGate(st.Root, pushCoverageRange(st.Root, cfg.PushCommand, branch), "spec release", "SPEC_SKIP=1 spec release", errOut); err != nil {
		return err
	}
	stamp := ""
	if *major == 0 {
		stamp = reusableReleaseStamp(st.Root)
	}
	if stamp == "" {
		stamp, err = buildinfo.StampVersion(st.Root, *major)
		if err != nil {
			return fmt.Errorf("VERSION: %w", err)
		}
	}
	if stamp == "" {
		return fmt.Errorf("no VERSION file — create one to opt into versioned releases")
	}
	tag := "v" + stamp
	tagTarget := localTagTarget(st.Root, tag)
	tagExists := tagTarget != ""
	if tagExists {
		head := strings.TrimSpace(git.Must(st.Root, "rev-parse", "HEAD"))
		if tagTarget != head {
			return fmt.Errorf("tag %s already exists and does not point at HEAD", tag)
		}
		if remote := gateRemote(cfg.PushCommand); remote != "" {
			published, err := remoteTagExists(st.Root, remote, tag)
			if err != nil {
				return fmt.Errorf("check remote tag %s: %w", tag, err)
			}
			if published {
				return fmt.Errorf("tag %s already exists", tag)
			}
		}
		fmt.Fprintf(out, "reusing local tag %s\n", tag)
	}
	// Commit VERSION only when the stamp actually changed — HEAD often
	// already carries it (spec commit just stamped the same minute).
	if _, err := git.Out(st.Root, "diff", "--quiet", "--", "VERSION"); err != nil {
		if out2, err := git.Out(st.Root, "add", "VERSION"); err != nil {
			return fmt.Errorf("git add: %s", out2)
		}
		if out2, err := git.Out(st.Root, "commit", "--no-verify", "-m", "chore: bump "+stamp, "--", "VERSION"); err != nil {
			return fmt.Errorf("git commit: %s", out2)
		}
	}
	push, err := pushArgv(cfg.PushCommand, branch, false)
	if err != nil {
		return err
	}
	if err := runPushArgv(st.Root, push, out, errOut); err != nil {
		return err
	}
	fmt.Fprintf(out, "pushed %s\n", pushRoute(push, branch, cfg.PushCommand))
	if !tagExists {
		if out2, err := git.Out(st.Root, "tag", tag); err != nil {
			return fmt.Errorf("git tag: %s", out2)
		}
	}
	pushTag, err := pushArgv(cfg.PushCommand, tag, false)
	if err != nil {
		return err
	}
	if err := runPushArgv(st.Root, pushTag, out, errOut); err != nil {
		fmt.Fprintf(errOut, "warning: tag %s created locally but push failed: %v\n", tag, err)
		return fmt.Errorf("tag push failed — fix the cause and rerun spec release; the existing local tag will be reused")
	}
	fmt.Fprintf(out, "pushed %s\n", pushRoute(pushTag, tag, cfg.PushCommand))
	fmt.Fprintf(out, "released %s\n", tag)
	return nil
}
