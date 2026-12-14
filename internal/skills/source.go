package skills

// Source is the resolved source for a skill name; Dir == "" means no
// filesystem source (embedded built-in or unresolved).
type Source struct {
	Dir  string
	Kind string // "repo" | "library" | "built-in"
	Name string
}
