package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/rexplugin"
	"github.com/mad01/box/internal/source"
	"github.com/mad01/thismoon/buildinfo"
)

func pluginCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "plugin",
		Short: "Serve card blocks to Rex, which starts this command itself",
		Long: `Serve card blocks to a Rex server as a Rex block plugin.

Rex starts this command and talks to it over the pipes it names in
` + rexplugin.PipesEnv + `, so it does nothing useful in a shell. Name it in Rex's init.lua:

  rex.plugin{ name = "box", command = { "/path/to/box", "plugin" } }

It offers four kinds of block. com.mad01.box.list shows what box list
shows, and com.mad01.box.feed what box feed shows. The flags that shape
the view are options of the block, such as {"card_style": "line"}.

The option command starts a program that prints the block's card messages, the
ones the mode reads on stdin:

  {"command": ["/path/to/producer", "arg"], "env": {"PATH": "..."}, "cwd": "/path"}

The block's apply method takes such messages too:

  rex block call -b BLOCK apply \
    '{"messages":[{"type":"card","id":"a","lines":["hello"]}]}'

An emit action of a list sends the block event "action", with the payload
{"action": NAME, "id": CARD_ID}. With the option cursor_events, a list also
sends the event "cursor", with the payload {"id": CARD_ID}, when its cursor
comes to rest on another card.

com.mad01.box.board shows what box board shows. The option file names the
board file, or config holds the board itself:

  {"file": "/path/to/board.yaml", "env": {"PATH": "..."}}

com.mad01.box.flow shows cards that move from stage to stage, drawn as images
where the terminal can. Its command prints flow messages. A click on a card
does the card's click action, and an emit one sends the event "action".

box docs has the rest under "rex block".`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runPlugin(os.Getenv(rexplugin.PipesEnv), cmd.ErrOrStderr())
		},
	}
}

// runPlugin serves blocks on the control channel pipes names until the server
// is done with the plugin, or a signal ends it, which is an error that names
// the signal. Problems go to stderr, which Rex logs.
func runPlugin(pipes string, stderr io.Writer) error {
	in, out, err := rexplugin.OpenPipes(pipes)
	if errors.Is(err, rexplugin.ErrNoPipes) {
		return fmt.Errorf("%w: rex starts this command; see box plugin --help", ErrUsage)
	}
	if err != nil {
		return fmt.Errorf("plugin: %w", err)
	}
	defer in.Close()
	defer out.Close()

	// When the server dies, stderr breaks with it, and by default the first
	// write to it would end the program before its blocks are closed. Asking
	// for the signal turns that into a failed write.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	// These would end the program at once too, and leave its producers running.
	ctx, stop := signal.NotifyContext(context.Background(),
		syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer stop()

	cfg, err := pluginConfig(stderr)
	if err != nil {
		return fmt.Errorf("plugin: %w", err)
	}
	if err := rexplugin.Serve(ctx, in, out, cfg); err != nil {
		return fmt.Errorf("plugin: %w", err)
	}
	return nil
}

// pluginConfig is what box offers a Rex server.
func pluginConfig(stderr io.Writer) (rexplugin.Config, error) {
	var flavors []rexplugin.Flavor
	for _, f := range blockFlavors {
		options, err := f.optionsSchema()
		if err != nil {
			return rexplugin.Config{}, fmt.Errorf(
				"encode the options of a %s block: %w",
				f.name,
				err,
			)
		}
		flavors = append(flavors, rexplugin.Flavor{
			Name:          f.name,
			Title:         f.title,
			Description:   f.description,
			OptionsSchema: options,
			UI:            []string{rexplugin.UITerminal},
		})
	}
	flowSchema, err := flowOptions(&source.Request{}, new(pixel.TextSize)).schema()
	if err != nil {
		return rexplugin.Config{}, fmt.Errorf("encode the options of a flow block: %w", err)
	}
	flavors = append(flavors, rexplugin.Flavor{
		Name:          flowFlavor,
		Title:         "Card flow",
		Description:   "Cards that move from stage to stage, drawn as images",
		OptionsSchema: flowSchema,
		UI:            []string{rexplugin.UITerminal},
	})
	return rexplugin.Config{
		Version: buildinfo.Get().Version,
		Creators: []rexplugin.Creator{{
			Name:        "com.mad01.box",
			Title:       "Cards",
			Description: "Shows cards as a list to pick from, as a log, as a board of two panels, or as a flow of stages",
			Flavors:     flavors,
			API:         rexplugin.API{Events: blockEventSchemas(), Methods: blockMethods()},
		}},
		NewBlock: func(in rexplugin.NewBlockInput) (rexplugin.Block, error) {
			if in.Flavor == flowFlavor {
				return newFlowBlock(in.Options, in.Events)
			}
			return newCardBlock(in.Flavor, in.Options, in.Events)
		},
		Log: log.New(stderr, "box plugin: ", 0),
	}, nil
}
