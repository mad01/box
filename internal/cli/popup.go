package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/rexplugin"
	"github.com/mad01/box/internal/source"
)

// popupMsg asks the program on a terminal of a block to run the command of req
// with that terminal to itself, and then to send what done makes of its end.
type popupMsg struct {
	req  source.Request
	done tea.ExecCallback
}

// popupTerminal opens the popups on one terminal of a block.
type popupTerminal struct {
	env    []string // that of the terminal: TERM and the like
	screen source.Screen
	typed  *os.File       // what the terminal writes here comes out of screen.Keys
	open   sync.WaitGroup // the popup that is open or being stopped, if any
	block  *sync.WaitGroup
}

// newPopupTerminal returns what opens the popups on t. From here on the keys
// of t come out of its screen: the program and a popup read them there in turn,
// and neither takes one that is for the other.
func (b *cardBlock) newPopupTerminal(
	t rexplugin.Terminal,
	size *terminalSize,
) (*popupTerminal, error) {
	keys, typed, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("open a pipe for the keys: %w", err)
	}
	go func() {
		_, _ = io.Copy(typed, t.Input)
		_ = typed.Close()
	}()
	return &popupTerminal{
		env: t.Env,
		screen: source.Screen{
			Keys:   keys,
			Output: t.Output,
			Size: func() (columns, rows int) {
				newest := size.newest.Load()
				return newest.Width, newest.Height
			},
			Resized: size.forPopup,
		},
		typed: typed,
		block: &b.popups,
	}, nil
}

// run returns the message that has the program on the terminal, which ends
// with ctx, open popup and wait until it ends.
func (p *popupTerminal) run(ctx context.Context, popup popupMsg) tea.Msg {
	req := popup.req
	req.Env = slices.Concat(p.env, req.Env)
	command := func() error {
		ended := make(chan error, 1)
		p.open.Go(func() { ended <- source.RunPopup(ctx, req, p.screen) })
		select {
		case err := <-ended:
			return err
		case <-ctx.Done():
			return ctx.Err() // the block waits for the stop; see close
		}
	}
	return tea.Exec(screenCommand(command), popup.done)()
}

// close ends the terminal, once its program has ended. A popup may still be
// stopping then. It is left to the block, which stops its other commands
// meanwhile: one after the other could take longer than Rex waits.
func (p *popupTerminal) close() {
	_ = p.typed.Close()
	p.block.Go(func() {
		p.open.Wait()
		_ = p.screen.Keys.Close()
	})
}

// screenCommand is a tea.ExecCommand that has a terminal already, so it does
// without the streams of the program.
type screenCommand func() error

func (c screenCommand) Run() error        { return c() }
func (screenCommand) SetStdin(io.Reader)  {}
func (screenCommand) SetStdout(io.Writer) {}
func (screenCommand) SetStderr(io.Writer) {}
