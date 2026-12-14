// Package cli holds the spec command implementations, organized by command
// family. The root command package keeps the command table, store/root
// discovery, and thin wrappers that acquire a Store before delegating here.
package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/tabwriter"

	"github.com/blindly/spec/internal/spec"
)

// reqPattern matches requirement ids referenced in project specs.
var reqPattern = regexp.MustCompile(`REQ-\d+`)

// writeJSON encodes v as indented JSON (ADR-006 machine output).
func writeJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func relSlash(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		rel = path
	}
	return filepath.ToSlash(rel)
}

// JSONSpec is one spec in the `spec ls --json` projection.
type JSONSpec struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Status   string `json:"status"`
	Title    string `json:"title"`
	Path     string `json:"path"`
	Archived bool   `json:"archived"`
}

// LSJSON is the `spec ls --json` envelope.
type LSJSON struct {
	All   bool       `json:"all"`
	Paths bool       `json:"paths"`
	Specs []JSONSpec `json:"specs"`
}

// BuildLSJSON builds the `spec ls --json` projection.
func BuildLSJSON(st spec.Store, all, paths bool) LSJSON {
	res := LSJSON{All: all, Paths: paths, Specs: []JSONSpec{}}
	for _, s := range st.Specs() {
		if s.IsIdea() || (s.Archived && !all) {
			continue
		}
		res.Specs = append(res.Specs, JSONSpec{
			ID:       s.ID(),
			Type:     s.Type(),
			Status:   s.Status(),
			Title:    s.Title(),
			Path:     relSlash(st.Root, s.Path),
			Archived: s.Archived,
		})
	}
	return res
}

// List reports specs as a table (or paths, or JSON).
func List(st spec.Store, out, errOut io.Writer, args []string) error {
	var all, paths, asJSON bool
	for _, a := range args {
		switch a {
		case "--all", "-a":
			all = true
		case "--paths":
			paths = true
		case "--json":
			asJSON = true
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	if asJSON {
		return writeJSON(out, BuildLSJSON(st, all, paths))
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	for _, s := range st.Specs() {
		if s.IsIdea() || (s.Archived && !all) {
			continue
		}
		rel, err := filepath.Rel(st.Root, s.Path)
		if err != nil {
			rel = s.Path
		}
		rel = filepath.ToSlash(rel)
		if paths {
			fmt.Fprintln(w, rel)
			continue
		}
		note := ""
		if s.Archived {
			note = " (archived)"
		}
		fmt.Fprintf(w, "%s\t%s\t%s%s\t%s\t%s\n", s.ID(), s.Type(), s.Status(), note, s.Title(), rel)
	}
	return w.Flush()
}

// Search reports lines matching query across every spec file.
func Search(st spec.Store, out, errOut io.Writer, query string) error {
	q := strings.ToLower(query)
	found := false
	for _, s := range st.Specs() {
		data, _ := os.ReadFile(s.Path)
		rel := relSlash(st.Root, s.Path)
		header := false
		for i, line := range strings.Split(spec.ToUTF8(data), "\n") {
			if !strings.Contains(strings.ToLower(line), q) {
				continue
			}
			if !header {
				mark := ""
				if s.Archived {
					mark = "  [archived]"
				}
				fmt.Fprintf(out, "%s  %s  %s%s\n", s.ID(), s.Status(), rel, mark)
				header = true
				found = true
			}
			fmt.Fprintf(out, "    %d: %s\n", i+1, strings.TrimSpace(line))
		}
	}
	if !found {
		fmt.Fprintln(out, "No matches.")
	}
	return nil
}

// Export writes a JSON inventory of every spec to file (or stdout).
func Export(st spec.Store, out, errOut io.Writer, file string) error {
	type entry struct {
		ID     string   `json:"id"`
		Title  string   `json:"title"`
		Type   string   `json:"type"`
		Status string   `json:"status"`
		Path   string   `json:"path"`
		Deps   []string `json:"depends_on,omitempty"`
	}
	var list []entry
	for _, s := range st.Specs() {
		list = append(list, entry{s.ID(), s.Title(), s.Type(), s.Status(), relSlash(st.Root, s.Path), s.Field("depends_on")})
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	if file == "" || file == "-" {
		fmt.Fprintln(out, string(data))
		return nil
	}
	if err := os.WriteFile(file, data, 0o644); err != nil {
		return err
	}
	fmt.Fprintln(out, "Exported", len(list), "specs ->", file)
	return nil
}

// Trace reports REQ coverage: each requirement id and the features that
// reference it.
func Trace(st spec.Store, out, errOut io.Writer) error {
	specs := st.Specs()
	reqs := map[string]string{} // req id -> defining spec
	var order []string
	for _, s := range specs {
		if s.Type() != "project" {
			continue
		}
		for _, m := range reqPattern.FindAllString(s.Body, -1) {
			if _, ok := reqs[m]; !ok {
				reqs[m] = s.ID()
				order = append(order, m)
			}
		}
	}
	if len(order) == 0 {
		fmt.Fprintln(out, "No requirements found in project specs.")
		return nil
	}
	covered := 0
	fmt.Fprintf(out, "%-9s %-10s %s\n", "REQ", "DEFINED-IN", "IMPLEMENTED-BY")
	for _, req := range order {
		var impls []string
		for _, s := range specs {
			if s.Type() != "feature" {
				continue
			}
			// archived features still count as coverage (the work happened)
			for _, m := range reqPattern.FindAllString(s.Body, -1) {
				if m == req {
					label := s.ID()
					if s.Archived {
						label += " (archived)"
					}
					impls = append(impls, label)
					break
				}
			}
		}
		if len(impls) > 0 {
			covered++
		}
		label := strings.Join(impls, ", ")
		if label == "" {
			label = "—"
		}
		fmt.Fprintf(out, "%-9s %-10s %s\n", req, reqs[req], label)
	}
	fmt.Fprintf(out, "\nCoverage: %d/%d requirements traced to features\n", covered, len(order))
	return nil
}
