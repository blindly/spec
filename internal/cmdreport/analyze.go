package cmdreport

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/blindly/spec/internal/repo"
)

var langByExt = map[string]string{
	".go": "Go", ".py": "Python", ".js": "JavaScript", ".ts": "TypeScript",
	".rs": "Rust", ".java": "Java", ".c": "C", ".h": "C/C++", ".cpp": "C++",
	".rb": "Ruby", ".sh": "Shell", ".md": "Markdown", ".yml": "YAML", ".yaml": "YAML",
	".json": "JSON", ".toml": "TOML",
}

func CmdAnalyze(out, errOut io.Writer) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	langs := map[string]int{}
	files := 0
	filepath.Walk(st.Root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if strings.HasPrefix(info.Name(), ".") && path != st.Root {
				return filepath.SkipDir
			}
			return nil
		}
		files++
		if lang, ok := langByExt[filepath.Ext(path)]; ok {
			langs[lang]++
		}
		return nil
	})
	specs := st.Specs()
	fmt.Fprintf(out, "Repository: %s\n", st.Root)
	fmt.Fprintf(out, "Files: %d\n", files)
	fmt.Fprintln(out, "Languages:")
	keys := make([]string, 0, len(langs))
	for k := range langs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return langs[keys[i]] > langs[keys[j]] })
	for _, k := range keys {
		fmt.Fprintf(out, "  %-12s %d\n", k, langs[k])
	}
	byType := map[string]int{}
	byStatus := map[string]int{}
	for _, s := range specs {
		byType[s.Type()]++
		byStatus[s.Status()]++
	}
	fmt.Fprintf(out, "Specs: %d\n", len(specs))
	for k, v := range byType {
		fmt.Fprintf(out, "  %-10s %d\n", k, v)
	}
	for k, v := range byStatus {
		fmt.Fprintf(out, "  status %-12s %d\n", k, v)
	}
	return nil
}
