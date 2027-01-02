// Package cli wires the box commands: list, feed and board mode, the Rex
// block plugin, and the version, docs and doctor commands.
package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mad01/box"
	"github.com/mad01/box/internal/host"
	"github.com/mad01/moon-kit/agentdoc/agentcli"
	"github.com/mad01/moon-kit/buildinfo"
)

// ErrUsage marks a command called the wrong way, such as an unknown flag or
// nothing piped to stdin. main exits 2 on it, and 1 on any other error.
var ErrUsage = errors.New("usage")

// ErrCanceled marks a mode the user ended with Ctrl+C, or that an interrupt
// signal ended. main exits with ExitCanceled on it and prints nothing.
var ErrCanceled = host.ErrCanceled

// ExitCanceled is the exit status of a canceled mode: 128 plus the number of
// the interrupt signal, as a shell reports a command Ctrl+C ended.
const ExitCanceled = 130

func Execute() error { return root().Execute() }

func root() *cobra.Command {
	c := &cobra.Command{
		Use:           "box",
		Short:         "Show JSON Lines from stdin as cards in a terminal UI",
		Version:       buildinfo.Get().Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	c.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return fmt.Errorf("%w: %w", ErrUsage, err)
	})
	c.AddCommand(
		listCmd(),
		feedCmd(),
		flowCmd(),
		pageCmd(),
		boardCmd(),
		pluginCmd(),
		rexCmd(),
		versionCmd(),
		agentcli.DocsCommand(box.OperatingDoc, box.Facts()),
		doctorCmd(),
	)
	return c
}
