package repo

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/spec"
)

// PersonaNamePattern keeps persona names to safe file names — a persona is
// resolved to <personaDir>/<name>.md, so no separators or traversal.
var PersonaNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// PersonaDir is the user-level persona library: <global config dir>/personas/.
func PersonaDir() string {
	p := config.GlobalConfigPath()
	if p == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(p), "personas")
}

func PersonaPath(name string) string {
	return filepath.Join(PersonaDir(), name+".md")
}

// loadPersona returns a persona's content ("" when unset or invalid name).
func loadPersona(name string) string {
	if !PersonaNamePattern.MatchString(name) {
		return ""
	}
	data, err := os.ReadFile(PersonaPath(name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// RoleFor resolves the effective development role: the project role file
// when set, else the persona named by cfg.Persona. Returns the content and
// a source label for display; ("", "") means no role.
func RoleFor(st spec.Store, cfg config.Config) (string, string) {
	if role := LoadRole(st.Root); role != "" {
		return role, roleFileRel
	}
	if cfg.Persona != "" && cfg.Persona != "none" {
		if p := loadPersona(cfg.Persona); p != "" {
			_, body := parsePersonaMeta(p)
			return body, fmt.Sprintf("persona %q (%s)", cfg.Persona, PersonaPath(cfg.Persona))
		}
	}
	return "", ""
}

func CmdPersona(args []string, out, errOut io.Writer) error {
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}
	st, err := MustStore()
	if err != nil {
		// personas are user-level; only "use" writes repo config
		if sub == "use" {
			return err
		}
		st = spec.Store{Root: "."}
	}
	cfg := config.LoadConfig(st.Root)
	dir := PersonaDir()
	switch sub {
	case "":
		entries, _ := os.ReadDir(dir)
		var names []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
				names = append(names, strings.TrimSuffix(e.Name(), ".md"))
			}
		}
		if len(names) == 0 {
			fmt.Fprintln(errOut, "No personas; create one with spec persona new <name>.")
			return nil
		}
		sort.Strings(names)
		for _, n := range names {
			mark := "  "
			if n == cfg.Persona {
				mark = "* "
			}
			fmt.Fprintf(out, "%s%s\n", mark, n)
		}
		return nil
	case "use":
		if len(args) != 2 {
			return fmt.Errorf("usage: spec persona use <name|none>")
		}
		if args[1] == "none" {
			if err := config.SetConfigKey(st.Root, "persona", ""); err != nil {
				return err
			}
			fmt.Fprintln(out, "Persona cleared")
			return nil
		}
		if loadPersona(args[1]) == "" {
			return fmt.Errorf("no persona %q (create it with spec persona new %s)", args[1], args[1])
		}
		if err := config.SetConfigKey(st.Root, "persona", args[1]); err != nil {
			return err
		}
		if err := ensureRolePointer(st.Root); err != nil {
			return err
		}
		fmt.Fprintf(out, "Using persona %q\n", args[1])
		if LoadRole(st.Root) != "" {
			fmt.Fprintln(errOut, "note: .spec/role.md is set and takes precedence")
		}
		return nil
	case "view":
		name := cfg.Persona
		switch len(args) {
		case 1:
		case 2:
			name = args[1]
		default:
			return fmt.Errorf("usage: spec persona view [name]")
		}
		if name == "" || name == "none" {
			return fmt.Errorf("no persona in use (pass a name, or set one with spec persona use <name>)")
		}
		if !PersonaNamePattern.MatchString(name) {
			return fmt.Errorf("invalid persona name %q", name)
		}
		data, err := os.ReadFile(PersonaPath(name))
		if err != nil {
			return fmt.Errorf("no persona %q (create it with spec persona new %s)", name, name)
		}
		_, err = out.Write(data)
		return err
	case "new", "edit":
		if len(args) != 2 || !PersonaNamePattern.MatchString(args[1]) {
			return fmt.Errorf("usage: spec persona %s <name>", sub)
		}
		if dir == "" {
			return fmt.Errorf("cannot determine home directory for the persona library")
		}
		path := PersonaPath(args[1])
		if sub == "new" {
			if _, err := os.Stat(path); err == nil {
				return fmt.Errorf("persona %q already exists", args[1])
			}
		} else if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("no persona %q (create it with spec persona new %s)", args[1], args[1])
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		fmt.Fprintf(out, "Opening %s with %s\n", path, cfg.EditorCommand())
		cmd := exec.Command(cfg.EditorCommand(), path)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return cmd.Run()
	case "refine":
		if len(args) != 2 || !PersonaNamePattern.MatchString(args[1]) {
			return fmt.Errorf("usage: spec persona refine <name>")
		}
		ag, err := agent.ResolveFor(cfg, config.DesignAgent)
		if err != nil {
			return err
		}
		if ag == nil {
			return fmt.Errorf("persona refine requires an LLM agent (none configured; set agent/agent_cmd in .spec/config.yml)")
		}
		// deliberately repo-blind: no repoContext, so project specifics
		// can't leak into a persona shared by many repos
		prompt := fmt.Sprintf(`You are improving a reusable development persona file named %q, shared across spec-managed repositories. The file tells the agent who it is and how it develops.

Improve the persona below, or draft one when it is empty. It must stay repository-agnostic — no project names, paths, or repo-specific conventions. Describe the persona and concrete development conventions the agent should adopt.

Your reply is written verbatim to the file, so output ONLY the file contents: a markdown document that starts with a single "# " heading followed by a one-sentence persona statement ("You are a ..."). No commentary, no narration, no frontmatter, no surrounding code fences.

Current persona:
%s`, args[1], loadPersona(args[1]))
		fmt.Fprintf(out, "Refining persona %q via %s…\n", args[1], ag.Name)
		output, err := ag.Run(prompt, st.Root, cfg.AgentTimeout)
		if err != nil {
			return err
		}
		body := strings.TrimSpace(agent.Body(output))
		if !strings.HasPrefix(body, "# ") {
			agent.DumpOutput(errOut, output)
			return fmt.Errorf("agent returned no markdown document — persona left unchanged")
		}
		path := PersonaPath(args[1])
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := spec.WriteFileAtomic(path, []byte(body+"\n"), 0o644); err != nil {
			return err
		}
		fmt.Fprintln(out, "Refined", path, "via", ag.Name)
		return nil
	}
	return fmt.Errorf("usage: spec persona [new|edit|refine <name>|use <name|none>|view [name]]")
}
