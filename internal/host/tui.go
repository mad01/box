// Package host runs a Bubble Tea program on a terminal: the controlling one, or
// one it is given, such as that of a Rex block. It puts the pictures of a view
// back after each write of the program, and lets several terminals share a view.
package host

import (
	"errors"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/sys/unix"

	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/pixel"
)

// TTYPath is the controlling terminal. Stdin is the card stream, so every
// mode reads keys from this terminal and draws on it. A Rex block has a
// terminal of its own instead; see RunOn.
const TTYPath = "/dev/tty"

// ErrCanceled marks a program the user ended with Ctrl+C, or that an interrupt
// signal ended.
var ErrCanceled = errors.New("canceled")

// RunTUI shows model on the terminal, feeding it the lines of stdin, until
// the user quits. It returns ErrCanceled when Ctrl+C or an interrupt signal
// ended it.
func RunTUI(stdin io.Reader, model tea.Model) error {
	return Run(model, func(send func(tea.Msg)) (stop func()) {
		// Read returns at the end of stdin; when the user quits first, the
		// process exits with it still blocked on the pipe.
		go input.Read(stdin, send)
		return func() {}
	})
}

// Run shows model on the controlling terminal until the user quits, with its
// pictures when it has them and wants them. RunOn says what feed does and what
// Run returns; opts are for the program, and do not set the terminal.
func Run(
	model tea.Model,
	feed func(send func(tea.Msg)) (stop func()),
	opts ...tea.ProgramOption,
) error {
	if view, ok := model.(pictureView); ok && view.WantsPictures() {
		return runPictures(model, feed, opts...)
	}
	return runProgram(model, feed, opts...)
}

// runProgram is Run for a model with no pictures.
func runProgram(
	model tea.Model,
	feed func(send func(tea.Msg)) (stop func()),
	opts ...tea.ProgramOption,
) error {
	tty, err := os.OpenFile(TTYPath, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("open terminal: %w", err)
	}
	defer tty.Close()
	return RunOn(model, feed, append(opts, tea.WithInput(tty), tea.WithOutput(tty))...)
}

// RunOn shows model on the terminal opts set, the controlling one or that of
// a Rex block, until the user quits. feed starts whatever sends the model its
// input, and the stop it returns runs once the program has ended. It returns
// ErrCanceled when Ctrl+C or an interrupt signal ended the program.
func RunOn(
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

// TTYSize returns the size of a terminal in cells, and the size of one cell in
// whole pixels, which is zero where the terminal does not say how many it has.
func TTYSize(fd int) (columns, rows int, cell pixel.Cell, err error) {
	ws, err := unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ)
	if err != nil {
		return 0, 0, pixel.Cell{}, fmt.Errorf("read the size of the terminal: %w", err)
	}
	if ws.Col > 0 && ws.Row > 0 {
		cell = pixel.Cell{W: float64(ws.Xpixel / ws.Col), H: float64(ws.Ypixel / ws.Row)}
	}
	return int(ws.Col), int(ws.Row), cell, nil
}
