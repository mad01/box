package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mad01/box/rexlua"
)

func rexCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "rex",
		Short: "Hook box into your Rex config",
		Args:  cobra.NoArgs,
	}
	c.AddCommand(rexInstallCmd(), rexLuaCmd())
	return c
}

func rexInstallCmd() *cobra.Command {
	var dir string
	c := &cobra.Command{
		Use:   "install",
		Short: "Write box.lua to your Rex config folder",
		Long: `Write box.lua to the folder of your Rex config, where require("box") finds it.

It never edits init.lua. It prints the lines to add there. Run it again after
an update of box. A box.lua that box did not write is left alone.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if dir == "" {
				found, err := rexConfigDir(os.Getenv)
				if err != nil {
					return err
				}
				dir = found
			}
			path, err := installLua(dir)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), `wrote %s

Add this to %s, then run: rex config reload

  local box = require("box")
  box.setup()
`, path, filepath.Join(dir, "init.lua"))
			return err
		},
	}
	c.Flags().StringVar(&dir, "dir", "", "the Rex config `FOLDER` (default: the one Rex reads)")
	return c
}

func rexLuaCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "lua",
		Short: "Print box.lua, for a config you keep in git or Nix",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprint(cmd.OutOrStdout(), rexlua.Source)
			return err
		},
	}
}

// rexConfigDir returns the folder Rex reads init.lua from on macOS and Linux:
// that of $REX_CONFIG, or rex in $XDG_CONFIG_HOME, or ~/.config/rex.
func rexConfigDir(getenv func(string) string) (string, error) {
	if file := getenv("REX_CONFIG"); file != "" {
		return filepath.Dir(file), nil
	}
	if dir := getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "rex"), nil
	}
	if home := getenv("HOME"); home != "" {
		return filepath.Join(home, ".config", "rex"), nil
	}
	return "", errors.New("HOME is not set; name the Rex config folder with --dir")
}

// installLua writes box.lua to dir and returns its path. It refuses to replace
// a file that box did not write, or a link, whose target may be in a repo.
func installLua(dir string) (string, error) {
	path := filepath.Join(dir, rexlua.FileName)
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return "", err
	case !info.Mode().IsRegular():
		return "", fmt.Errorf("%s is not a plain file; update it from `box rex lua`", path)
	default:
		old, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		if !strings.HasPrefix(string(old), rexlua.Marker) {
			return "", fmt.Errorf("%s was not written by box; move it away first", path)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, []byte(rexlua.Source), 0o644)
}
