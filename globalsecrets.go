package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func globalSecretsPath() (string, error) {
	config := globalConfigPath()
	if config == "" {
		return "", fmt.Errorf("cannot locate user config directory")
	}
	return filepath.Join(filepath.Dir(config), "secrets.yml"), nil
}

// The links file is a flat YAML mapping with a null value for each key.
func secretLinksPath(root string) string {
	return filepath.Join(root, configDir, "secret-links.yml")
}

func readGlobalSecrets() ([]Fact, error) {
	path, err := globalSecretsPath()
	if err != nil {
		return nil, err
	}
	return readFactsFile(path)
}

func repoSecretFacts(root string) (local, linked []Fact) {
	local = readFacts(secretsPath(root))
	links := readFacts(secretLinksPath(root))
	if len(links) == 0 {
		return local, nil
	}
	global, err := readGlobalSecrets()
	if err != nil {
		return local, nil
	}
	values := factsMap(global)
	localKeys := factsMap(local)
	seen := map[string]bool{}
	for _, link := range links {
		// Keep local resolution deterministic if the files were edited by hand.
		if _, local := localKeys[link.Key]; local || seen[link.Key] {
			continue
		}
		if value, ok := values[link.Key]; ok {
			linked = append(linked, Fact{Key: link.Key, Value: value})
			seen[link.Key] = true
		}
	}
	return local, linked
}

func printMaskedSecrets(out io.Writer, facts []Fact, source string) {
	seen := map[string]bool{}
	for _, f := range facts {
		if !seen[f.Key] {
			fmt.Fprintf(out, "%-20s <secret> (%s)\n", f.Key, source)
			seen[f.Key] = true
		}
	}
}

func setGlobalSecret(out io.Writer, key, value string) error {
	path, err := globalSecretsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := setFactIn(path, 0o600, key, value); err != nil {
		return err
	}
	fmt.Fprintf(out, "%s = <secret> (global)\n", key)
	return nil
}

func rejectLinkedSecret(root, key string) error {
	links, err := readFactsFile(secretLinksPath(root))
	if err != nil {
		return err
	}
	if _, linked := factsMap(links)[key]; linked {
		return fmt.Errorf("secret fact %q is linked globally; use spec fact unlink to remove the link or spec fact set --secret --global to rotate it", key)
	}
	return nil
}

func changeSecretLink(out io.Writer, root, action, key string) error {
	path := secretLinksPath(root)
	if action == "unlink" {
		removed, err := unsetFactIn(path, 0o644, key)
		if err != nil {
			return err
		}
		if !removed {
			return fmt.Errorf("secret fact %q is not linked", key)
		}
		fmt.Fprintf(out, "Unlinked %s\n", key)
		return nil
	}

	local, err := readFactsFile(secretsPath(root))
	if err != nil {
		return err
	}
	if _, exists := factsMap(local)[key]; exists {
		return fmt.Errorf("secret fact %q already exists locally", key)
	}
	global, err := readGlobalSecrets()
	if err != nil {
		return err
	}
	if _, exists := factsMap(global)[key]; !exists {
		return fmt.Errorf("global secret fact %q is not defined", key)
	}
	if err := setFactIn(path, 0o644, key, "null"); err != nil {
		return err
	}
	fmt.Fprintf(out, "Linked %s\n", key)
	return nil
}
