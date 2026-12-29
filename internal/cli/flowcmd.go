package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/listview"
	"github.com/mad01/box/internal/rexplugin"
)

func flowCmd() *cobra.Command {
	b := emptyFlowBlock()
	b.starter = listview.ProcessStarter{}
	c := &cobra.Command{
		Use:   "flow",
		Short: "Show cards piped to stdin as they move from stage to stage",
		Long: `Read flow messages as JSON Lines on stdin and show the newest one: a row for
each stage, and the cards in the row of their stage. A card that is in another
stage in the next message slides there.

It draws images where the terminal shows them (the kitty graphics protocol),
and text elsewhere. A click on a card drawn as an image does its click action. r draws everything again, and ctrl+c quits. Keys come from
the terminal, so stdin must be a pipe: producer | box flow.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runFlow(cmd.Context(), cmd.InOrStdin(), b)
		},
	}
	addTextSizeFlag(c.Flags(), &b.textSize)
	return c
}

// runFlow shows the flow messages of stdin on the controlling terminal through
// b, as a flow block does on its own, until the user quits.
func runFlow(ctx context.Context, stdin io.Reader, b *flowBlock) (err error) {
	if err := checkPipe(stdin, "flow"); err != nil {
		return err
	}
	tty, err := os.OpenFile(ttyPath, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("flow: open terminal: %w", err)
	}
	defer tty.Close()
	fd := int(tty.Fd())
	size, err := ttySize(fd)
	if err != nil {
		return fmt.Errorf("flow: %w", err)
	}
	before, err := term.MakeRaw(fd)
	if err != nil {
		return fmt.Errorf("flow: set up the terminal: %w", err)
	}
	defer func() { err = errors.Join(err, term.Restore(fd, before)) }()

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	go input.Read(stdin, b.receive)
	err = b.show(ctx, rexplugin.Terminal{
		Size: size, Input: tty, Output: tty, Resized: ttySizes(ctx, fd),
	})
	if errors.Is(err, context.Canceled) {
		return ErrCanceled
	}
	return err
}

// ttySize returns the size of a terminal. The cells have no size where the
// terminal does not say how many pixels it has.
func ttySize(fd int) (rexplugin.Size, error) {
	ws, err := unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ)
	if err != nil {
		return rexplugin.Size{}, fmt.Errorf("read the size of the terminal: %w", err)
	}
	size := rexplugin.Size{Columns: int(ws.Col), Rows: int(ws.Row)}
	if ws.Col > 0 && ws.Row > 0 {
		size.CellWidth, size.CellHeight = int(ws.Xpixel/ws.Col), int(ws.Ypixel/ws.Row)
	}
	return size, nil
}

// ttySizes sends the size of a terminal after each change, until ctx ends.
func ttySizes(ctx context.Context, fd int) <-chan rexplugin.Size {
	changed := make(chan os.Signal, 1)
	signal.Notify(changed, syscall.SIGWINCH)
	sizes := make(chan rexplugin.Size)
	go func() {
		defer signal.Stop(changed)
		for {
			select {
			case <-ctx.Done():
				return
			case <-changed:
				size, err := ttySize(fd)
				if err != nil {
					continue // the terminal is going away, and ctx with it
				}
				select {
				case sizes <- size:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return sizes
}
