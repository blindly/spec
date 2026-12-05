package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// runPreApplyHooks runs the configured skill-provided pre-invoke.py hooks
// once for one apply invocation. Hooks are explicitly configured, so every
// resolution or execution problem is fatal to the apply run.
func runPreApplyHooks(st Store, cfg Config, targetIDs []string, out, errOut io.Writer) error {
	if len(cfg.PreApplySkills) == 0 {
		return nil
	}
	root, err := filepath.Abs(st.Root)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, name := range cfg.PreApplySkills {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if !personaNamePattern.MatchString(name) {
			return fmt.Errorf("invalid pre-apply skill name %q", name)
		}
		dir, err := preApplySkillDir(st, cfg, name)
		if err != nil {
			return err
		}
		script := filepath.Join(dir, "pre-invoke.py")
		if info, err := os.Stat(script); err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("pre-apply skill %s has no pre-invoke.py at %s", name, script)
		}
		python, err := pythonInterpreter()
		if err != nil {
			return fmt.Errorf("pre-apply skill %s: %w", name, err)
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			return err
		}

		fmt.Fprintf(out, "── pre-apply %s\n", name)
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.AgentTimeout)*time.Second)
		cmd := exec.CommandContext(ctx, python, "pre-invoke.py")
		cmd.Dir = dir
		cmd.Env = append(envWithout(os.Environ(), "SPEC_REPO_ROOT", "SPEC_APPLY_TARGETS", "SPEC_SKILL_DIR"),
			"SPEC_REPO_ROOT="+root,
			"SPEC_APPLY_TARGETS="+strings.Join(targetIDs, ","),
			"SPEC_SKILL_DIR="+absDir,
		)
		cmd.Stdout = out
		cmd.Stderr = errOut
		runErr := cmd.Run()
		cancel()
		switch {
		case ctx.Err() == context.DeadlineExceeded:
			return fmt.Errorf("pre-apply skill %s timed out after %ds", name, cfg.AgentTimeout)
		case runErr != nil:
			return fmt.Errorf("pre-apply skill %s failed: %w", name, runErr)
		}
		fmt.Fprintf(out, "OK    pre-apply %s\n", name)
	}
	return nil
}

// preApplySkillDir resolves a hook skill first through spec-managed sources,
// then through skill dirs installed in the repo for known agents. The latter
// keeps manually installed harness skills usable without making generated
// installs a preferred source.
func preApplySkillDir(st Store, cfg Config, name string) (string, error) {
	src := resolveSkill(st, cfg, name)
	if src.dir != "" {
		return src.dir, nil
	}
	if src.kind == "built-in" && isManagedGlobalSkill(name) {
		return "", fmt.Errorf("pre-apply skill %q is managed globally but its library copy is missing — run 'spec sync --global'", name)
	}
	for _, target := range unionStrings(skillTargets(cfg), mapValues(agentSkillDirs)) {
		if dir := joinTarget(st.Root, target, name); isDir(dir) {
			return dir, nil
		}
	}
	return "", fmt.Errorf("pre-apply skill %q not found — enable it in skills:, add .spec/skills/%s, or install it in an agent skill dir", name, name)
}

func envWithout(env []string, names ...string) []string {
	blocked := stringSet(names)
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

func specIDList(specs []Spec) []string {
	ids := make([]string, 0, len(specs))
	for _, s := range specs {
		ids = append(ids, s.ID())
	}
	return ids
}

// refreshApplyTargets reloads specs after hooks so prompts use any edits the
// hooks made. A missing target is fatal: the apply no longer knows what it
// was approved to implement.
func refreshApplyTargets(st Store, targets []Spec) ([]Spec, error) {
	refreshed := make([]Spec, 0, len(targets))
	for _, target := range targets {
		s := st.Get(target.ID())
		if s == nil {
			return nil, fmt.Errorf("pre-apply hooks removed apply target %s", target.ID())
		}
		refreshed = append(refreshed, *s)
	}
	return refreshed, nil
}
