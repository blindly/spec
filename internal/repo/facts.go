package repo

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/blindly/spec/internal/spec"
)

type Fact struct {
	Key   string
	Value string
}

func FactsPath(root string) string {
	return filepath.Join(root, ConfigDir, "facts.yml")
}

const secretsFile = ".spec/secrets.yml"

func SecretsPath(root string) string {
	return filepath.Join(root, secretsFile)
}

func LoadSecretFacts(root string) []Fact {
	local, linked := repoSecretFacts(root)
	return append(local, linked...)
}

// LoadFacts returns only public facts that are not shadowed by a secret.
func LoadFacts(root string) []Fact {
	return publicFacts(ReadFacts(FactsPath(root)), FactsMap(LoadSecretFacts(root)))
}

func publicFacts(facts []Fact, secrets map[string]string) []Fact {
	var public []Fact
	for _, f := range facts {
		if _, secret := secrets[f.Key]; !secret {
			public = append(public, f)
		}
	}
	return public
}

var quotedFactValue = regexp.MustCompile(`^("(?:[^"\\]|\\.)*")(?:[ \t]+#.*)?$`)

func ReadFacts(path string) []Fact {
	facts, _ := readFactsFile(path)
	return facts
}

func readFactsFile(path string) ([]Fact, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var facts []Fact
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "" {
			facts = append(facts, Fact{Key: k, Value: parseFactValue(v)})
		}
	}
	return facts, nil
}

func parseFactValue(value string) string {
	if quoted := quotedFactValue.FindStringSubmatch(value); quoted != nil {
		if decoded, err := strconv.Unquote(quoted[1]); err == nil {
			return decoded
		}
	}
	if i := strings.Index(value, " #"); i >= 0 {
		value = strings.TrimSpace(value[:i])
	}
	return strings.Trim(value, `"'`)
}

func FactsMap(facts []Fact) map[string]string {
	m := make(map[string]string, len(facts))
	for _, f := range facts {
		m[f.Key] = f.Value
	}
	return m
}

func SetFact(root, key, value string) error {
	return SetFactIn(FactsPath(root), 0o644, key, value)
}

// SetFactIn adds or updates a key, preserving unrelated lines and comments.
func SetFactIn(path string, perm os.FileMode, key, value string) error {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if perm == 0o600 {
		value = encodeSecret(value)
	}
	lines := strings.Split(string(data), "\n")
	replaced := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		k, _, found := strings.Cut(trimmed, ":")
		if found && strings.TrimSpace(k) == key {
			lines[i] = fmt.Sprintf("%s: %s", key, value)
			replaced = true
		}
	}
	if !replaced {
		if n := len(lines); n > 0 && lines[n-1] == "" {
			lines[n-1] = fmt.Sprintf("%s: %s", key, value)
			lines = append(lines, "")
		} else {
			lines = append(lines, fmt.Sprintf("%s: %s", key, value), "")
		}
	}
	return spec.WriteFileAtomic(path, []byte(strings.Join(lines, "\n")), perm)
}

// unsetFactIn removes a key line and reports whether anything changed.
func unsetFactIn(path string, perm os.FileMode, key string) (bool, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	lines := strings.Split(string(data), "\n")
	var out []string
	removed := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			if k, _, found := strings.Cut(trimmed, ":"); found && strings.TrimSpace(k) == key {
				removed = true
				continue
			}
		}
		out = append(out, line)
	}
	if !removed {
		return false, nil
	}
	return true, spec.WriteFileAtomic(path, []byte(strings.Join(out, "\n")), perm)
}

var FactRefPattern = regexp.MustCompile(`\{fact:([a-zA-Z0-9_.-]+)\}`)

// SubstituteFacts resolves {fact:key} placeholders using .spec/facts.yml.
// Unknown keys are left untouched.
func SubstituteFacts(text, root string) string {
	facts := FactsMap(LoadFacts(root))
	if len(facts) == 0 {
		return text
	}
	return FactRefPattern.ReplaceAllStringFunc(text, func(m string) string {
		key := FactRefPattern.FindStringSubmatch(m)[1]
		if v, ok := facts[key]; ok {
			return v
		}
		return m
	})
}

func encodeSecret(value string) string {
	if strings.TrimSpace(value) != value || strings.Trim(value, `"'`) != value ||
		strings.Contains(value, " #") || strings.ContainsAny(value, "\r\n\x00") {
		return strconv.Quote(value)
	}
	return value
}

var secretRefPattern = regexp.MustCompile(`\{secret:([a-zA-Z0-9_.-]+)\}`)

var factKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

const FactUsage = "usage: spec fact [list [--global]|get <key>|set [--secret [--global]] <key> <value>|unset <key>|link <key>|unlink <key>|discover [--yes]]"

func CmdFact(out, errOut io.Writer, args []string) error {
	if len(args) == 2 && args[0] == "list" && args[1] == "--global" {
		global, err := ReadGlobalSecrets()
		if err != nil {
			return err
		}
		printMaskedSecrets(out, global, "global")
		return nil
	}
	if len(args) > 1 && args[0] == "set" && (args[1] == "--global" || args[1] == "--secret") {
		if len(args) > 2 && ((args[1] == "--global" && args[2] == "--secret") ||
			(args[1] == "--secret" && args[2] == "--global")) {
			if len(args) < 5 || !factKeyPattern.MatchString(args[3]) {
				return fmt.Errorf("%s", FactUsage)
			}
			return setGlobalSecret(out, args[3], strings.Join(args[4:], " "))
		}
		if args[1] == "--global" {
			return fmt.Errorf("%s", FactUsage)
		}
	}
	st, err := MustStore()
	if err != nil {
		return err
	}
	if len(args) == 0 || args[0] == "list" {
		if len(args) > 1 {
			return fmt.Errorf("%s", FactUsage)
		}
		local, linked := repoSecretFacts(st.Root)
		facts := publicFacts(ReadFacts(FactsPath(st.Root)), FactsMap(append(local, linked...)))
		if len(facts) == 0 && len(local) == 0 && len(linked) == 0 {
			fmt.Fprintln(out, "No facts defined (.spec/facts.yml or .spec/secrets.yml).")
			return nil
		}
		for _, f := range facts {
			fmt.Fprintf(out, "%-20s %s\n", f.Key, f.Value)
		}
		printMaskedSecrets(out, local, "repository-local")
		printMaskedSecrets(out, linked, "linked global")
		return nil
	}
	switch args[0] {
	case "link", "unlink":
		if len(args) != 2 || !factKeyPattern.MatchString(args[1]) {
			return fmt.Errorf("usage: spec fact %s <key>", args[0])
		}
		return changeSecretLink(out, st.Root, args[0], args[1])
	case "discover":
		if len(args) > 2 || (len(args) == 2 && args[1] != "--yes") {
			return fmt.Errorf("usage: spec fact discover [--yes]")
		}
		return discoverFacts(st, os.Stdin, out, errOut, len(args) == 2)
	case "get":
		if len(args) < 2 {
			return fmt.Errorf("usage: spec fact get <key>")
		}
		v, ok := FactsMap(LoadSecretFacts(st.Root))[args[1]]
		if !ok {
			v, ok = FactsMap(ReadFacts(FactsPath(st.Root)))[args[1]]
		}
		if !ok {
			return fmt.Errorf("fact %q not defined", args[1])
		}
		fmt.Fprintln(out, v)
	case "set":
		args = args[1:]
		forceSecret := len(args) > 0 && args[0] == "--secret"
		if forceSecret {
			args = args[1:]
		}
		if len(args) < 2 {
			return fmt.Errorf("usage: spec fact set [--secret] <key> <value>")
		}
		key, value := args[0], strings.Join(args[1:], " ")
		if !factKeyPattern.MatchString(key) {
			return fmt.Errorf("invalid fact key %q", key)
		}
		if err := rejectLinkedSecret(st.Root, key); err != nil {
			return err
		}
		_, alreadySecret := FactsMap(ReadFacts(SecretsPath(st.Root)))[key]
		if forceSecret || alreadySecret {
			if err := SetFactIn(SecretsPath(st.Root), 0o600, key, value); err != nil {
				return err
			}
			if _, err := unsetFactIn(FactsPath(st.Root), 0o644, key); err != nil {
				return err
			}
			value = "<secret>"
		} else if err := SetFact(st.Root, key, value); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s = %s\n", key, value)
	case "unset":
		if len(args) < 2 {
			return fmt.Errorf("usage: spec fact unset <key>")
		}
		if err := rejectLinkedSecret(st.Root, args[1]); err != nil {
			return err
		}
		// Remove the public entry first so a shadowed value cannot become visible.
		removed, err := unsetFactIn(FactsPath(st.Root), 0o644, args[1])
		if err != nil {
			return err
		}
		removedSecret, err := unsetFactIn(SecretsPath(st.Root), 0o600, args[1])
		if err != nil {
			return err
		}
		if !removed && !removedSecret {
			return fmt.Errorf("fact %q not defined", args[1])
		}
		fmt.Fprintf(out, "Removed %s\n", args[1])
	default:
		return fmt.Errorf("%s", FactUsage)
	}
	return nil
}
