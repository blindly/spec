package main

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// cmdDone marks executable tasks implemented for work finished outside
// `spec apply` (FEAT-057). It records completion metadata and, optionally,
// a one-line outcome.
func cmdDone(out, errOut io.Writer, args []string) error {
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
		return fmt.Errorf("usage: spec done [--verify] [--result <text>] <TASK-id>...")
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	if verify && len(cfg.Verify) > 0 {
		if err := runVerify(st.Root, cfg, out, errOut); err != nil {
			return fmt.Errorf("verify failed; no tasks marked done: %w", err)
		}
	}
	commit := ""
	if out, err := gitOut(st.Root, "rev-parse", "HEAD"); err == nil {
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
		case s.Type() != "task":
			fmt.Fprintf(out, "%s: %s is not a task\n", id, s.Type())
			failed++
		case s.Status() == "implemented":
			fmt.Fprintf(out, "%s: already implemented\n", id)
		case cfg.isDone(s.Status()):
			fmt.Fprintf(out, "%s: %s — can't mark a finished task done\n", id, s.Status())
			failed++
		default:
			meta := copyMeta(s.Meta)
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
			if err := writeFileAtomic(s.Path, []byte(dumpFrontmatter(meta, body)), 0o644); err != nil {
				fmt.Fprintf(out, "%s: %v\n", id, err)
				failed++
				continue
			}
			fmt.Fprintf(out, "%s: %s → implemented\n", id, s.Status())
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d task(s) not marked done", failed)
	}
	return nil
}

// replaceMarkdownSection replaces a level-two section's content, preserving
// the section and all following sections. Missing sections are appended.
func replaceMarkdownSection(body, section, content string) string {
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	start, end := -1, len(lines)
	var fence markdownFence
	for i, line := range lines {
		if fence.contains(line) || !strings.HasPrefix(line, "## ") {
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
