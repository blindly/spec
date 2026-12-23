package cmdconfig

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
)

func CmdConfig(out, errOut io.Writer, args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "init":
			target := "global"
			force := false
			for _, a := range args[1:] {
				switch a {
				case "global", "repo":
					target = a
				case "--force":
					force = true
				default:
					return fmt.Errorf("usage: spec config init [global|repo] [--force]")
				}
			}
			var path string
			var err error
			if target == "repo" {
				st, serr := repo.MustStore()
				if serr != nil {
					return serr
				}
				path, err = config.InitRepoConfig(st.Root, force)
			} else {
				path, err = config.InitGlobalConfig(force)
			}
			if err != nil {
				return err
			}
			fmt.Fprintln(out, "Wrote", path)
			return nil
		case "edit":
			target := "global"
			if len(args) > 1 {
				target = args[1]
			}
			var path string
			var cfg config.Config
			if target == "repo" {
				st, err := repo.MustStore()
				if err != nil {
					return err
				}
				path = filepath.Join(st.Root, repo.ConfigDir, "config.yml")
				cfg = config.LoadConfig(st.Root)
			} else if target == "global" {
				path = config.GlobalConfigPath()
				if path == "" {
					return fmt.Errorf("cannot determine home directory")
				}
				if _, err := os.Stat(path); os.IsNotExist(err) {
					if _, err := config.InitGlobalConfig(false); err != nil {
						return err
					}
				}
				cfg = config.LoadConfig("")
			} else {
				return fmt.Errorf("usage: spec config edit [global|repo]")
			}
			fmt.Fprintf(out, "Opening %s with %s\n", path, cfg.EditorCommand())
			cmd := exec.Command(cfg.EditorCommand(), path)
			cmd.Stdin = os.Stdin
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			return cmd.Run()
		case "set":
			if len(args) != 3 && len(args) != 4 {
				return fmt.Errorf("usage: spec config set <agents.GROUP.model|agents.GROUP.effort> <value> [global|repo]")
			}
			target := "repo"
			if len(args) == 4 {
				target = args[3]
			}
			var path string
			if target == "repo" {
				st, err := repo.MustStore()
				if err != nil {
					return err
				}
				path = filepath.Join(st.Root, repo.ConfigDir, "config.yml")
			} else if target == "global" {
				path = config.GlobalConfigPath()
				if path == "" {
					return fmt.Errorf("cannot determine home directory")
				}
			} else {
				return fmt.Errorf("usage: spec config set <path> <value> [global|repo]")
			}
			if err := config.SetStructuredAgentConfigValue(path, args[1], args[2]); err != nil {
				return err
			}
			fmt.Fprintf(out, "Set %s in %s\n", args[1], path)
			return nil
		case "keys":
			width := len("key")
			for _, k := range config.ConfigKeys {
				if len(k.Name) > width {
					width = len(k.Name)
				}
			}
			fmt.Fprintf(out, "%-*s %-11s %s\n", width, "key", "scope", "description")
			for _, k := range config.ConfigKeys {
				fmt.Fprintf(out, "%-*s %-11s %s\n", width, k.Name, k.Scope, k.Description())
			}
			return nil
		case "suggest":
			return CmdConfigSuggest(out, errOut, args[1:])
		case "preset":
			return cmdConfigPreset(out, errOut, args[1:])
		default:
			return fmt.Errorf("usage: spec config [init|edit|set|keys|suggest|preset] [global|repo]")
		}
	}
	st, _ := repo.MustStore()
	cfg := config.LoadConfig(st.Root)
	report, err := cfg.Report()
	if err != nil && report == "" {
		return err
	}
	fmt.Fprintf(out, "global config: %s\n", config.GlobalConfigPath())
	fmt.Fprintln(out, report)
	return err
}
