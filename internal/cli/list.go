package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/mad01/box/internal/host"
	"github.com/mad01/box/internal/listview"
	"github.com/mad01/box/internal/order"
	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/render"
)

// listStyle is list mode's default card style: a blank row between cards.
const listStyle = render.CardSpace

func listCmd() *cobra.Command {
	var out string
	var cfg listview.Config
	c := &cobra.Command{
		Use:   "list",
		Short: "Pick from cards piped to stdin: filter, mark, and press enter to act",
		Long: `Read card messages as JSON Lines on stdin and show them as a list.

Type to filter, space to mark, enter to run the enter action of the marked
cards (or of the cursor card when none is marked), esc to clear the marks and
then the filter, ctrl+c to cancel, which exits with status 130. With
--esc-quits, esc quits with status 0 once there are no marks and no filter
left to clear, as in a popup. The letters the filter matches are underlined.
With --rank, the best match comes first while the filter holds text. Keys come from the
terminal, so stdin must be a pipe: producer | box list.

A card with a new id goes at the bottom, or at the top with --newest top. A
card whose id is shown replaces it in place, and a snapshot keeps its own
order.

A run action starts its argv directly, with no shell. An emit action appends
{"action": NAME, "id": CARD_ID} as one JSON line to the --out file.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runList(cmd.InOrStdin(), out, cfg)
		},
	}
	c.Flags().StringVar(&out, "out", "", "append emit actions to `FILE` as JSON lines")
	c.Flags().AddFlagSet(listFlags(&cfg))
	return c
}

// listFlags returns the flags that shape the list view, and sets cfg to their
// defaults. Setting one of them sets its field of cfg. They are the options
// of a list block too; see flagOptions.
func listFlags(cfg *listview.Config) *pflag.FlagSet {
	cfg.Style = listStyle
	fs := pflag.NewFlagSet("list", pflag.ContinueOnError)
	addCardStyleFlag(fs, &cfg.Style)
	addNewestFlag(fs, &cfg.Newest, "put a card with a new id at the `END` of the list")
	fs.BoolVar(&cfg.EscQuits, "esc-quits", false,
		"quit on esc when there are no marks and no filter to clear")
	addWrapLastFlag(fs, &cfg.WrapLast)
	fs.BoolVar(&cfg.Rank, "rank", false,
		"while the filter holds text, show the best match first")
	fs.BoolVar(&cfg.Pictures, "pictures", false,
		"draw each card as an image where the terminal shows images, and as text elsewhere")
	addTextSizeFlag(fs, &cfg.TextSize)
	return fs
}

// addTextSizeFlag adds --text-size to fs, setting size.
func addTextSizeFlag(fs *pflag.FlagSet, size *pixel.TextSize) {
	fs.Var(size, "text-size",
		"the size of the text in images, in `PERCENT` of the terminal's text")
}

// addWrapLastFlag adds --wrap-last to fs, setting wrap. It is off by default,
// so a card draws as it always has.
func addWrapLastFlag(fs *pflag.FlagSet, wrap *bool) {
	fs.BoolVar(wrap, "wrap-last", false,
		"give a card's last line a second row when it is too wide, broken at a space")
}

// addCardStyleFlag adds --card-style to fs, setting style, which holds the
// mode's default. An unknown style is a flag error, so a usage error.
func addCardStyleFlag(fs *pflag.FlagSet, style *render.CardStyle) {
	fs.TextVar(style, "card-style", *style,
		"set cards apart with `STYLE`: "+strings.Join(render.CardStyleNames(), ", "))
}

// addNewestFlag adds --newest to fs, setting newest, which holds the default.
// usage says what goes at the end the flag names. An unknown end is a flag
// error, so a usage error.
func addNewestFlag(fs *pflag.FlagSet, newest *order.Newest, usage string) {
	fs.TextVar(newest, "newest", *newest, usage+": "+strings.Join(order.Names(), ", "))
}

// runList runs list mode on stdin with cfg until the user quits.
func runList(stdin io.Reader, outPath string, cfg listview.Config) error {
	if err := checkPipe(stdin, "list"); err != nil {
		return err
	}
	cfg.Starter = listview.ProcessStarter{}
	if outPath != "" {
		f, err := os.OpenFile(outPath, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
		if err != nil {
			return fmt.Errorf("open --out: %w", err)
		}
		defer f.Close()
		cfg.Emitter = listview.NewJSONEmitter(f)
	}
	if err := host.RunTUI(stdin, listview.New(cfg)); err != nil {
		return fmt.Errorf("list: %w", err)
	}
	return nil
}
