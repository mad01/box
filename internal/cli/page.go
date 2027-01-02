package cli

import (
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"github.com/mad01/box/internal/host"
	"github.com/mad01/box/internal/pageview"
)

func pageCmd() *cobra.Command {
	var cfg pageview.Config
	c := &cobra.Command{
		Use:   "page FILE",
		Short: "Show a page of text boxes, and print the key that leaves it",
		Long: `Show the page in FILE on the terminal: JSON Lines, each one a part of the page,

  {"lines": ["TEXT" or [SPAN, ...], ...], "box": true, "edge": "#rrggbb", "share": 0.5}

A part with a box or an edge is a box, drawn as an image where the terminal shows
images. share is its part of the width, all of it when left out, and boxes
whose shares fit go beside each other. A part with neither is plain text. The
text may hold escape sequences for bold and the 8 colors.

j and k, the arrows, space, b, u, g and G scroll. Each letter of --keys ends
the page and is printed on stdout. Ctrl+c cancels, which exits with status 130.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPage(cmd.OutOrStdout(), args[0], cfg)
		},
	}
	c.Flags().StringVar(&cfg.Keys, "keys", "q", "the `LETTERS` that end the page")
	c.Flags().StringVar(&cfg.Footer, "footer", "q quit  j/k scroll", "the `TEXT` of the last row")
	addTextSizeFlag(c.Flags(), &cfg.TextSize)
	return c
}

func runPage(stdout io.Writer, path string, cfg pageview.Config) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("page: %w", err)
	}
	defer f.Close()
	if cfg.Parts, err = pageview.Read(f); err != nil {
		return fmt.Errorf("page: %w", err)
	}
	model := pageview.New(cfg)
	noFeed := func(func(tea.Msg)) (stop func()) { return func() {} }
	if err := host.Run(model, noFeed); err != nil {
		return fmt.Errorf("page: %w", err)
	}
	_, err = fmt.Fprintln(stdout, model.Pressed())
	return err
}
