package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/mad01/box/internal/feedstore"
	"github.com/mad01/box/internal/feedview"
	"github.com/mad01/box/internal/host"
	"github.com/mad01/box/internal/render"
)

// feedStyle is feed mode's default card style: entries dense.
const feedStyle = render.CardNone

func feedCmd() *cobra.Command {
	var cfg feedview.Config
	c := &cobra.Command{
		Use:   "feed",
		Short: "Follow cards piped to stdin as a log, newest at the bottom",
		Long: `Read card messages as JSON Lines on stdin and show them as a log of
entries, newest at the bottom (or at the top with --newest top), each with
its time: the card's at in local time, or the time its line arrived.

A card whose id is already in the feed replaces that entry in place, so a
producer that sends an event again does not show it twice. A card with no
id always adds an entry. Only the newest --max entries are kept.

The feed follows new entries. Up and down scroll one entry and page up and
page down one screen, and each stops following until the screen is back at
the newest entry. With the newest at the bottom, home goes to the oldest
entry and end follows again; with --newest top, end goes to the oldest and
home follows again. Type to filter, esc to
clear the filter, ctrl+c to quit. Keys come from the terminal, so stdin must
be a pipe: producer | box feed.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runFeed(cmd.InOrStdin(), cfg)
		},
	}
	c.Flags().AddFlagSet(feedFlags(&cfg))
	return c
}

// feedFlags returns the flags that shape the feed view, and sets cfg to their
// defaults. Setting one of them sets its field of cfg. They are the options
// of a feed block too; see flagOptions.
func feedFlags(cfg *feedview.Config) *pflag.FlagSet {
	cfg.Max, cfg.Style = feedstore.DefaultMax, feedStyle
	fs := pflag.NewFlagSet("feed", pflag.ContinueOnError)
	fs.Var((*entryLimit)(&cfg.Max), "max", "keep the newest `N` entries")
	addCardStyleFlag(fs, &cfg.Style)
	addNewestFlag(fs, &cfg.Newest, "show the newest entry at the `END` of the feed")
	addWrapLastFlag(fs, &cfg.WrapLast)
	// An unknown form is a flag error, so a usage error.
	fs.TextVar(&cfg.Clock, "clock", cfg.Clock,
		"draw each entry's time in `FORM`: "+strings.Join(feedview.ClockNames(), ", "))
	fs.BoolVar(&cfg.Flush, "no-margin", cfg.Flush, "start every row at the edge of the pane")
	return fs
}

// entryLimit is the value of --max, a number of entries. One below 1 is a flag
// error, so a usage error.
type entryLimit int

func (n *entryLimit) String() string { return strconv.Itoa(int(*n)) }

func (n *entryLimit) Type() string { return "int" }

func (n *entryLimit) Set(text string) error {
	v, err := strconv.ParseInt(text, 0, strconv.IntSize)
	if err != nil {
		return err
	}
	if v < 1 {
		return fmt.Errorf("must be at least 1, got %d", v)
	}
	*n = entryLimit(v)
	return nil
}

// runFeed runs feed mode on stdin with cfg until the user quits.
func runFeed(stdin io.Reader, cfg feedview.Config) error {
	if err := checkPipe(stdin, "feed"); err != nil {
		return err
	}
	model := feedview.New(cfg)
	if err := host.RunTUI(stdin, model); err != nil {
		return fmt.Errorf("feed: %w", err)
	}
	return nil
}
