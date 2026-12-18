package cmdspec

import (
	"fmt"
	"io"
	"strings"

	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

func CmdDefer(out io.Writer, args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("usage: spec defer <id> [reason...]")
	}
	reason := strings.TrimSpace(strings.Join(args[1:], " "))
	if strings.ContainsAny(reason, "\r\n") {
		return fmt.Errorf("deferral reason must be a single line")
	}
	if reason != "" {
		// Plain frontmatter values such as "[a, b]" and ">" have special syntax.
		meta, _ := spec.ParseFrontmatter("---\ndeferred_reason: " + reason + "\n---\n")
		if spec.MetaGet(meta, "deferred_reason", "") != reason {
			return fmt.Errorf("deferral reason must be plain text, not a frontmatter list or block marker")
		}
	}
	s, err := deferralTarget(args[0])
	if err != nil {
		return err
	}
	if s.IsDeferred() && (reason == "" || reason == spec.MetaGet(s.Meta, "deferred_reason", "")) {
		return nil
	}
	kv := map[string][]string{"deferred": {"true"}}
	if reason != "" {
		kv["deferred_reason"] = []string{reason}
	}
	if err := repo.SetSpecMeta(s, kv); err != nil {
		return fmt.Errorf("defer %s: %w", s.ID(), err)
	}
	fmt.Fprintf(out, "Deferred %s\n", s.ID())
	return nil
}

func CmdUndefer(out io.Writer, args []string) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("usage: spec undefer <id>")
	}
	s, err := deferralTarget(args[0])
	if err != nil {
		return err
	}
	_, marked := s.Meta["deferred"]
	_, hasReason := s.Meta["deferred_reason"]
	if !marked && !hasReason {
		return nil
	}
	if err := repo.SetSpecMeta(s, map[string][]string{"deferred": nil, "deferred_reason": nil}); err != nil {
		return fmt.Errorf("undefer %s: %w", s.ID(), err)
	}
	fmt.Fprintf(out, "Undeferred %s\n", s.ID())
	return nil
}

func deferralTarget(id string) (*spec.Spec, error) {
	st, err := repo.MustStore()
	if err != nil {
		return nil, err
	}
	s := st.Get(id)
	if s == nil {
		return nil, fmt.Errorf("no spec with id %s", id)
	}
	if s.Archived {
		return nil, fmt.Errorf("%s is archived — run spec unarchive %s first", id, id)
	}
	return s, nil
}
