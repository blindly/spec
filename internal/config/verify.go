// Package config holds spec's configuration model, agent settings, and
// verify-check parsing/globbing. It depends only on the standard library so
// the root command package (and internal/spec) can import it freely.
package config

import (
	"fmt"
	"strconv"
	"strings"
)

// VerifyCheck is one command from the verify: list, with optional
// repository-relative path globs that scope when it runs.
type VerifyCheck struct {
	Command string
	Paths   []string // validated repository-relative globs; nil means unmapped
}

// ConfigIssue is a config file problem with an optional line number.
type ConfigIssue struct {
	Path string
	Line int
	Msg  string
}

func (e ConfigIssue) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", e.Path, e.Line, e.Msg)
	}
	return fmt.Sprintf("%s: %s", e.Path, e.Msg)
}

// configParseIssue and configIndent are shared parsing helpers.
func configParseIssue(path string, line int, format string, args ...any) ConfigIssue {
	return ConfigIssue{Path: path, Line: line, Msg: fmt.Sprintf(format, args...)}
}

func configIndent(line string) (int, bool) {
	spaces := 0
	for _, r := range line {
		switch r {
		case ' ':
			spaces++
		case '\t':
			return spaces, true
		default:
			return spaces, false
		}
	}
	return spaces, false
}

type verifyConfigLine struct {
	text   string
	number int
	indent int
}

// Read the verify value and its continuation lines without changing the
// flat config parser used by the other command lists.
func ReadVerifyConfig(path string, lines []string, start int) ([]VerifyCheck, int, *ConfigIssue) {
	_, value, _ := strings.Cut(lines[start], ":")
	value = stripVerifyComment(value)
	var block []verifyConfigLine
	var indentErr *ConfigIssue
	end := start + 1
	for ; end < len(lines); end++ {
		text := stripVerifyComment(lines[end])
		if text == "" {
			continue
		}
		indent, tab := configIndent(lines[end])
		if indent == 0 && !tab && !verifyListItem(text) {
			break
		}
		if tab && indentErr == nil {
			issue := configParseIssue(path, end+1, "verify: use spaces for indentation, not tabs")
			indentErr = &issue
		}
		block = append(block, verifyConfigLine{text, end + 1, indent})
	}
	if indentErr != nil {
		return nil, end, indentErr
	}
	issue := func(line int, err error) ([]VerifyCheck, int, *ConfigIssue) {
		issue := configParseIssue(path, line, "verify: %v", err)
		return nil, end, &issue
	}
	var checks []VerifyCheck
	if value != "" {
		if len(block) != 0 {
			return issue(block[0].number, fmt.Errorf("unexpected lines after inline list"))
		}
		items, err := splitVerifyFlow(value, '[', ']')
		if err != nil {
			return issue(start+1, err)
		}
		for _, raw := range items {
			check, err := parseVerifyEntry(raw, nil, -1)
			if err != nil {
				return issue(start+1, err)
			}
			checks = append(checks, check)
		}
		return checks, end, nil
	}
	for i := 0; i < len(block); {
		line := block[i]
		if line.indent != block[0].indent || !verifyListItem(line.text) {
			return issue(line.number, fmt.Errorf("expected a list item starting with '-'"))
		}
		j := i + 1
		for j < len(block) && block[j].indent > line.indent {
			j++
		}
		afterDash := line.text[1:]
		item := strings.TrimLeft(afterDash, " ")
		fieldIndent := line.indent + 1 + len(afterDash) - len(item)
		check, err := parseVerifyEntry(item, block[i+1:j], fieldIndent)
		if err != nil {
			return issue(line.number, err)
		}
		checks = append(checks, check)
		i = j
	}
	return checks, end, nil
}

func verifyListItem(text string) bool {
	return text == "-" || strings.HasPrefix(text, "- ")
}

func verifyField(text string) (key, value string, ok bool) {
	key, value, ok = strings.Cut(text, ":")
	if !ok || value != "" && value[0] != ' ' && value[0] != '\t' {
		return "", "", false
	}
	return strings.TrimSpace(key), strings.TrimSpace(value), true
}

func parseVerifyEntry(item string, children []verifyConfigLine, fieldIndent int) (VerifyCheck, error) {
	fields := map[string]string{}
	var blockPaths []string
	addField := func(key, value string) error {
		key = unquote(strings.TrimSpace(key))
		if key != "command" && key != "paths" {
			return fmt.Errorf("unknown check field %q (want command or paths)", key)
		}
		if _, dup := fields[key]; dup {
			return fmt.Errorf("duplicate check field %q", key)
		}
		fields[key] = strings.TrimSpace(value)
		return nil
	}
	switch {
	case strings.HasPrefix(item, "{"):
		if len(children) != 0 {
			return VerifyCheck{}, fmt.Errorf("unexpected nested lines after inline check object")
		}
		entries, err := splitVerifyFlow(item, '{', '}')
		if err != nil {
			return VerifyCheck{}, err
		}
		for _, entry := range entries {
			k, v, ok := strings.Cut(entry, ":")
			if !ok {
				return VerifyCheck{}, fmt.Errorf("expected command: or paths: in check object, got %q", entry)
			}
			if err := addField(k, v); err != nil {
				return VerifyCheck{}, err
			}
		}
	default:
		key, value, isField := verifyField(item)
		key = unquote(key)
		// Legacy inline lists can have plain argv containing colon-space
		// (e.g. `echo task: done`). Inline objects should use braces.
		if isField && (fieldIndent >= 0 || !strings.ContainsAny(key, " \t")) {
			if err := addField(key, value); err != nil {
				return VerifyCheck{}, err
			}
		} else if item != "" || len(children) == 0 {
			if len(children) != 0 {
				return VerifyCheck{}, fmt.Errorf("unexpected nested lines after check command %q", item)
			}
			command, err := verifyCommand(item, false)
			return VerifyCheck{Command: command}, err
		} else {
			fieldIndent = children[0].indent // a dash on its own line
		}
		for i := 0; i < len(children); {
			line := children[i]
			if key == "paths" && value == "" && line.indent >= fieldIndent && verifyListItem(line.text) {
				pathIndent := line.indent
				for i < len(children) && children[i].indent == pathIndent && verifyListItem(children[i].text) {
					blockPaths = append(blockPaths, strings.TrimSpace(children[i].text[1:]))
					i++
				}
				continue
			}
			var ok bool
			key, value, ok = verifyField(line.text)
			if !ok || line.indent != fieldIndent {
				return VerifyCheck{}, fmt.Errorf("line %d: expected an indented command: or paths: field, got %q", line.number, line.text)
			}
			if err := addField(key, value); err != nil {
				return VerifyCheck{}, err
			}
			key = unquote(key)
			i++
		}
	}
	command, err := verifyCommand(fields["command"], true)
	if err != nil {
		return VerifyCheck{}, err
	}
	paths := blockPaths
	if value := fields["paths"]; value != "" {
		paths, err = splitVerifyFlow(value, '[', ']')
		if err != nil {
			return VerifyCheck{}, fmt.Errorf("paths for %q: %w", command, err)
		}
	}
	if len(paths) == 0 {
		return VerifyCheck{}, fmt.Errorf("check %q requires a nonempty paths list", command)
	}
	for i, raw := range paths {
		pat, err := verifyScalar(raw, true)
		if err == nil {
			err = validateVerifyPattern(pat)
		}
		if err != nil {
			return VerifyCheck{}, fmt.Errorf("invalid paths pattern %q for %q: %w", raw, command, err)
		}
		paths[i] = pat
	}
	return VerifyCheck{Command: command, Paths: paths}, nil
}

func verifyCommand(raw string, object bool) (string, error) {
	command, err := verifyScalar(raw, object)
	if err != nil {
		return "", fmt.Errorf("invalid check command %q: %w", raw, err)
	}
	argv, err := splitArgs(command)
	if err != nil {
		return "", fmt.Errorf("invalid check command %q: %w", command, err)
	}
	if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" || strings.ContainsRune(command, 0) {
		return "", fmt.Errorf("check command must not be empty or contain NUL bytes")
	}
	return command, nil
}

func verifyScalar(raw string, decode bool) (string, error) {
	if strings.HasPrefix(raw, "[") || strings.HasPrefix(raw, "{") || raw == "|" || raw == ">" || raw == "~" || raw == "null" {
		return "", fmt.Errorf("expected a plain or quoted string")
	}
	if !decode || raw == "" {
		return unquote(raw), nil
	}
	if raw[0] != '"' && raw[0] != '\'' {
		if _, _, mapping := verifyField(raw); mapping || verifyListItem(raw) {
			return "", fmt.Errorf("expected a string, not a nested mapping or list (quote it if literal)")
		}
		return raw, nil
	}
	end := verifyQuoteEnd(raw, 0)
	if end < 0 {
		return "", fmt.Errorf("unterminated quoted string")
	}
	if end != len(raw)-1 {
		return "", fmt.Errorf("unexpected text after quoted string")
	}
	if raw[0] == '\'' {
		return strings.ReplaceAll(unquote(raw), "''", "'"), nil
	}
	return strconv.Unquote(raw)
}

// Scan quotes shared by config strings and unwrapped command arguments.
func verifyQuoteEnd(s string, start int) int {
	q := s[start]
	for i := start + 1; i < len(s); i++ {
		switch {
		case q == '"' && s[i] == '\\' && i+1 < len(s):
			i++
		case s[i] == q:
			if q == '\'' && i+1 < len(s) && s[i+1] == q {
				i++
				continue
			}
			return i
		}
	}
	return -1
}

func stripVerifyComment(s string) string {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '\'', '"':
			end := verifyQuoteEnd(s, i)
			if end < 0 {
				return strings.TrimSpace(s) // checked when parsing the value
			}
			i = end
		case '#':
			if i == 0 || s[i-1] == ' ' || s[i-1] == '\t' {
				return strings.TrimSpace(s[:i])
			}
		}
	}
	return strings.TrimSpace(s)
}

// Split a single-line flow list or object while respecting quotes and
// nested flow values. Brackets inside plain argv are not collection starts.
func splitVerifyFlow(s string, open, close byte) ([]string, error) {
	if len(s) < 2 || s[0] != open || s[len(s)-1] != close {
		return nil, fmt.Errorf("expected %c...%c, got %q", open, close, s)
	}
	var items []string
	var nested []byte
	start, valueStart := 1, 1
	for i := 1; i < len(s)-1; i++ {
		c := s[i]
		switch {
		case c == '\\':
			i++
		case c == '\'' || c == '"':
			i = verifyQuoteEnd(s, i)
			if i < 0 {
				return nil, fmt.Errorf("unterminated quote in %q", s)
			}
		case c == ',':
			if len(nested) == 0 {
				item := strings.TrimSpace(s[start:i])
				if item == "" {
					return nil, fmt.Errorf("empty item in %q", s)
				}
				items = append(items, item)
				start = i + 1
			}
			valueStart = i + 1
		case c == ':' && (len(nested) > 0 && nested[len(nested)-1] == '}' || len(nested) == 0 && open == '{'):
			valueStart = i + 1
		case (c == '[' || c == '{') && strings.TrimSpace(s[valueStart:i]) == "":
			if c == '[' {
				nested = append(nested, ']')
			} else {
				nested = append(nested, '}')
			}
			valueStart = i + 1
		case len(nested) > 0 && c == nested[len(nested)-1]:
			nested = nested[:len(nested)-1]
		}
	}
	if len(nested) != 0 {
		return nil, fmt.Errorf("unclosed nested list or object in %q", s)
	}
	if item := strings.TrimSpace(s[start : len(s)-1]); item != "" {
		items = append(items, item)
	}
	return items, nil
}

func FormatVerifyChecks(checks []VerifyCheck) string {
	items := make([]string, 0, len(checks))
	for _, check := range checks {
		if len(check.Paths) == 0 {
			items = append(items, check.Command)
			continue
		}
		paths := make([]string, len(check.Paths))
		for i, pattern := range check.Paths {
			paths[i] = strconv.Quote(pattern)
		}
		items = append(items, fmt.Sprintf("{command: %q, paths: [%s]}", check.Command, strings.Join(paths, ", ")))
	}
	return "[" + strings.Join(items, ", ") + "]"
}

func validateVerifyPattern(pattern string) error {
	if strings.TrimSpace(pattern) == "" || strings.HasPrefix(pattern, "/") || strings.ContainsAny(pattern, "\\\x00") ||
		len(pattern) >= 2 && pattern[1] == ':' && (pattern[0]|32) >= 'a' && (pattern[0]|32) <= 'z' {
		return fmt.Errorf("want a nonempty repository-relative, slash-separated pattern")
	}
	for _, component := range strings.Split(pattern, "/") {
		switch component {
		case "", ".", "..":
			return fmt.Errorf("empty, '.' and '..' path components are not allowed")
		case "**":
		default:
			if strings.Contains(component, "**") || strings.ContainsAny(component, "[]") {
				return fmt.Errorf("use only '*', '?' and a full '**' component as wildcards")
			}
		}
	}
	return nil
}

// Search pairs of positions in the glob automata. At a **, skip it or
// consume one component of the other pattern. If both have **, consuming
// from both makes no progress, so only the skips are needed.
func verifyGlobsOverlap(a, b []string, literalB bool) bool {
	return verifyGlobSearch(len(a), len(b), func(i, j int) (starA, starB, compatible bool) {
		starA = i < len(a) && a[i] == "**"
		starB = j < len(b) && !literalB && b[j] == "**"
		compatible = i < len(a) && j < len(b) && (starA || starB || verifyComponentsOverlap(a[i], b[j], literalB))
		return
	})
}

func verifyComponentsOverlap(a, b string, literalB bool) bool {
	if !strings.ContainsAny(a, "*?") && (literalB || !strings.ContainsAny(b, "*?")) {
		return a == b
	}
	x, y := []rune(a), []rune(b)
	return verifyGlobSearch(len(x), len(y), func(i, j int) (starA, starB, compatible bool) {
		starA = i < len(x) && x[i] == '*'
		starB = j < len(y) && !literalB && y[j] == '*'
		compatible = i < len(x) && j < len(y) && (starA || starB || x[i] == '?' || !literalB && y[j] == '?' || x[i] == y[j])
		return
	})
}

// A star is both an epsilon edge and a consuming self-loop. Other
// tokens consume and advance; compatible reports whether two tokens
// can consume the same symbol (a path component or a character).
func verifyGlobSearch(aLen, bLen int, tokens func(i, j int) (starA, starB, compatible bool)) bool {
	seen := map[[2]int]bool{}
	var visit func(int, int) bool
	visit = func(i, j int) bool {
		if i == aLen && j == bLen {
			return true
		}
		key := [2]int{i, j}
		if seen[key] {
			return false
		}
		seen[key] = true
		if starA, starB, compatible := tokens(i, j); starA || starB {
			return starA && visit(i+1, j) || starB && visit(i, j+1) ||
				compatible && starA != starB && (starA && visit(i, j+1) || starB && visit(i+1, j))
		} else {
			return compatible && visit(i+1, j+1)
		}
	}
	return visit(0, 0)
}

// unquote strips one pair of matching surrounding quotes.
func unquote(v string) string {
	if n := len(v); n >= 2 && (v[0] == '"' || v[0] == '\'') && v[n-1] == v[0] {
		return v[1 : n-1]
	}
	return v
}

// splitArgs splits a command line into argv using POSIX-shell quoting rules
// only (single quotes literal, double quotes keep spaces with \" and \\, and
// a backslash outside quotes escapes the next character). It runs no shell.
func splitArgs(s string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inArg := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\'':
			j := strings.IndexByte(s[i+1:], '\'')
			if j < 0 {
				return nil, fmt.Errorf("unterminated single quote in %q", s)
			}
			cur.WriteString(s[i+1 : i+1+j])
			i += j + 1
			inArg = true
		case c == '"':
			i++
			for ; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\') {
					i++
				}
				cur.WriteByte(s[i])
			}
			if i >= len(s) {
				return nil, fmt.Errorf("unterminated double quote in %q", s)
			}
			inArg = true
		case c == '\\':
			if i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
			}
			inArg = true
		case c == ' ' || c == '\t' || c == '\n':
			if inArg {
				args = append(args, cur.String())
				cur.Reset()
				inArg = false
			}
		default:
			cur.WriteByte(c)
			inArg = true
		}
	}
	if inArg {
		args = append(args, cur.String())
	}
	return args, nil
}

// VerifyCommands returns just the command strings from a check list.
func VerifyCommands(checks []VerifyCheck) []string {
	commands := make([]string, 0, len(checks))
	for _, check := range checks {
		commands = append(commands, check.Command)
	}
	return commands
}

// SelectVerifyChecks marks which checks match the given inputs.
func SelectVerifyChecks(checks []VerifyCheck, inputs []string, byCoverage bool) (selected []bool, mappedMatch bool) {
	patterns := make([][]string, 0, len(inputs))
	uncertain := false
	for _, input := range inputs {
		if byCoverage {
			if strings.HasSuffix(input, "/") {
				input += "**"
			}
			if validateVerifyPattern(input) != nil {
				uncertain = true
				break
			}
		}
		patterns = append(patterns, strings.Split(input, "/"))
	}
	selected = make([]bool, len(checks))
	for i, check := range checks {
		if len(check.Paths) == 0 {
			selected[i] = true
			continue
		}
		selected[i] = uncertain
		for _, path := range check.Paths {
			if selected[i] {
				break
			}
			glob := strings.Split(path, "/")
			for _, pat := range patterns {
				if verifyGlobsOverlap(glob, pat, !byCoverage) {
					selected[i] = true
					break
				}
			}
		}
		mappedMatch = mappedMatch || selected[i]
	}
	return selected, mappedMatch
}

// GlobsOverlap reports whether two slash-separated glob patterns could match
// the same repository path. When literalB is true, b is treated literally
// (for example a concrete changed path) rather than as a pattern.
func GlobsOverlap(a, b []string, literalB bool) bool {
	return verifyGlobsOverlap(a, b, literalB)
}
