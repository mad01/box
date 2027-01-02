package cli

import (
	"context"
	"errors"
	"fmt"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"github.com/mad01/box/internal/board"
	"github.com/mad01/box/internal/boardconfig"
	"github.com/mad01/box/internal/host"
	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/source"
)

func boardCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "board FILE",
		Short: "Show two panels of cards side by side or stacked, as a YAML file sets them",
		Long: `Read a board file and show its two panels in one split. Each panel is a
list or a feed, as box list and box feed draw them, or a text panel
that shows a command's output for the card under the other panel's
cursor. Each has a title, a frame and an input of its own: a command box runs, a stream, or a file
it follows. A command can run again when a file changes, when a trigger
command prints a line, or on a timer (refresh).
Nothing is piped in.

Tab moves the keys to the other panel, and each panel keeps its own filter
and cursor. Every other key works as in the panel's mode. Ctrl+c cancels,
which exits with status 130. With esc-quits: true in the file, esc quits
with status 0 once the panel has no marks and no filter to clear.

A board file:

  layout:
    columns: [todo, log]      # or rows: [todo, log], stacked
    first: 40%                # share of the first panel, default 50%
  panels:
    todo:
      title: TO DO
      show: list
      style: {card: line, border: rounded}
      input:
        run: [./todo-cards.sh]            # a list runs as it is
        refresh:                          # run it again on a change
          - changed: [todo.json]
    log:
      show: feed
      input:
        follow: build.jsonl               # read as tail -F does
        last: 50
        through: "jq -c -f card.jq"       # a string runs through sh -c

A command starts in the board file's folder, and a relative follow path
starts there too. box docs lists every key.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return fmt.Errorf("%w: want one board file, got %d arguments", ErrUsage, len(args))
			}
			return nil
		},
		RunE: func(_ *cobra.Command, args []string) error { return runBoard(args[0]) },
	}
}

// runBoard runs board mode on the board file at path until the user quits.
// A file box cannot use is a usage error.
func runBoard(path string) error {
	cfg, err := boardconfig.LoadForPane(path)
	if errors.Is(err, boardconfig.ErrInvalid) {
		return fmt.Errorf("%w: %w", ErrUsage, err)
	}
	if err != nil {
		return fmt.Errorf("board: %w", err)
	}
	l := &launcher{dir: cfg.Dir}
	feed := func(send func(tea.Msg)) (stop func()) { return l.startBoard(cfg, send) }
	if err := host.Run(board.New(cfg, l), feed); err != nil {
		return fmt.Errorf("board: %w", err)
	}
	return nil
}

// startBoard starts what fills the panels of the board l launches for: the
// inputs of cfg, and the runner of each text panel. They give the board an
// input.PanelMsg through send. Call it before the board gets any message. The
// stop it returns ends them all together and waits for them.
func (l *launcher) startBoard(cfg boardconfig.Config, send func(tea.Msg)) (stop func()) {
	closePreviews := l.attach(cfg, send)
	stopSources := startSources(cfg, l.boardHost, send)
	return func() {
		var wg sync.WaitGroup
		wg.Go(closePreviews)
		wg.Go(stopSources)
		wg.Wait()
	}
}

// startSources starts the input of each list and feed panel of cfg on host,
// each sending to its panel through send. A text panel has no input to start:
// its command runs when the cursor it follows moves. The stop it returns ends
// the inputs and waits for them, so no command a panel started outlives the
// board.
func startSources(cfg boardconfig.Config, host boardHost, send func(tea.Msg)) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for i, p := range cfg.Panels {
		if p.Input.Cursor != nil {
			continue
		}
		spec := sourceSpec(p.Input, cfg.Dir)
		spec.Env, spec.InBlock = host.env, host.inBlock
		wg.Go(func() {
			// Start reports its error in the input.EndMsg it sends last,
			// which the panel shows in its footer.
			_ = source.Start(
				ctx,
				spec,
				func(msg tea.Msg) { send(input.PanelMsg{Panel: i, Msg: msg}) },
			)
		})
	}
	return func() {
		cancel()
		wg.Wait()
	}
}

// sourceSpec maps a panel's input in the board file to what source starts,
// with dir as the folder commands start in.
func sourceSpec(in boardconfig.Input, dir string) source.Spec {
	spec := source.Spec{Dir: dir}
	switch {
	case in.Run != nil:
		spec.Run = in.Run.Argv()
		spec.Refresh = refreshSpec(in.Refresh)
	case in.Stream != nil:
		spec.Run = in.Stream.Command.Argv()
		spec.Restart = in.Stream.Restart
	default:
		spec.Follow, spec.Last = in.Follow.Path, in.Follow.Last
		if in.Follow.Through != nil {
			spec.Through = in.Follow.Through.Argv()
		}
	}
	return spec
}

// refreshSpec maps the triggers of a run input, nil when it has none.
func refreshSpec(r *boardconfig.Refresh) *source.Refresh {
	if r == nil {
		return nil
	}
	streams := make([][]string, 0, len(r.Streams))
	for _, c := range r.Streams {
		streams = append(streams, c.Argv())
	}
	return &source.Refresh{
		Changed: r.Changed,
		Streams: streams,
		Every:   r.Every,
		Settle:  r.Settle,
	}
}
