package config

import (
	"errors"
	"fmt"
	"strings"
)

// These keys share scalar list syntax, but each still owns its merge and
// empty-value behavior. verify is handled separately because it allows objects.
var scalarListKeys = map[string]bool{
	"agent_env": true, "design_agent_env": true, "implementation_agent_env": true, "review_agent_env": true,
	"statuses": true, "done_statuses": true, "idea_statuses": true,
	"build": true, "clean": true, "deploy": true, "pre_commit": true, "audit": true, "probes": true,
	"pre_apply_skills": true, "pre_accept_skills": true,
	"skills": true, "skill_agents": true, "skill_targets": true, "skill_global_targets": true,
	"repo_aliases": true, "lint_ignore": true,
}

type listForm int

const (
	flowList listForm = iota
	commandFlowList
	blockList
)

func inlineList(v string) bool {
	return strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]")
}

// parseList is also used by consumers of raw config and flat preset fragments.
// Block lists are normalized to flow syntax at the config document boundary.
func parseList(v string) []string {
	list, _ := parseScalarFlowList(v, commandFlowList)
	return list
}

func parseScalarFlowList(v string, form listForm) ([]string, error) {
	if !inlineList(v) {
		return nil, errors.New("expected an inline list of commands or values ([...]), or indented '-' items")
	}
	items, err := splitVerifyFlow(v, '[', ']')
	if err != nil {
		return nil, err
	}
	var values []string
	for _, raw := range items {
		value, err := scalarListItem(raw, form)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, nil
}

func scalarListItem(raw string, form listForm) (string, error) {
	if raw == "" {
		return "", errors.New("empty list item")
	}
	value := raw
	if raw[0] == '\'' || raw[0] == '"' {
		end := verifyQuoteEnd(raw, 0)
		switch {
		case end < 0:
			return "", errors.New("unterminated quoted string")
		case end == len(raw)-1:
			value = unquote(raw)
			if raw[0] == '\'' {
				value = strings.ReplaceAll(value, "''", "'")
			}
			// Keep backslashes in double-quoted values, as in legacy
			// flow lists (for example, printf "x\n").
			return checkedListString(value)
		case form != commandFlowList:
			return "", errors.New("unexpected text after quoted string; quote the whole item if literal")
		}
	}
	if strings.ContainsRune("[{}]>&*!|%@`#", rune(raw[0])) || verifyListItem(raw) || raw == "?" || strings.HasPrefix(raw, "? ") {
		return "", errors.New("expected a string, not a nested list, mapping, or YAML directive; quote it if literal")
	}
	var brackets []byte
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '\'', '"':
			q := raw[i]
			i = verifyQuoteEnd(raw, i)
			if i < 0 {
				return "", fmt.Errorf("unterminated %s quote", quoteName(q))
			}
		case '\\':
			if i+1 < len(raw) {
				i++
			}
		case '[', '{':
			brackets = append(brackets, raw[i])
		case ']', '}':
			open := byte('[')
			if raw[i] == '}' {
				open = '{'
			}
			if n := len(brackets); n > 0 && brackets[n-1] == open {
				brackets = brackets[:n-1]
			} else if form != blockList {
				return "", errors.New("unexpected closing delimiter in flow list; quote it if literal")
			}
		case ':':
			if i+1 == len(raw) || raw[i+1] == ' ' || raw[i+1] == '\t' {
				// Legacy flow command strings can contain colon-space in
				// argv, e.g. echo task: done. Block entries must quote it.
				key := strings.TrimSpace(raw[:i])
				if form != commandFlowList || !strings.ContainsAny(key, " \t") || key[0] == '\'' || key[0] == '"' {
					return "", errors.New("expected a string, not a mapping; quote it if literal")
				}
			}
		}
	}
	if form != blockList && len(brackets) != 0 {
		return "", errors.New("unclosed delimiter in flow list; quote it if literal")
	}
	return checkedListString(value)
}

func quoteName(q byte) string {
	if q == '\'' {
		return "single"
	}
	return "double"
}

func checkedListString(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", errors.New("expected a non-empty executable or list value")
	}
	if strings.ContainsRune(value, 0) {
		return "", errors.New("list item contains a NUL byte")
	}
	if strings.ContainsAny(value, "\n\r") {
		return "", errors.New("multiline list items are unsupported")
	}
	return value, nil
}

// FormatScalarList encodes strings as a flow list without losing punctuation.
func FormatScalarList(values []string) string {
	items := make([]string, len(values))
	for i, value := range values {
		flow := "[" + value + "]"
		if parsed, err := parseScalarFlowList(flow, flowList); err == nil && len(parsed) == 1 && parsed[0] == value && stripVerifyComment(flow) == flow {
			items[i] = value
		} else {
			items[i] = "'" + strings.ReplaceAll(value, "'", "''") + "'"
		}
	}
	return "[" + strings.Join(items, ", ") + "]"
}

// A dedented list item is still part of the list so it can be diagnosed.
// Skip blank/comment lines, but don't consume a following key at its own indent.
func listBlockEnd(lines []string, start int, keyIndent int) int {
	for i := start + 1; i < len(lines); i++ {
		text := strings.TrimSpace(lines[i])
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		indent, tab := configIndent(lines[i])
		if indent <= keyIndent && !tab && !strings.HasPrefix(text, "-") {
			if key, _, found := splitConfigLine(text); found && key != "" && !strings.ContainsAny(key, " \t[]{}'\"") {
				return i
			}
		}
	}
	return len(lines)
}

// readScalarList validates the whole list before returning any value. Empty
// scalar values and null are left for the per-key merge/reset policy.
func readScalarList(path, key string, lines []string, start int, indent int) (string, int, *ConfigIssue) {
	_, raw, _ := strings.Cut(lines[start], ":")
	value := stripVerifyComment(raw)
	end := listBlockEnd(lines, start, indent)
	issue := func(line int, err error) (string, int, *ConfigIssue) {
		e := configParseIssue(path, line+1, "%s: %v", key, err)
		return "", end, &e
	}
	_, keyTab := configIndent(lines[start])
	if keyTab {
		return issue(start, errors.New("use spaces for list indentation, not tabs"))
	}
	checkCommand := false
	switch key {
	case "audit", "build", "clean", "deploy", "pre_commit", "probes":
		checkCommand = true
	}
	validate := func(value string) error {
		if checkCommand {
			return validateListCommand(value)
		}
		return nil
	}
	itemIndent := -1
	var values []string
	for i := start + 1; i < end; i++ {
		text := stripVerifyComment(lines[i])
		if text == "" {
			continue
		}
		if value != "" {
			return issue(i, errors.New("unexpected continuation after inline value; use either flow or block form"))
		}
		n, tab := configIndent(lines[i])
		if tab || strings.HasPrefix(text, "-\t") {
			return issue(i, errors.New("use spaces for list indentation, not tabs"))
		}
		if n <= indent || itemIndent >= 0 && n != itemIndent {
			return issue(i, errors.New("list items must be consistently indented beneath their key"))
		}
		if !verifyListItem(text) {
			return issue(i, errors.New("expected an indented list item starting with '- '"))
		}
		item, err := scalarListItem(strings.TrimSpace(text[1:]), blockList)
		if err != nil {
			return issue(i, err)
		}
		if err := validate(item); err != nil {
			return issue(i, err)
		}
		itemIndent = n
		values = append(values, item)
	}
	if len(values) > 0 {
		return FormatScalarList(values), end, nil
	}
	if value != "" && value != "null" && value != "~" {
		form := flowList
		if checkCommand {
			form = commandFlowList
		}
		items, err := parseScalarFlowList(value, form)
		if err != nil {
			return issue(start, err)
		}
		for _, item := range items {
			if err := validate(item); err != nil {
				return issue(start, err)
			}
		}
	}
	return value, end, nil
}

func dropListBlock(lines []string, start, indent int) []string {
	end := listBlockEnd(lines, start, indent)
	kept := lines[:start+1]
	for _, line := range lines[start+1 : end] {
		if text := strings.TrimSpace(line); text == "" || strings.HasPrefix(text, "#") {
			kept = append(kept, line)
		}
	}
	return append(kept, lines[end:]...)
}

// readTuiValue handles the single-line command separately from list keys.
// Consume any block so its contents cannot be mistaken for top-level settings.
func readTuiValue(path string, lines []string, start, indent int) (string, int, *ConfigIssue) {
	_, raw, _ := strings.Cut(lines[start], ":")
	value := stripVerifyComment(raw)
	end := listBlockEnd(lines, start, indent)
	for i := start + 1; i < end; i++ {
		if text := strings.TrimSpace(lines[i]); text != "" && !strings.HasPrefix(text, "#") {
			issue := ConfigParseIssue(path, start+1, "tui: expected a single command string, not a block or list")
			return value, end, &issue
		}
	}
	indicator, _, _ := strings.Cut(strings.ReplaceAll(value, "\t", " "), " ")
	if value != "" && (strings.ContainsRune("[{>&*!|%@`", rune(value[0])) || indicator == "-" || indicator == "?") {
		issue := ConfigParseIssue(path, start+1, "tui: expected a single command string, not a list, mapping, or YAML directive")
		return value, end, &issue
	}
	if strings.TrimSpace(unquoteTuiValue(value)) == "" || strings.EqualFold(value, "null") || value == "~" {
		issue := ConfigParseIssue(path, start+1, "tui: no command configured; set a non-empty command, e.g. tui: make dashboard")
		return value, end, &issue
	}
	return value, end, nil
}

func unquoteTuiValue(value string) string {
	// Keep quotes on a leading executable if they only enclose that argument.
	if len(value) >= 2 && (value[0] == '\'' || value[0] == '"') && verifyQuoteEnd(value, 0) == len(value)-1 {
		if value[0] == '\'' {
			return strings.ReplaceAll(unquote(value), "''", "'")
		}
		return unquote(value)
	}
	return value
}
