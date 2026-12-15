package main

// spec config suggest — inspect the repo and propose .spec/config.yml
// entries (build, verify, pre_commit, deploy, clean, agent, release) with the
// evidence each came from. Reuses describe.go's detection machinery so
// the two commands can't disagree about what the stack is.

import (
	"fmt"
	agentpkg "github.com/blindly/spec/internal/agent"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// suggestion is one candidate config key, its rendered yaml value, and
// the evidence that produced it.
type suggestion struct {
	key    string
	value  string
	reason string
}

func suggestionRisk(key string) (class, explanation string, optIn bool) {
	switch key {
	case "verify", "pre_commit":
		return "checks", "expected checks; commands may still have side effects", false
	case "build":
		return "local-write", "produces local artifacts", false
	case "clean":
		return "destructive", "may delete files", true
	case "deploy", "release":
		return "external", "may publish or affect external systems", true
	case "agent":
		return "automation", "enables later agent execution", true
	default:
		return "unknown", "effects not classified", true
	}
}

// ciCommandShapes maps a workflow run: line to a config bucket. The whole
// run line becomes the suggested command — CI already expresses the repo's
// real build/test/lint invocations better than defaults can.
var ciCommandShapes = []struct {
	bucket  string
	pattern *regexp.Regexp
}{
	{"pre_commit", regexp.MustCompile(`gofmt|go vet|golangci|cargo fmt|cargo clippy|ruff|biome|eslint|prettier|flake8|mypy|shellcheck|tsc --noEmit`)},
	{"build", regexp.MustCompile(`go build|cargo build|npm run build|pnpm (run )?build|yarn build|bun run build|make build|uv build|poetry build`)},
	{"verify", regexp.MustCompile(`go test|cargo test|npm test|pnpm (run )?test|yarn test|bun run test|pytest|vitest|make test`)},
	{"deploy", regexp.MustCompile(`fly deploy|netlify deploy|vercel --prod|wrangler deploy|make deploy`)},
}

var ciRunRe = regexp.MustCompile(`(?m)^\s*-?\s*run:\s+(.+?)\s*$`)

// suggestConfig returns the candidate config entries for root, strongest
// evidence first: CI workflow steps, then manifest/ecosystem defaults,
// Makefile targets, hosting configs, and agent binaries on PATH.
func suggestConfig(root string) []suggestion {
	buckets := map[string][]string{}
	reasons := map[string][]string{}
	add := func(bucket, cmd, reason string) {
		for _, c := range buckets[bucket] {
			if c == cmd {
				return
			}
		}
		buckets[bucket] = append(buckets[bucket], cmd)
		for _, r := range reasons[bucket] {
			if r == reason {
				return
			}
		}
		reasons[bucket] = append(reasons[bucket], reason)
	}

	ciSuggest(root, add)
	manifestSuggest(root, buckets, add)
	makefileSuggest(root, buckets, add)
	deploySuggest(root, add)
	if dirExists(filepath.Join(root, configDir)) {
		add("verify", "spec validate", ".spec/")
		add("verify", "spec check", ".spec/")
	}

	var out []suggestion
	for _, key := range []string{"build", "verify", "pre_commit", "deploy"} {
		if cmds := buckets[key]; len(cmds) > 0 {
			out = append(out, suggestion{key, "[" + strings.Join(cmds, ", ") + "]", strings.Join(reasons[key], ", ")})
		}
	}
	for _, name := range []string{"claude", "devin", "gemini", "codex", "aider", "opencode", "amp", "cline", "vibe", "freehand"} {
		if _, err := exec.LookPath(name); err == nil {
			out = append(out, suggestion{"agent", name, name + " on PATH"})
			break
		}
	}
	if fileExists(filepath.Join(root, "VERSION")) {
		if ev := releaseEvidence(root); ev != "" {
			out = append(out, suggestion{"release", "true", "VERSION + " + ev})
		}
	}
	return out
}

// releaseCiRe matches workflow content that ships binaries or releases —
// cross-compile matrices, goreleaser, gh-release actions.
var releaseCiRe = regexp.MustCompile(`GOOS|GOARCH|goreleaser|gh release|action-gh-release`)

var makefileReleaseRe = regexp.MustCompile(`(?m)^release\s*:`)

// releaseEvidence reports why a repo looks like it actually cuts
// releases — release is reserved for binaries: a VERSION file alone is
// not evidence (libraries stamp it too, only for the version stamp).
func releaseEvidence(root string) string {
	dir := filepath.Join(root, ".github", "workflows")
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if strings.HasPrefix(e.Name(), "release") {
				return e.Name()
			}
			if data, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil && releaseCiRe.Match(data) {
				return e.Name()
			}
		}
	}
	for _, f := range []string{".goreleaser.yml", ".goreleaser.yaml"} {
		if fileExists(filepath.Join(root, f)) {
			return f
		}
	}
	if data, err := os.ReadFile(filepath.Join(root, "Makefile")); err == nil && makefileReleaseRe.Match(data) {
		return "Makefile: release"
	}
	return ""
}

// ciSuggest mines .github/workflows/*.yml run: lines. Shell constructs
// ($(), |, quotes) get wrapped in sh -c — config commands are argv-split,
// not shell-parsed.
func ciSuggest(root string, add func(bucket, cmd, reason string)) {
	dir := filepath.Join(root, ".github", "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || (!strings.HasSuffix(e.Name(), ".yml") && !strings.HasSuffix(e.Name(), ".yaml")) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		for _, m := range ciRunRe.FindAllSubmatch(data, -1) {
			line := strings.TrimSpace(string(m[1]))
			if line == "" || line == "|" || line == ">" || strings.Contains(line, "${{") || strings.HasPrefix(line, "#") {
				continue // multiline blocks and expression-dependent steps skipped
			}
			for _, shape := range ciCommandShapes {
				if shape.pattern.MatchString(line) {
					add(shape.bucket, asArgv(line), e.Name())
					break
				}
			}
		}
	}
}

// asArgv makes a CI run line safe as a config command: plain argv when
// it's shell-free, sh -c '...' when it needs a real shell.
func asArgv(line string) string {
	if strings.ContainsAny(line, "$|>&;'`\"{}") {
		return "sh -c '" + strings.ReplaceAll(line, "'", `'"'"'`) + "'"
	}
	return line
}

// manifestSuggest fills buckets CI didn't cover, using ecosystem
// defaults derived from the manifests describe.go detects.
func manifestSuggest(root string, buckets map[string][]string, add func(bucket, cmd, reason string)) {
	empty := func(b string) bool { return len(buckets[b]) == 0 }

	if data, err := os.ReadFile(filepath.Join(root, "go.mod")); err == nil {
		name := filepath.Base(root)
		if m := regexp.MustCompile(`(?m)^module\s+(\S+)`).FindSubmatch(data); m != nil {
			name = filepath.Base(string(m[1]))
		}
		if empty("build") {
			add("build", "go build -o "+name+" .", "go.mod")
		}
		if empty("verify") {
			add("verify", "go test ./...", "go.mod")
		}
		if empty("pre_commit") {
			add("pre_commit", `sh -c 'test -z "$(gofmt -l .)"'`, "go.mod")
			add("pre_commit", "go vet ./...", "go.mod")
		}
	}
	if pkg, err := readPkg(root); err == nil {
		pm := suggestPackageManager(root, pkg)
		run := func(script string) string {
			if pm == "npm" || pm == "bun" {
				return pm + " run " + script
			}
			return pm + " " + script
		}
		for script := range pkg.scripts() {
			switch {
			case script == "build" && empty("build"):
				add("build", run(script), "package.json scripts")
			case script == "test" && empty("verify"):
				add("verify", run(script), "package.json scripts")
			case (script == "lint" || script == "check" || script == "format" || script == "typecheck") && empty("pre_commit"):
				add("pre_commit", run(script), "package.json scripts")
			}
		}
	}
	if fileExists(filepath.Join(root, "pyproject.toml")) {
		tools := pyprojectTools(root)
		prefix := ""
		if tools["uv"] || fileExists(filepath.Join(root, "uv.lock")) {
			prefix = "uv run "
		} else if tools["poetry"] || fileExists(filepath.Join(root, "poetry.lock")) {
			prefix = "poetry run "
		}
		if tools["pytest"] && empty("verify") {
			add("verify", prefix+"pytest", "pyproject.toml [tool.pytest]")
		}
		if empty("pre_commit") {
			if tools["ruff"] {
				add("pre_commit", prefix+"ruff check", "pyproject.toml [tool.ruff]")
			}
			if tools["black"] {
				add("pre_commit", prefix+"black --check .", "pyproject.toml [tool.black]")
			}
			if tools["mypy"] {
				add("pre_commit", prefix+"mypy .", "pyproject.toml [tool.mypy]")
			}
		}
	}
	if fileExists(filepath.Join(root, "Cargo.toml")) {
		if empty("build") {
			add("build", "cargo build", "Cargo.toml")
		}
		if empty("verify") {
			add("verify", "cargo test", "Cargo.toml")
		}
		if empty("pre_commit") {
			add("pre_commit", "cargo fmt --check", "Cargo.toml")
			add("pre_commit", "cargo clippy", "Cargo.toml")
		}
	}
}

// Keep cleanup and other script suggestions on the same package-manager
// precedence: packageManager, then root lockfiles, then npm.
func suggestPackageManager(root string, pkg pkgJSON) string {
	if pm, _ := pkg["packageManager"].(string); pm != "" {
		name, _, _ := strings.Cut(pm, "@")
		return name
	}
	if inferred := inferPM(root); !strings.HasPrefix(inferred, "unknown") {
		name, _, _ := strings.Cut(inferred, " ")
		return name
	}
	return "npm"
}

// repoPMPinned reports the repo's pinned node package manager, or "" when
// nothing indicates one (plain npm default needs no normalization).
func repoPMPinned(root string) string {
	if pkg, err := readPkg(root); err == nil {
		if pm, _ := pkg["packageManager"].(string); pm != "" {
			name, _, _ := strings.Cut(pm, "@")
			return name
		}
	}
	if inferred := inferPM(root); !strings.HasPrefix(inferred, "unknown") {
		name, _, _ := strings.Cut(inferred, " ")
		return name
	}
	return ""
}

// npmBuiltins are npm subcommands that must never be mistaken for package
// scripts. Script shortcuts (test/start/stop/restart) are absent — they
// rewrite as scripts when package.json declares them.
var npmBuiltins = map[string]bool{
	"install": true, "i": true, "ci": true, "publish": true, "unpublish": true,
	"pack": true, "version": true, "exec": true, "init": true, "config": true,
	"cache": true, "audit": true, "fund": true, "update": true, "up": true,
	"uninstall": true, "remove": true, "rm": true, "link": true, "ln": true,
	"prune": true, "dedupe": true, "rebuild": true, "login": true, "logout": true,
	"whoami": true, "doctor": true, "search": true, "view": true, "info": true,
	"ls": true, "list": true, "outdated": true, "owner": true, "access": true,
	"deprecate": true, "dist-tag": true, "hook": true, "org": true, "team": true,
	"token": true, "profile": true, "star": true, "stars": true, "bin": true,
	"prefix": true, "root": true, "edit": true, "explore": true, "docs": true,
	"repo": true, "bugs": true, "help": true, "run": true, "run-script": true,
}

// rewritePMCommand rewrites leading npm-family shapes to the repo's pinned
// package manager. Only unambiguous forms are touched: npm run <script>,
// npm <script> for declared scripts, and a direct npx <tool> invocation.
func rewritePMCommand(cmd, pm string, scripts map[string]bool) (string, bool) {
	fields := strings.Fields(cmd)
	if len(fields) < 2 {
		return cmd, false
	}
	tail := func(from int) string {
		if len(fields) > from {
			return " " + strings.Join(fields[from:], " ")
		}
		return ""
	}
	switch fields[0] {
	case "npm":
		switch {
		case fields[1] == "run" && len(fields) >= 3:
			return pm + " run " + strings.Join(fields[2:], " "), true
		case scripts[fields[1]] && !npmBuiltins[fields[1]]:
			return pm + " " + fields[1] + tail(2), true
		}
	case "npx":
		// Direct tool invocation only — npx flags (-p, -c, …) have no
		// uniform equivalent. yarn classic has no dlx at all.
		if !strings.HasPrefix(fields[1], "-") {
			switch pm {
			case "pnpm":
				return "pnpm dlx " + strings.Join(fields[1:], " "), true
			case "bun":
				return "bunx " + strings.Join(fields[1:], " "), true
			}
		}
	}
	return cmd, false
}

// normalizePMCommands rewrites npm-family commands in suggestions when the
// repo is pinned to pnpm, yarn, or bun, and returns one audit note per
// rewrite. Conservative: install/ci invocations, mid-command occurrences,
// and sh -c payloads pass through unchanged.
func normalizePMCommands(root string, sugs []suggestion) []string {
	pm := repoPMPinned(root)
	if pm != "pnpm" && pm != "yarn" && pm != "bun" {
		return nil
	}
	scripts := map[string]bool{}
	if pkg, err := readPkg(root); err == nil {
		for name := range pkg.scripts() {
			scripts[name] = true
		}
	}
	var notes []string
	for i := range sugs {
		items := parseList(sugs[i].value)
		if items == nil {
			continue
		}
		changed := false
		for j, cmd := range items {
			if rw, ok := rewritePMCommand(cmd, pm, scripts); ok {
				notes = append(notes, fmt.Sprintf("rewrote npm→%s in %s: %s → %s", pm, sugs[i].key, cmd, rw))
				items[j] = rw
				changed = true
			}
		}
		if changed {
			sugs[i].value = "[" + strings.Join(items, ", ") + "]"
		}
	}
	return notes
}

// cleanSuggestion uses only root evidence, never script bodies or recipes.
// A cached scan may narrow the set, but never supply commands or citations.
func cleanSuggestion(root string, cached *suggestion) *suggestion {
	var reviewed, commands, evidence []string
	if cached != nil {
		reviewed = parseList(cached.value)
	}
	add := func(cmd, source string) {
		if cached == nil || containsStr(reviewed, cmd) {
			commands = append(commands, cmd)
			evidence = append(evidence, source)
		}
	}
	if rootEvidenceFile(root, "package.json") {
		if pkg, err := readPkg(root); err == nil {
			if _, ok := pkg.scripts()["clean"].(string); ok {
				switch pm := suggestPackageManager(root, pkg); pm {
				case "npm", "pnpm", "yarn", "bun":
					add(pm+" run clean", "package.json: scripts.clean")
				}
			}
		}
	}
	if rootEvidenceFile(root, "Makefile") {
		if data, err := os.ReadFile(filepath.Join(root, "Makefile")); err == nil && hasMakeCleanTarget(string(data)) {
			add("make clean", "Makefile: clean target")
		}
	}
	if len(commands) == 0 {
		return nil
	}
	return &suggestion{"clean", "[" + strings.Join(commands, ", ") + "]", strings.Join(evidence, ", ")}
}

func rootEvidenceFile(root, name string) bool {
	info, err := os.Lstat(filepath.Join(root, name))
	return err == nil && info.Mode().IsRegular()
}

var makeCleanRuleRe = regexp.MustCompile(`^([\w./%+-]+[ \t]+)*clean([ \t]+[\w./%+-]+)*[ \t]*&?::?([ \t]*[^ \t:].*)?$`)
var makeDefineRe = regexp.MustCompile(`^((override|export|private|unexport)[ \t]+)*define[ \t]+`)
var makeRecipePrefixRe = regexp.MustCompile(`^(?:(?:override|export|private|unexport)[ \t]+)*\.RECIPEPREFIX[ \t]*([:+?!]*=)[ \t]*(.*)$`)

// Read ordinary literal rules without evaluating make syntax: even a make
// dry run can evaluate shell expressions. Ignore recipes and define bodies.
func hasMakeCleanTarget(data string) bool {
	data = strings.NewReplacer("\\\r\n", " ", "\\\n", " ").Replace(data)
	defines, recipePrefix := 0, byte('\t')
	for _, line := range strings.Split(data, "\n") {
		if len(line) > 0 && line[0] == recipePrefix {
			continue
		}
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)
		switch {
		case makeDefineRe.MatchString(line):
			defines++
		case line == "endef" && defines > 0:
			defines--
		case defines > 0:
			continue
		default:
			if assignment := makeRecipePrefixRe.FindStringSubmatch(line); assignment != nil {
				// Handle literal replacements; do not guess a computed prefix.
				if strings.ContainsAny(assignment[1], "+?!") || strings.ContainsAny(assignment[2], `$\`) {
					return false
				}
				recipePrefix = '\t'
				if assignment[2] != "" {
					recipePrefix = assignment[2][0]
				}
				continue
			}
			rule, _, _ := strings.Cut(line, ";")
			// Variable assignments do not establish a rule for the target.
			if !strings.Contains(rule, "=") && makeCleanRuleRe.MatchString(rule) {
				return true
			}
		}
	}
	return false
}

var makefileTargets = map[string]string{
	"build": "build", "test": "verify",
	"lint": "pre_commit", "check": "pre_commit", "fmt": "pre_commit",
	"vet": "pre_commit", "format": "pre_commit", "deploy": "deploy",
}

// makefileSuggest fills still-empty buckets from conventional Makefile
// target names.
func makefileSuggest(root string, buckets map[string][]string, add func(bucket, cmd, reason string)) {
	data, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		return
	}
	targetRe := regexp.MustCompile(`(?m)^([A-Za-z][\w-]*)\s*:(?:\s|$)`)
	for _, m := range targetRe.FindAllSubmatch(data, -1) {
		name := string(m[1])
		if bucket, ok := makefileTargets[name]; ok && len(buckets[bucket]) == 0 {
			add(bucket, "make "+name, "Makefile: "+name)
		}
	}
}

// deploySuggest maps hosting configs to their deploy command.
func deploySuggest(root string, add func(bucket, cmd, reason string)) {
	for _, d := range []struct{ file, cmd string }{
		{"fly.toml", "fly deploy"},
		{"netlify.toml", "netlify deploy --prod"},
		{"vercel.json", "vercel --prod"},
		{"wrangler.toml", "wrangler deploy"},
	} {
		if fileExists(filepath.Join(root, d.file)) {
			add("deploy", d.cmd, d.file)
		}
	}
}

// configuredValue reports the effective value for a key suggest produces,
// so already-set keys are reported instead of re-suggested.
func configuredValue(cfg Config, key string) string {
	list := func(xs []string) string {
		if len(xs) == 0 {
			return ""
		}
		return "[" + strings.Join(xs, ", ") + "]"
	}
	switch key {
	case "build":
		return list(cfg.Build)
	case "verify":
		if len(cfg.Verify) != 0 {
			return formatVerifyConfig(cfg.Verify)
		}
		return ""
	case "pre_commit":
		return list(cfg.PreCommit)
	case "clean":
		// An explicit [] is effective configuration, even though it
		// produces the same empty command slice as an unset key.
		if v := list(cfg.Clean); v != "" {
			return v
		}
		for _, file := range cfg.AgentFiles {
			if _, ok := file.Raw[key]; ok {
				return "[]"
			}
		}
	case "deploy":
		return list(cfg.Deploy)
	case "audit":
		return list(cfg.Audit)
	case "agent":
		return cfg.Agent
	case "release":
		if cfg.Release {
			return "true"
		}
	}
	return ""
}

// agentSuggestKeys excludes clean, which requires deterministic evidence.
var agentSuggestKeys = map[string]bool{
	"build": true, "verify": true, "pre_commit": true,
	"deploy": true, "agent": true, "release": true,
}

const suggestPrompt = `Inspect this repository and suggest entries for its .spec/config.yml —
the config of the spec CLI. Suggestable keys:

  build: [cmd, ...]       — produce artifacts (spec build)
  verify: [cmd, ...]      — the full check suite (spec verify, run after spec apply)
  pre_commit: [cmd, ...]  — fast checks only (spec commit, pre-commit hook)
  deploy: [cmd, ...]      — dependent pipeline steps (spec deploy)
  release: true           — opt into spec release tagging — only when the
                            repo actually ships releases (a binary, release
                            workflow, goreleaser); a VERSION file alone is
                            not evidence

Rules:
- commands are argv-split, NOT shell-parsed — wrap anything needing a
  shell (pipes, $(), redirection) as sh -c '...'
- read the actual repo: CI workflows, manifests, scripts, tool configs,
  layout — do not guess
- pre_commit stays cheap (lint/format/static); the full test suite goes
  in verify
- use the repo's node package manager for every node command — check the
  packageManager field and lockfiles: pnpm repos get pnpm run / pnpm dlx,
  yarn repos yarn, bun repos bun run / bunx; never emit npm or npx when
  the repo is pinned to another manager
- if the repo is spec-managed (has .spec/), include spec validate and
  spec check in verify
- omit keys with no evidence
- every line's evidence must cite checkable sources, comma-separated:
  repo-relative paths (go.mod, .github/workflows/ci.yml, .spec/),
  manifest details (package.json: scripts.build, Makefile: test
  target), or a binary on PATH (claude on PATH). Lines whose evidence
  has no verifiable citation are dropped, so never emit a suggestion
  you cannot ground in a file or binary you actually saw.
- do not suggest or run cleanup commands; clean is detected separately

Output ONLY lines in this exact format — no prose, no fences:
key: value    # evidence
`

var sugLineRe = regexp.MustCompile(`^([a-z_]+):\s*(.+?)\s*$`)

// evidenceSepRe splits a reason into individual citations.
var evidenceSepRe = regexp.MustCompile(`\s*(?:,|\+)\s*`)

// knownEvidenceNames are extension-less repo files an evidence item may
// cite by name.
var knownEvidenceNames = map[string]bool{
	"Makefile": true, "VERSION": true, "Dockerfile": true,
	"GNUmakefile": true, "makefile": true,
}

var evidenceExtRe = regexp.MustCompile(`\.(yml|yaml|toml|json|mod|sum|lock|txt|md|mk)$`)

// isEvidencePath reports whether a token looks like a repo-relative path
// citation — a slash-separated path, a manifest/config extension, or a
// known manifest name.
func isEvidencePath(tok string) bool {
	tok = strings.Trim(tok, ".,;'\"")
	if strings.Contains(tok, "/") {
		return len(strings.Trim(tok, "/")) > 0
	}
	return knownEvidenceNames[tok] || evidenceExtRe.MatchString(tok)
}

// repoPathExists verifies a cited path inside root. Absolute paths and
// ".." escapes fail; a bare workflow basename also resolves under
// .github/workflows/.
func repoPathExists(root, p string) bool {
	p = strings.TrimSuffix(strings.TrimSpace(p), "/")
	if p == "" || strings.HasPrefix(p, "/") || p == ".." ||
		strings.HasPrefix(p, "../") || strings.Contains(p, "/../") {
		return false
	}
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p))); err == nil {
		return true
	}
	if !strings.Contains(p, "/") && (strings.HasSuffix(p, ".yml") || strings.HasSuffix(p, ".yaml")) {
		_, err := os.Lstat(filepath.Join(root, ".github", "workflows", p))
		return err == nil
	}
	return false
}

// makeTargetExists reports whether the root Makefile has a literal rule
// for name.
func makeTargetExists(root, name string) bool {
	data, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		return false
	}
	re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + `\s*:(?:\s|$)`)
	return re.Match(data)
}

// checkEvidenceItem verifies one citation. checked reports whether the
// item made a checkable claim (a path, PATH binary, or manifest detail);
// ok whether that claim holds. Uncheckable prose is (false, false) — it
// neither supports nor disqualifies a suggestion.
func checkEvidenceItem(root, item string) (ok, checked bool) {
	item = strings.TrimSpace(item)
	if item == "" {
		return false, false
	}
	if name, found := strings.CutSuffix(item, " on PATH"); found {
		_, err := exec.LookPath(strings.TrimSpace(name))
		return err == nil, true
	}
	head, detail, _ := strings.Cut(item, ":")
	if h, _, _ := strings.Cut(head, " "); h != "" {
		head, detail = h, strings.TrimSpace(strings.TrimPrefix(item[len(h):], ":"))
	} else {
		detail = strings.TrimSpace(detail)
	}
	ok = true
	if isEvidencePath(head) {
		checked = true
		ok = repoPathExists(root, head)
	}
	switch head {
	case "package.json":
		if name, found := strings.CutPrefix(detail, "scripts."); found && name != "" {
			checked = true
			ok = false
			if pkg, err := readPkg(root); err == nil {
				_, ok = pkg.scripts()[strings.Fields(name)[0]].(string)
			}
		}
	case "Makefile":
		if fields := strings.Fields(detail); len(fields) > 0 && fields[0] != "target" {
			checked = true
			ok = ok && makeTargetExists(root, fields[0])
		}
	}
	return ok, checked
}

// evidenceVerified reports whether a suggestion reason cites at least one
// citation that verifies against the repo, with no checkable citation
// failing. Prose without a checkable claim does not count as evidence.
func evidenceVerified(root, reason string) bool {
	verified, failed := false, false
	for _, item := range evidenceSepRe.Split(reason, -1) {
		ok, checked := checkEvidenceItem(root, item)
		if checked {
			verified = verified || ok
			failed = failed || !ok
		}
	}
	return verified && !failed
}

// suggestionsFromAgent parses the agent's "key: value  # evidence" lines
// into suggestions. Unknown keys and duplicates are dropped; scalars for
// list keys are wrapped in [v]. Each line needs at least one citation that
// verifies against root — rejected lines are returned for the warning.
func suggestionsFromAgent(root, output string) (kept []suggestion, rejected []string) {
	var out []suggestion
	seen := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		m := sugLineRe.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil || !agentSuggestKeys[m[1]] || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		val, reason := m[2], ""
		if i := strings.Index(val, " # "); i >= 0 {
			reason = strings.TrimSpace(val[i+3:])
			val = strings.TrimSpace(val[:i])
		}
		if !evidenceVerified(root, reason) {
			rejected = append(rejected, m[1]+" ("+reason+")")
			continue
		}
		switch m[1] {
		case "build", "verify", "pre_commit", "deploy":
			if !strings.HasPrefix(val, "[") {
				val = "[" + val + "]"
			} else if items := parseList(val); items != nil {
				// normalize: strip item quotes so the applied config
				// reads cleanly (and matches detection output)
				val = "[" + strings.Join(items, ", ") + "]"
			}
		}
		out = append(out, suggestion{m[1], val, reason})
	}
	return out, rejected
}

// suggestCacheTTL is how long an apply may reuse the previous scan —
// long enough to review the output, short enough that a stale repo
// doesn't get stale config.
const suggestCacheTTL = 30 * time.Minute

const suggestCacheFile = "suggest.cache"

func suggestCachePath(root string) string {
	return filepath.Join(root, configDir, suggestCacheFile)
}

// ensureIgnored adds an anchored /path entry to .gitignore when absent —
// generated files must never dirty the committed tree. Best-effort:
// an unwritable .gitignore doesn't block the cache write.
func ensureIgnored(root, rel string) {
	entry := "/" + filepath.ToSlash(rel)
	path := filepath.Join(root, ".gitignore")
	data, _ := os.ReadFile(path)
	for _, l := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(l) == entry {
			return
		}
	}
	sep := "\n"
	if len(data) == 0 || strings.HasSuffix(string(data), "\n") {
		sep = ""
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	fmt.Fprintf(f, "%s%s\n", sep, entry)
	f.Close()
}

// writeSuggestCache persists the scan so a following --apply doesn't
// rescan the repo (an agent pass is expensive). The cache lives in
// .spec/ where it's inspectable, gitignored like secrets.yml.
func writeSuggestCache(root string, sugs []suggestion) {
	var b strings.Builder
	for _, s := range sugs {
		fmt.Fprintf(&b, "%s: %s    # %s\n", s.key, s.value, s.reason)
	}
	if err := os.WriteFile(suggestCachePath(root), []byte(b.String()), 0o600); err == nil {
		ensureIgnored(root, configDir+"/"+suggestCacheFile)
	}
}

// readSuggestCache returns the previous scan's suggestions, or nil when
// the cache is missing or older than suggestCacheTTL. Cached clean
// candidates must still match current evidence.
func readSuggestCache(root string) []suggestion {
	path := suggestCachePath(root)
	fi, err := os.Stat(path)
	if err != nil || time.Since(fi.ModTime()) > suggestCacheTTL {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []suggestion
	seenClean := false
	for _, line := range strings.Split(string(data), "\n") {
		m := sugLineRe.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil || (m[1] != "clean" && !agentSuggestKeys[m[1]]) {
			continue
		}
		val, reason := m[2], ""
		if i := strings.Index(val, " # "); i >= 0 {
			reason = strings.TrimSpace(val[i+3:])
			val = strings.TrimSpace(val[:i])
		}
		s := suggestion{m[1], val, reason}
		if s.key != "clean" {
			// Evidence is re-verified against the current repo — a
			// citation that went stale drops the suggestion.
			if evidenceVerified(root, reason) {
				out = append(out, s)
			}
			continue
		}
		if seenClean {
			continue
		}
		seenClean = true
		if out == nil {
			out = []suggestion{} // a cached scan, even if clean has gone stale
		}
		if clean := cleanSuggestion(root, &s); clean != nil {
			out = append(out, *clean)
		}
	}
	return out
}

func suggestAgentHarnesses(cfg Config, sugs []suggestion) []string {
	var names []string
	seen := map[string]bool{}
	add := func(name string) {
		if name != "" && name != "none" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	for _, class := range []agentClass{baseAgent, designAgent, implementationAgent, reviewAgent} {
		if s, err := cfg.AgentSettings(class); err == nil {
			add(s.Name)
		}
	}
	if len(names) == 0 {
		if s := findSuggestion(sugs, "agent"); s != nil {
			add(s.value)
		}
	}
	return names
}

func findSuggestion(sugs []suggestion, key string) *suggestion {
	for i := range sugs {
		if sugs[i].key == key {
			return &sugs[i]
		}
	}
	return nil
}

func printModelGuidance(out, errOut io.Writer, cfg Config, sugs []suggestion) {
	names := suggestAgentHarnesses(cfg, sugs)
	printed := false
	for _, name := range names {
		catalog, ok := adapterModelCatalogs[name]
		if !ok {
			if name == "claude" {
				fmt.Fprintln(out, "\nclaude: no local model catalog; set agents.<class>.model to an alias or full model name (Claude resolves it at launch).")
			}
			continue
		}
		models, err := discoverAdapterModels(name)
		if err != nil {
			fmt.Fprintf(errOut, "warning: %s model discovery unavailable: %v\n", name, err)
			continue
		}
		if len(models) == 0 {
			continue
		}
		if !printed {
			fmt.Fprintln(out, "\nAgent model guidance (advisory; not applied):")
			printed = true
		}
		availability := "locally"
		if !catalog.Local {
			availability = "to your account"
		}
		fmt.Fprintf(out, "  %s models available %s: %s\n", name, availability, strings.Join(models, ", "))
	}
	if !printed {
		return
	}
	var implementationHarness string
	for _, class := range []agentClass{baseAgent, designAgent, implementationAgent, reviewAgent} {
		settings, err := cfg.AgentSettings(class)
		if err != nil {
			continue
		}
		if class == implementationAgent {
			implementationHarness = settings.Name
		}
		prefix := "agents." + structuredClassName(class)
		if settings.Name != "" && settings.Name != "none" {
			fmt.Fprintf(out, "  already configured: %s.harness: %s\n", prefix, settings.Name)
		}
		if settings.Model != "" {
			fmt.Fprintf(out, "  already configured: %s.model: %s\n", prefix, settings.Model)
		}
		if settings.Effort != "" && agentpkg.SupportsStructuredEffort(settings.Name) {
			fmt.Fprintf(out, "  already configured: %s.effort: %s\n", prefix, settings.Effort)
		}
	}
	if implementationHarness == "" && len(names) == 1 {
		if suggested := findSuggestion(sugs, "agent"); suggested != nil && suggested.value == names[0] {
			implementationHarness = suggested.value
		}
	}
	withEffort := agentpkg.SupportsStructuredEffort(implementationHarness)
	choices := "Model"
	if withEffort {
		choices += " and effort"
	}
	fmt.Fprintf(out, "  %s choices encode cost/quality preferences, so suggest does not apply them.\n", choices)
	fmt.Fprintln(out, "  Structured example (edit manually; dotted paths are reporting names, not flat input keys):")
	fmt.Fprintln(out, "    agents:")
	fmt.Fprintln(out, "      implementation:")
	fmt.Fprintln(out, "        model: <model>")
	if withEffort {
		fmt.Fprintln(out, "        effort: <effort>")
	}
}

// Keep rejected cleanup proposals out of the fallback diagnostic.
func dumpSuggestionAgentOutput(w io.Writer, output string) {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "clean:") {
			lines = append(lines, line)
		}
	}
	if diagnostic := strings.Join(lines, "\n"); strings.TrimSpace(diagnostic) != "" {
		dumpAgentOutput(w, diagnostic)
	}
}

func cmdConfigSuggest(out, errOut io.Writer, args []string) error {
	apply, includeRisky := false, false
	for _, a := range args {
		switch a {
		case "--apply":
			apply = true
		case "--include-risky":
			includeRisky = true
		default:
			return fmt.Errorf("usage: spec config suggest [--apply [--include-risky]]")
		}
	}
	if includeRisky && !apply {
		return fmt.Errorf("--include-risky requires --apply: spec config suggest --apply --include-risky")
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	root := st.Root
	cfg := loadConfig(root)

	var sugs []suggestion
	scanned := false
	if apply {
		if cached := readSuggestCache(root); cached != nil {
			sugs = cached
			fmt.Fprintln(out, "Applying the previous scan's suggestions (run spec config suggest to rescan).")
		}
	}
	if sugs == nil {
		scanned = true
		// Agent-first: a configured agent reads the codebase — what
		// regexes can't see (layout, codegen steps, tool config files).
		// Detection is the offline fallback, like draft's heuristic path.
		if ag, aerr := resolveAgent(cfg); aerr != nil {
			fmt.Fprintln(errOut, "warning:", aerr, "— falling back to detection")
			sugs = suggestConfig(root)
		} else if ag == nil {
			sugs = suggestConfig(root)
		} else {
			fmt.Fprintf(out, "Inspecting repo via %s…\n", ag.Name)
			output, err := ag.Run(suggestPrompt+"\n"+repoContext(st, 50), root, cfg.AgentTimeout)
			switch {
			case err != nil:
				fmt.Fprintln(errOut, "warning:", err, "— falling back to detection")
			default:
				var rejected []string
				sugs, rejected = suggestionsFromAgent(root, output)
				for _, r := range rejected {
					fmt.Fprintln(errOut, "warning: dropping suggestion without verifiable evidence:", r)
				}
			}
			if len(sugs) == 0 {
				if err == nil {
					fmt.Fprintln(errOut, "warning: agent returned no usable config lines — falling back to detection")
					dumpSuggestionAgentOutput(errOut, output)
				}
				sugs = suggestConfig(root)
			}
		}
		if clean := cleanSuggestion(root, nil); clean != nil {
			sugs = append(sugs, *clean)
		}
	}

	// npm-family commands don't belong in a repo pinned to another package
	// manager — rewrite the simple shapes uniformly (scan and cache) before
	// showing or applying. The cache stores the normalized form.
	for _, note := range normalizePMCommands(root, sugs) {
		fmt.Fprintln(errOut, "note:", note)
	}
	if scanned {
		writeSuggestCache(root, sugs)
	}

	var fresh []suggestion
	var set []string
	for _, s := range sugs {
		if configuredValue(cfg, s.key) != "" {
			set = append(set, s.key)
		} else {
			fresh = append(fresh, s)
		}
	}

	if configuredValue(cfg, "clean") != "" && !containsStr(set, "clean") {
		set = append(set, "clean")
	}

	printModelGuidance(out, errOut, cfg, sugs)

	if len(fresh) == 0 && len(set) == 0 {
		fmt.Fprintln(out, "No suggestions — no recognizable stack signals.")
		return nil
	}
	if len(fresh) > 0 {
		fmt.Fprintln(out, "Suggested:")
		for _, s := range fresh {
			class, explanation, _ := suggestionRisk(s.key)
			fmt.Fprintf(out, "  %-36s # %s\n    [%s] %s\n", s.key+": "+s.value, s.reason, class, explanation)
		}
		fmt.Fprintln(out, "Risk classes describe expected effects by key, not safety guarantees. Wrappers or misleading commands may do more; review every command. Applying configuration does not execute suggested commands.")
		if findSuggestion(fresh, "clean") != nil {
			fmt.Fprintln(out, "Warning: cleanup entrypoints may delete files. Review what they do before applying or running them. Applying configuration does not run cleanup; run spec clean explicitly.")
		}
	}
	if len(set) > 0 {
		fmt.Fprintln(out, "\nAlready configured:")
		for _, key := range set {
			fmt.Fprintf(out, "  %-36s (effective: %s)\n", key+":", configuredValue(cfg, key))
		}
	}
	if !apply || len(fresh) == 0 {
		if !apply && len(fresh) > 0 {
			fmt.Fprintln(out, "\nApply: spec config suggest --apply (reuses this scan)")
		}
		return nil
	}

	var eligible, skipped []suggestion
	for _, s := range fresh {
		_, _, optIn := suggestionRisk(s.key)
		if optIn && !includeRisky {
			skipped = append(skipped, s)
			fmt.Fprintf(out, "Skipped higher-risk key %s; include with spec config suggest --apply --include-risky\n", s.key)
		} else {
			eligible = append(eligible, s)
		}
	}
	if len(eligible) == 0 {
		fmt.Fprintln(out, "No eligible suggestions to apply.")
		return nil
	}
	path := filepath.Join(root, configDir, "config.yml")
	var b strings.Builder
	if _, err := os.Stat(path); os.IsNotExist(err) {
		b.WriteString("version: 1\n")
	}
	b.WriteString("\n# suggested by spec config suggest\n")
	for _, s := range eligible {
		// Persist the evidence as a comment so the config explains why
		// each command was suggested. Collapse whitespace so a reason
		// cannot inject config lines or extra comments.
		if reason := strings.Join(strings.Fields(s.reason), " "); reason != "" {
			fmt.Fprintf(&b, "# %s\n", reason)
		}
		fmt.Fprintf(&b, "%s: %s\n", s.key, s.value)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(b.String()); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if len(skipped) > 0 {
		writeSuggestCache(root, skipped)
	} else {
		os.Remove(suggestCachePath(root)) // consumed — next apply rescans
	}
	fmt.Fprintf(out, "\nAppended %d key(s) to %s\n", len(eligible), path)
	return nil
}
