package cmdspec

import (
	"fmt"
	"io"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
)

// CmdAccept marks specs accepted — the human approval that lets bare
// `spec apply` run them (FEAT-040). Per-id problems are reported and
// skipped; the exit is non-zero naming the count. Configured pre-accept
// hooks run after structural eligibility filtering but before placeholder
// validation and status writes, so approval uses the hook-prepared content.
func CmdAccept(out, errOut io.Writer, ids []string) error {
	if len(ids) == 0 {
		return fmt.Errorf("usage: spec accept <id>...")
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	failed := 0
	var candidates []string
	for _, id := range ids {
		s := st.Get(id)
		switch {
		case s == nil:
			fmt.Fprintf(out, "%s: no such spec\n", id)
			failed++
		case s.Archived:
			fmt.Fprintf(out, "%s: archived — spec unarchive %s first\n", id, id)
			failed++
		case s.IsIdea():
			fmt.Fprintf(out, "%s: an idea — spec promote %s <type> first\n", id, id)
			failed++
		case !cfg.ValidStatusFor(s.Type(), "accepted"):
			fmt.Fprintf(out, "%s: %s specs have no 'accepted' status in this repo's config\n", id, s.Type())
			failed++
		case s.Status() == "accepted":
			fmt.Fprintf(out, "%s: already accepted\n", id)
		case cfg.IsDone(s.Status()) || s.Status() == "implemented":
			fmt.Fprintf(out, "%s: %s — can't accept a finished spec\n", id, s.Status())
			failed++
		default:
			candidates = append(candidates, id)
		}
	}

	if len(candidates) > 0 {
		if err := runPreAcceptHooks(st, cfg, candidates, out, errOut); err != nil {
			return err
		}
	}

	for _, id := range candidates {
		s := st.Get(id)
		switch {
		case s == nil:
			fmt.Fprintf(out, "%s: removed by pre-accept hook\n", id)
			failed++
		case s.Archived:
			fmt.Fprintf(out, "%s: archived by pre-accept hook — can't accept\n", id)
			failed++
		case s.IsIdea():
			fmt.Fprintf(out, "%s: an idea after pre-accept hook — can't accept\n", id)
			failed++
		case !cfg.ValidStatusFor(s.Type(), "accepted"):
			fmt.Fprintf(out, "%s: %s specs have no 'accepted' status in this repo's config\n", id, s.Type())
			failed++
		case s.Status() == "accepted":
			fmt.Fprintf(out, "%s: already accepted\n", id)
		case cfg.IsDone(s.Status()) || s.Status() == "implemented":
			fmt.Fprintf(out, "%s: %s — can't accept a finished spec\n", id, s.Status())
			failed++
		default:
			if findings := cmdcheck.UnresolvedPlaceholders(s.Body); len(findings) > 0 {
				fmt.Fprintf(out, "%s: unresolved template placeholder(s) — fix them before accepting:%s\n", id, cmdcheck.FormatPlaceholderFindings(findings))
				failed++
				continue
			}
			prev := s.Status()
			if err := repo.SetSpecMeta(s, map[string][]string{"status": {"accepted"}}); err != nil {
				fmt.Fprintf(out, "%s: %v\n", id, err)
				failed++
				continue
			}
			fmt.Fprintf(out, "%s: %s → accepted\n", id, prev)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d spec(s) not accepted", failed)
	}
	return nil
}
