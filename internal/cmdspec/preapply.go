package cmdspec

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/blindly/spec/internal/cmdreview"
	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

// runPreApplyHooks runs the configured skill-provided pre-invoke.py hooks
// once for one apply invocation. Hooks are explicitly configured, so every
// resolution or execution problem is fatal to the apply run.
func runPreApplyHooks(st spec.Store, cfg config.Config, targetIDs []string, out, errOut io.Writer) error {
	return runPreOperationHooks(st, cfg, cfg.PreApplySkills, "pre-apply", "SPEC_APPLY_TARGETS", targetIDs, out, errOut)
}

// runPreAcceptHooks runs configured skill hooks once for one accept
// invocation. The accept-specific target variable lets one hook implementation
// distinguish approval preparation from apply preparation.
func runPreAcceptHooks(st spec.Store, cfg config.Config, targetIDs []string, out, errOut io.Writer) error {
	return runPreOperationHooks(st, cfg, cfg.PreAcceptSkills, "pre-accept", "SPEC_ACCEPT_TARGETS", targetIDs, out, errOut)
}

// runPreOperationHooks executes skill-provided pre-invoke.py hooks once for
// one CLI operation. Hooks are explicitly configured, so every resolution or
// execution problem is fatal to that operation.
func runPreOperationHooks(st spec.Store, cfg config.Config, skills []string, operation, targetEnv string, targetIDs []string, out, errOut io.Writer) error {
	if len(skills) == 0 {
		return nil
	}
	root, err := filepath.Abs(st.Root)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, name := range skills {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if !repo.PersonaNamePattern.MatchString(name) {
			return fmt.Errorf("invalid %s skill name %q", operation, name)
		}
		dir, err := preOperationSkillDir(st, cfg, name, operation)
		if err != nil {
			return err
		}
		script := filepath.Join(dir, "pre-invoke.py")
		if info, err := os.Stat(script); err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("%s skill %s has no pre-invoke.py at %s", operation, name, script)
		}
		python, err := pythonInterpreter()
		if err != nil {
			return fmt.Errorf("%s skill %s: %w", operation, name, err)
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			return err
		}

		fmt.Fprintf(out, "── %s %s\n", operation, name)
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.AgentTimeout)*time.Second)
		cmd := exec.CommandContext(ctx, python, "pre-invoke.py")
		cmd.Dir = dir
		cmd.Env = append(envWithout(os.Environ(), "SPEC_REPO_ROOT", "SPEC_APPLY_TARGETS", "SPEC_ACCEPT_TARGETS", "SPEC_SKILL_DIR"),
			"SPEC_REPO_ROOT="+root,
			targetEnv+"="+strings.Join(targetIDs, ","),
			"SPEC_SKILL_DIR="+absDir,
		)
		if operation == "pre-accept" && name == "red-team" && dir == cmdskill.LibrarySkillDir(name) {
			deadline, _ := ctx.Deadline()
			cmd.Env, err = cmdreview.RedTeamHookEnv(cmd.Env, deadline)
			if err != nil {
				cancel()
				return fmt.Errorf("%s skill %s: %w", operation, name, err)
			}
		}
		cmd.Stdout = out
		cmd.Stderr = errOut
		runErr := cmd.Run()
		cancel()
		switch {
		case ctx.Err() == context.DeadlineExceeded:
			return fmt.Errorf("%s skill %s timed out after %ds", operation, name, cfg.AgentTimeout)
		case runErr != nil:
			return fmt.Errorf("%s skill %s failed: %w", operation, name, runErr)
		}
		fmt.Fprintf(out, "OK    %s %s\n", operation, name)
	}
	return nil
}

// preOperationSkillDir resolves a hook skill first through spec-managed
// sources, then through skill dirs installed in the repo for known agents.
// The latter keeps manually installed harness skills usable without making
// generated installs a preferred source.
func preOperationSkillDir(st spec.Store, cfg config.Config, name, operation string) (string, error) {
	src := cmdskill.ResolveSkill(st, cfg, name)
	if src.Dir != "" {
		return src.Dir, nil
	}
	if src.Kind == "built-in" && cmdskill.IsManagedGlobalSkill(name) {
		return "", fmt.Errorf("%s skill %q is managed globally but its library copy is missing — run 'spec sync --global'", operation, name)
	}
	for _, target := range config.UnionStrings(cmdskill.SkillTargets(cfg), cmdskill.MapValues(cmdskill.AgentSkillDirs)) {
		if dir := cmdskill.JoinTarget(st.Root, target, name); cmdskill.IsDir(dir) {
			return dir, nil
		}
	}
	return "", fmt.Errorf("%s skill %q not found — enable it in skills:, add .spec/skills/%s, or install it in an agent skill dir", operation, name, name)
}

// preApplySkillDir is the apply-specific form retained for tests and callers
// that inspect hook resolution directly.
func preApplySkillDir(st spec.Store, cfg config.Config, name string) (string, error) {
	return preOperationSkillDir(st, cfg, name, "pre-apply")
}

func envWithout(env []string, names ...string) []string {
	blocked := cmdskill.StringSet(names)
	out := make([]string, 0, len(env))
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if !blocked[name] {
			out = append(out, entry)
		}
	}
	return out
}

// pythonInterpreter finds the Python command used for skill hooks. python is
// preferred because it matches the documented manual workflow; python3 keeps
// the hook working on minimal Unix systems.
func pythonInterpreter() (string, error) {
	for _, name := range []string{"python", "python3"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("no Python interpreter found (looked for python, python3)")
}

func specIDList(specs []spec.Spec) []string {
	ids := make([]string, 0, len(specs))
	for _, s := range specs {
		ids = append(ids, s.ID())
	}
	return ids
}

// refreshApplyTargets reloads specs after hooks so prompts use any edits the
// hooks made. A missing target is fatal: the apply no longer knows what it
// was approved to implement.
func refreshApplyTargets(st spec.Store, targets []spec.Spec) ([]spec.Spec, error) {
	refreshed := make([]spec.Spec, 0, len(targets))
	for _, target := range targets {
		s := st.Get(target.ID())
		if s == nil {
			return nil, fmt.Errorf("pre-apply hooks removed apply target %s", target.ID())
		}
		refreshed = append(refreshed, *s)
	}
	return refreshed, nil
}
