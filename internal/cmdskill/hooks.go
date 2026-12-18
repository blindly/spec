package cmdskill

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

// specHookManifestFile is local generated metadata proving which hooks spec
// installed. It lives inside the hooks dir, never in the working tree.
const specHookManifestFile = ".spec-hooks.json"

type specHookManifestEntry struct {
	SHA256 string `json:"sha256"`
	Source string `json:"source,omitempty"`
}

type specHookManifest struct {
	Hooks map[string]specHookManifestEntry `json:"hooks"`
}

type resolvedSpecHook struct {
	Name       string
	Payload    []byte
	SourceKind string // built-in or repo
}

func specHookPayloadHash(data []byte) string {
	sum := sha256.Sum256(data)
	return fmt.Sprintf("%x", sum)
}

func LoadSpecHookManifest(hooksDir string) specHookManifest {
	m := specHookManifest{Hooks: map[string]specHookManifestEntry{}}
	data, err := os.ReadFile(filepath.Join(hooksDir, specHookManifestFile))
	if err != nil || !json.Valid(data) {
		return m
	}
	_ = json.Unmarshal(data, &m)
	if m.Hooks == nil {
		m.Hooks = map[string]specHookManifestEntry{}
	}
	return m
}

func writeSpecHookManifest(hooksDir string, m specHookManifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return spec.WriteFileAtomic(filepath.Join(hooksDir, specHookManifestFile), append(data, '\n'), 0o644)
}

func validSpecHookName(name string) bool {
	if name == "" || strings.HasPrefix(name, ".") || strings.Contains(name, ".") {
		return false
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			continue
		}
		return false
	}
	return true
}

func cleanFilePath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return filepath.Clean(path)
}

func sameFilePath(a, b string) bool {
	return cleanFilePath(a) == cleanFilePath(b)
}

// SpecHookDirIsSource reports whether git's hooks dir is the repo source dir
// itself. That configuration would make generated install output and source
// the same files, so spec refuses to manage it: snapshots are deliberate.
func SpecHookDirIsSource(root, hooksDir string) bool {
	return sameFilePath(hooksDir, filepath.Join(root, repo.ConfigDir, "hooks"))
}

// KnownGitHookNames is documentary, not a gate: well-formed unknown names
// still install so a newer git can use them, but check warns about typos.
var KnownGitHookNames = StringSet([]string{
	"applypatch-msg", "pre-applypatch", "post-applypatch", "pre-commit",
	"pre-merge-commit", "prepare-commit-msg", "commit-msg", "post-commit",
	"pre-rebase", "post-checkout", "post-merge", "pre-push", "pre-receive",
	"update", "proc-receive", "post-receive", "post-update",
	"reference-transaction", "receive-report", "push-to-checkout", "pre-auto-gc", "post-rewrite",
	"sendemail-validate", "fsmonitor-watchman", "p4-changelist",
	"p4-prepare-changelist", "p4-post-changelist", "p4-pre-submit",
	"post-index-change",
})

// ResolveSpecHooks applies the hook layering model: embedded defaults first,
// then repo-owned files in .spec/hooks replace or extend them. The returned
// order is stable: built-ins in their traditional order, then additional repo
// hooks alphabetically.
func ResolveSpecHooks(root string) ([]resolvedSpecHook, []string) {
	hooks := make([]resolvedSpecHook, 0, len(SpecHookScripts))
	index := map[string]int{}
	for _, h := range SpecHookScripts {
		index[h.Name] = len(hooks)
		hooks = append(hooks, resolvedSpecHook{
			Name: h.Name, Payload: []byte(h.script), SourceKind: "built-in",
		})
	}
	dir := filepath.Join(root, repo.ConfigDir, "hooks")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return hooks, nil
	}
	var ignored []string
	var custom []string
	files := map[string][]byte{}
	for _, e := range entries {
		name := e.Name()
		if !validSpecHookName(name) || e.IsDir() {
			ignored = append(ignored, name)
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			ignored = append(ignored, name)
			continue
		}
		files[name] = data
		if _, ok := index[name]; !ok {
			custom = append(custom, name)
		}
	}
	sort.Strings(custom)
	for _, name := range custom {
		index[name] = len(hooks)
		hooks = append(hooks, resolvedSpecHook{Name: name, SourceKind: "repo"})
	}
	for i := range hooks {
		if data, ok := files[hooks[i].Name]; ok {
			hooks[i].Payload = data
			hooks[i].SourceKind = "repo"
		}
	}
	sort.Strings(ignored)
	return hooks, ignored
}

func hookOwned(data, want []byte, entries map[string]specHookManifestEntry, name string) bool {
	if _, ok := entries[name]; ok {
		return true
	}
	// Legacy trampolines predate the manifest but carry the marker. An exact
	// payload match is also safe to adopt: replacing it with itself changes nothing.
	return bytes.Contains(data, []byte(SpecHookMarker)) || bytes.Equal(data, want)
}

// HookFileState reports one hook's state: "installed", "outdated",
// "missing", or "unmanaged". entries prove ownership for repo hooks whose
// payload need not contain the legacy marker.
func HookFileState(dir, name string, want []byte, entries map[string]specHookManifestEntry) string {
	data, err := os.ReadFile(filepath.Join(dir, name))
	switch {
	case os.IsNotExist(err):
		return "missing"
	case err != nil:
		return ""
	case !hookOwned(data, want, entries, name):
		return "unmanaged"
	case !bytes.Equal(data, want):
		return "outdated"
	default:
		return "installed"
	}
}

// SpecHooksSummary reports all resolved hooks for `spec status`:
// "pre-push: installed, post-checkout: missing (repo)" — "" outside git repos.
func SpecHooksSummary(root string) string {
	info, ok := ResolveGitHooksDir(root)
	if !ok {
		return ""
	}
	if info.Disabled {
		return "hooks disabled by core.hooksPath=" + info.Raw
	}
	dir := info.Dir
	if SpecHookDirIsSource(root, dir) {
		return "hooks dir is .spec/hooks — generated hook installs disabled"
	}
	hooks, ignored := ResolveSpecHooks(root)
	manifest := LoadSpecHookManifest(dir)
	var parts []string
	fix := false
	for _, h := range hooks {
		s := HookFileState(dir, h.Name, h.Payload, manifest.Hooks)
		if s != "installed" {
			fix = true
		}
		label := h.Name + ": " + s
		if h.SourceKind == "repo" {
			label += " (repo)"
		}
		parts = append(parts, label)
	}
	for _, name := range ignored {
		parts = append(parts, name+": ignored")
		fix = true
	}
	line := strings.Join(parts, ", ")
	if fix {
		line += " — 'spec sync' installs/refreshes"
	}
	return line
}

// pathSpecHookSupport probes the spec binary hooks will resolve through
// PATH. present=false means sync cannot know a future hook runtime will lack
// spec; supported=false with present=true is the dangerous version-skew case.
func pathSpecHookSupport() (present, supported bool) {
	path, err := exec.LookPath("spec")
	if err != nil {
		return false, false
	}
	out, _ := exec.Command(path, "hook").CombinedOutput()
	return true, bytes.Contains(out, []byte("usage: spec hook"))
}

// hookNeedsHiddenCommand reports whether a built-in payload delegates to the
// hidden spec hook interface introduced after older releases.
func hookNeedsHiddenCommand(name string) bool {
	return name == "pre-push" || name == "commit-msg"
}

// AccidentalNullHookOutput finds output older Windows binaries wrote after
// joining the absolute POSIX null device onto the repo root. The directory
// name is "null" (two l's); Windows' NUL device is a different spelling.
func AccidentalNullHookOutput(root, activeHooksDir string) string {
	dir := filepath.Join(root, "dev", "null")
	if activeHooksDir != "" && sameFilePath(activeHooksDir, dir) {
		return ""
	}
	if _, err := os.Stat(filepath.Join(dir, specHookManifestFile)); err == nil {
		return dir
	}
	for _, h := range SpecHookScripts {
		data, err := os.ReadFile(filepath.Join(dir, h.Name))
		if err == nil && bytes.Contains(data, []byte(SpecHookMarker)) {
			return dir
		}
	}
	return ""
}

func noteAccidentalNullHookOutput(root, activeHooksDir string, out io.Writer) {
	if dir := AccidentalNullHookOutput(root, activeHooksDir); dir != "" {
		fmt.Fprintf(out, "note: %s contains accidental spec-generated hook output from the null-hooksPath bug — remove it manually after inspection\n", dir)
	}
}

// ensureSpecHooks materializes the resolved hook set into git's hooks dir.
// Repo sources are copied, never linked or executed in place, so a checkout
// cannot silently change hook behavior; sync is the explicit activation step.
// Foreign hooks are left alone, while hooks spec provably installed refresh.
func ensureSpecHooks(root string, out io.Writer) {
	info, ok := ResolveGitHooksDir(root)
	if !ok {
		return
	}
	if info.Disabled {
		fmt.Fprintf(out, "note: git hooks disabled by core.hooksPath=%s — not installing spec hooks\n", info.Raw)
		noteAccidentalNullHookOutput(root, "", out)
		return
	}
	hooksDir := info.Dir
	if SpecHookDirIsSource(root, hooksDir) {
		fmt.Fprintln(out, "note: git hooks dir is .spec/hooks — spec does not install generated hooks into the repo source dir")
		return
	}
	noteAccidentalNullHookOutput(root, hooksDir, out)
	hooks, ignored := ResolveSpecHooks(root)
	for _, name := range ignored {
		fmt.Fprintf(out, "note: .spec/hooks/%s ignored — not a git hook filename\n", name)
	}
	manifest := LoadSpecHookManifest(hooksDir)
	changedManifest := false
	resolved := map[string]bool{}
	specPresent, specSupportsHook := pathSpecHookSupport()
	for _, h := range hooks {
		resolved[h.Name] = true
		hookPath := filepath.Join(hooksDir, h.Name)
		data, err := os.ReadFile(hookPath)
		if err == nil && !hookOwned(data, h.Payload, manifest.Hooks, h.Name) {
			fmt.Fprintf(out, "note: %s is an unmanaged %s hook — left alone\n", hookPath, h.Name)
			continue
		}
		if err != nil && !os.IsNotExist(err) {
			continue
		}
		// Do not replace a working legacy self-contained hook with a
		// trampoline the spec binary on PATH cannot run. A hook already
		// delegating to `spec hook` is not such a legacy hook: refreshing
		// it at least upgrades the failure to explicit compatibility guidance.
		if err == nil && hookNeedsHiddenCommand(h.Name) && h.SourceKind == "built-in" &&
			specPresent && !specSupportsHook && !bytes.Contains(data, []byte("spec hook "+h.Name)) {
			fmt.Fprintf(out, "note: %s left unchanged — spec on PATH predates 'spec hook'; upgrade spec before refreshing hooks\n", hookPath)
			continue
		}
		if err == nil && bytes.Equal(data, h.Payload) {
			entry, ok := manifest.Hooks[h.Name]
			if !ok || entry.SHA256 != specHookPayloadHash(h.Payload) || entry.Source != h.SourceKind {
				manifest.Hooks[h.Name] = specHookManifestEntry{SHA256: specHookPayloadHash(h.Payload), Source: h.SourceKind}
				changedManifest = true
			}
			continue // current
		}
		if err := os.MkdirAll(filepath.Dir(hookPath), 0o755); err != nil {
			continue
		}
		if err := spec.WriteFileAtomic(hookPath, h.Payload, 0o755); err == nil {
			manifest.Hooks[h.Name] = specHookManifestEntry{SHA256: specHookPayloadHash(h.Payload), Source: h.SourceKind}
			changedManifest = true
			fmt.Fprintf(out, "installed %s\n", hookPath)
		}
	}
	// A removed custom hook leaves the resolved set. Remove only the exact
	// generated copy spec installed; local modifications become foreign files.
	for name, entry := range manifest.Hooks {
		if resolved[name] {
			continue
		}
		hookPath := filepath.Join(hooksDir, name)
		data, err := os.ReadFile(hookPath)
		switch {
		case os.IsNotExist(err):
			delete(manifest.Hooks, name)
			changedManifest = true
		case err == nil && specHookPayloadHash(data) == entry.SHA256:
			if err := os.Remove(hookPath); err == nil {
				fmt.Fprintf(out, "removed %s\n", hookPath)
			}
			delete(manifest.Hooks, name)
			changedManifest = true
		case err == nil:
			fmt.Fprintf(out, "note: %s was spec-managed but differs from the installed copy — left alone\n", hookPath)
			delete(manifest.Hooks, name)
			changedManifest = true
		}
	}
	if changedManifest {
		if err := writeSpecHookManifest(hooksDir, manifest); err != nil {
			fmt.Fprintf(out, "note: could not record spec hook ownership metadata: %v\n", err)
		}
	}
}
