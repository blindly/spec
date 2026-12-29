package cmdspec

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/maintenance"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

// CmdDone marks tasks and features implemented for work finished outside
// spec apply. It records completion metadata and an optional one-line outcome.
func CmdDone(out, errOut io.Writer, args []string) error {
	var ids []string
	result := ""
	verify := false
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--verify":
			verify = true
		case args[i] == "--result":
			i++
			if i >= len(args) {
				return fmt.Errorf("--result requires text")
			}
			result = args[i]
		case strings.HasPrefix(args[i], "--result="):
			result = strings.TrimPrefix(args[i], "--result=")
		case strings.HasPrefix(args[i], "--"):
			return fmt.Errorf("unknown flag %s", args[i])
		default:
			ids = append(ids, args[i])
		}
	}
	if len(ids) == 0 {
		return fmt.Errorf("usage: spec done [--verify] [--result <text>] <id>... (task or feature IDs)")
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	if verify {
		if err := maintenance.RunVerify(st.Root, cfg, out, errOut); err != nil {
			return fmt.Errorf("verify failed; no specs marked done: %w", err)
		}
	}
	commit := ""
	if out, err := git.Out(st.Root, "rev-parse", "HEAD"); err == nil {
		commit = strings.TrimSpace(out)
	}
	result = strings.Join(strings.Fields(result), " ")
	failed := 0
	for _, id := range ids {
		s := st.Get(id)
		switch {
		case s == nil:
			fmt.Fprintf(out, "%s: no such spec\n", id)
			failed++
		case s.Archived:
			fmt.Fprintf(out, "%s: archived — spec unarchive %s first\n", id, id)
			failed++
		case s.Type() != "task" && s.Type() != "feature":
			fmt.Fprintf(out, "%s: %s is not a task or feature\n", id, s.Type())
			failed++
		case s.Status() == "implemented":
			fmt.Fprintf(out, "%s: already implemented\n", id)
		case cfg.IsDone(s.Status()):
			fmt.Fprintf(out, "%s: %s — can't mark a finished %s done\n", id, s.Status(), s.Type())
			failed++
		default:
			meta := spec.CopyMeta(s.Meta)
			meta["status"] = []string{"implemented"}
			meta["completed"] = []string{time.Now().Format("2006-01-02")}
			if commit != "" {
				meta["commit"] = []string{commit}
			}
			if result != "" {
				meta["result"] = []string{result}
			}
			body := s.Body
			if result != "" {
				body = replaceMarkdownSection(body, "Outcome", result)
			}
			if err := spec.WriteFileAtomic(s.Path, []byte(spec.DumpFrontmatter(meta, body)), 0o644); err != nil {
				fmt.Fprintf(out, "%s: %v\n", id, err)
				failed++
				continue
			}
			if s.Type() == "feature" {
				criteria, _ := cmdcheck.SpecSectionBody(body, "Acceptance Criteria")
				if unchecked, total := cmdcheck.UncheckedCriteria(criteria); unchecked > 0 {
					fmt.Fprintf(errOut, "warning: %s: %d of %d acceptance criteria are unchecked\n", id, unchecked, total)
				}
			}
			fmt.Fprintf(out, "%s: %s → implemented\n", id, s.Status())
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d spec(s) not marked done", failed)
	}
	return nil
}

// replaceMarkdownSection replaces a level-two section's content, preserving
// the section and all following sections. Missing sections are appended.
func replaceMarkdownSection(body, section, content string) string {
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	start, end := -1, len(lines)
	var fence repo.MarkdownFence
	for i, line := range lines {
		if fence.Contains(line) || !strings.HasPrefix(line, "## ") {
			continue
		}
		name := strings.TrimSpace(line[3:])
		if start < 0 && strings.EqualFold(name, section) {
			start = i
			continue
		}
		if start >= 0 {
			end = i
			break
		}
	}
	replacement := []string{"", content, ""}
	if start < 0 {
		return strings.Join(append(append(lines, "", "## "+section), replacement...), "\n")
	}
	out := append([]string{}, lines[:start+1]...)
	out = append(out, replacement...)
	out = append(out, lines[end:]...)
	return strings.Join(out, "\n")
}
