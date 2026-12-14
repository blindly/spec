package skills

import "os"

// Resolver supplies the layout and policy hooks for source resolution so
// the resolution chain can live here without importing repo config.
type Resolver struct {
	RepoSkillDir func(name string) string
	LibraryDir   func(name string) string
	Managed      func(name string) bool
	Enabled      func(name string) bool
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// Resolve applies the install-time chain: repo skill → physical library for
// managed operational skills → enabled skills: entry → library → embedded
// fallback (managed operational skills only). An enabled name whose library
// entry is gone resolves to no source (orphaned).
func (r Resolver) Resolve(name string) Source {
	if d := r.RepoSkillDir(name); isDir(d) {
		return Source{Dir: d, Kind: "repo", Name: name}
	}
	if r.Managed(name) {
		if d := r.LibraryDir(name); isDir(d) {
			return Source{Dir: d, Kind: "library", Name: name}
		}
		return Source{Kind: "built-in", Name: name}
	}
	if r.Enabled(name) {
		if d := r.LibraryDir(name); isDir(d) {
			return Source{Dir: d, Kind: "library", Name: name}
		}
		return Source{Name: name}
	}
	return Source{Name: name}
}

// Global is the global-scope resolution: user-level installs are always
// sourced from the library (or the embedded bootstrap for managed skills).
// Repo-owned shadowing is repo-scope only — global sync has no repo context,
// so the library is the canonical source at global scope.
func (r Resolver) Global(name string) Source {
	if d := r.LibraryDir(name); isDir(d) {
		return Source{Dir: d, Kind: "library", Name: name}
	}
	if r.Managed(name) {
		return Source{Kind: "built-in", Name: name}
	}
	return Source{Name: name}
}

// Readable resolves for view/edit/refine: repo skill → library → built-in,
// ignoring skills: membership (a library skill needn't be enabled to be read
// or refined).
func (r Resolver) Readable(name string) Source {
	if d := r.RepoSkillDir(name); isDir(d) {
		return Source{Dir: d, Kind: "repo", Name: name}
	}
	if d := r.LibraryDir(name); isDir(d) {
		return Source{Dir: d, Kind: "library", Name: name}
	}
	if r.Managed(name) {
		return Source{Kind: "built-in", Name: name}
	}
	return Source{Name: name}
}
