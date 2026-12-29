package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"

	"github.com/mad01/box/internal/input"
)

// ttyPath is the controlling terminal. Stdin is the card stream, so every
// mode reads keys from this terminal and draws on it. A Rex block has a
// terminal of its own instead; see cardBlock.
const ttyPath = "/dev/tty"

// checkPipe returns a usage error when stdin is a terminal; mode names the
// command in the message.
func checkPipe(stdin io.Reader, mode string) error {
	if isTerminal(stdin) {
		return fmt.Errorf("%w: stdin is a terminal; pipe card messages in: producer | box %s",
			ErrUsage, mode)
	}
	return nil
}

// runTUI shows model on the terminal, feeding it the lines of stdin, until
// the user quits. It returns ErrCanceled when Ctrl+C or an interrupt signal
// ended it.
func runTUI(stdin io.Reader, model tea.Model) error {
	run := runProgram
	if view, ok := model.(pictureView); ok && view.WantsPictures() {
		run = runPictures
	}
	return run(model, func(send func(tea.Msg)) (stop func()) {
		// Read returns at the end of stdin; when the user quits first, the
		// process exits with it still blocked on the pipe.
		go input.Read(stdin, send)
		return func() {}
	})
}

// runProgram shows model on the controlling terminal until the user quits;
// runOn says what feed does and what it returns.
func runProgram(model tea.Model, feed func(send func(tea.Msg)) (stop func())) error {
	tty, err := os.OpenFile(ttyPath, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("open terminal: %w", err)
	}
	defer tty.Close()
	return runOn(model, feed, tea.WithInput(tty), tea.WithOutput(tty))
}

// runOn shows model on the terminal opts set, the controlling one or that of
// a Rex block, until the user quits. feed starts whatever sends the model its
// input, and the stop it returns runs once the program has ended. It returns
// ErrCanceled when Ctrl+C or an interrupt signal ended the program.
func runOn(
	model tea.Model,
	feed func(send func(tea.Msg)) (stop func()),
	opts ...tea.ProgramOption,
) error {
	p := tea.NewProgram(model, opts...)
	stop := feed(p.Send)
	defer stop()
	_, err := p.Run()
	if errors.Is(err, tea.ErrInterrupted) {
		return ErrCanceled
	}
	return err
}

// isTerminal reports whether r is a terminal rather than a pipe or a file.
func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}
