package cmdcheck

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

func CmdValidate(out, errOut io.Writer) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	specs := st.Specs()
	errs := 0
	fail := func(format string, args ...any) {
		fmt.Fprintf(out, "FAIL  "+format+"\n", args...)
		errs++
	}
	ids := map[string]bool{}
	for _, s := range specs {
		rel, _ := filepath.Rel(st.Root, s.Path)
		rel = filepath.ToSlash(rel)
		if s.ID() == "" {
			fail("%s: missing id", rel)
		} else if ids[s.ID()] {
			fail("%s: duplicate id %s", rel, s.ID())
		}
		ids[s.ID()] = true
		if s.Type() == "" {
			fail("%s: missing type", rel)
		}
		// type must agree with the id prefix and the directory it lives in
		if prefix, ok := repo.Prefixes[s.Type()]; ok {
			if !strings.HasPrefix(s.ID(), prefix+"-") {
				fail("%s (%s): type %s doesn't match id prefix (want %s-xxx)", rel, s.ID(), s.Type(), prefix)
			}
			if top := st.TypeDirOf(s); top != spec.TypeDir(s.Type()) {
				fail("%s (%s): type %s doesn't match directory %s (want specs/%s or specs/%s/%s)",
					rel, s.ID(), s.Type(), top, spec.TypeDir(s.Type()), repo.ArchiveDirName, spec.TypeDir(s.Type()))
			}
		}
		if !cfg.ValidStatusFor(s.Type(), s.Status()) {
			fail("%s (%s): unknown status %q (valid for %s: %s)", rel, s.ID(), s.Status(), s.Type(), strings.Join(cfg.StatusesFor(s.Type()), ", "))
		}
		if s.Type() == "task" {
			kinds := s.Field("kind")
			if len(kinds) > 1 {
				fail("%s (%s): task kind must have a single value", rel, s.ID())
			}
			for _, kind := range kinds {
				if !repo.ValidTaskKinds[kind] {
					fail("%s (%s): unknown task kind %q (want bug|refactor|migration|investigation|chore)", rel, s.ID(), kind)
				}
			}
		}
		for _, sec := range repo.RequiredSectionsFor(st.Root, s.Type()) {
			found := false
			for _, have := range s.Sections() {
				if strings.EqualFold(have, sec) {
					found = true
				}
			}
			if !found {
				fail("%s (%s): missing section %q", rel, s.ID(), sec)
			}
		}
	}
	for _, s := range specs {
		for _, dep := range s.Field("depends_on") {
			if _, ok := ParseCrossRepoRef(dep); ok {
				// Cross-repo refs are resolved against local sibling repos;
				// a missing sibling is a warning (spec check), not a hard
				// validation failure — the checkout may be absent here.
				continue
			}
			if st.Get(dep) == nil {
				fail("%s: depends_on references unknown spec %s", s.ID(), dep)
			}
		}
	}
	if c := repo.FindCycle(specs); c != nil {
		fail("dependency cycle: %s", strings.Join(c, " -> "))
	}
	// Requirement traceability: every REQ defined in project specs should be
	// referenced by at least one feature, and feature references must exist.
	defined := map[string]bool{}
	for _, s := range specs {
		if s.Type() == "project" {
			for _, m := range repo.ReqPattern.FindAllString(s.Body, -1) {
				defined[m] = true
			}
		}
	}
	for _, s := range specs {
		if s.Type() != "feature" {
			continue
		}
		for _, m := range repo.ReqPattern.FindAllString(s.Body, -1) {
			if !defined[m] {
				fail("%s: references undefined requirement %s", s.ID(), m)
			}
		}
	}
	if errs == 0 {
		fmt.Fprintf(out, "OK  %d specs valid\n", len(specs))
		return nil
	}
	return fmt.Errorf("%d validation error(s)", errs)
}
