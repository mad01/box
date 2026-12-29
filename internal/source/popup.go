package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"github.com/muesli/cancelreader"
	"golang.org/x/sys/unix"
)

// Screen is a terminal that is not a tty, such as that of a Rex block.
type Screen struct {
	// Keys has what is typed. It is the read end of a pipe, because a read of
	// one can be canceled: what a command leaves unread stays in it.
	Keys *os.File
	// Output takes what the command draws, with nothing changed.
	Output io.Writer
	// Size returns the newest size, in cells.
	Size func() (columns, rows int)
	// Resized gets a value when the size changed.
	Resized <-chan struct{}
}

// size gives terminal the newest size of s. Unlike pty.Setsize it can run
// beside a close of terminal.
func (s Screen) size(terminal *os.File) error {
	conn, err := terminal.SyscallConn()
	if err != nil {
		return err
	}
	columns, rows := s.Size()
	size := &unix.Winsize{Col: uint16(columns), Row: uint16(rows)}
	var setErr error
	err = conn.Control(func(fd uintptr) {
		setErr = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, size)
	})
	return errors.Join(err, setErr)
}

// RunPopup runs req's command with s to itself and returns how it ended, as
// Run of an exec.Cmd does. The command gets a pseudo terminal, the controlling
// one of a session of its own, so it can do what it does in a pane: read keys
// one by one, ask for the size, run a shell.
//
// When ctx is done the terminal is gone: the command's process group gets
// SIGHUP and SIGTERM, and SIGKILL after blockGrace. What a command that ended
// on its own left in the background gets no more than the SIGHUP of the
// kernel, as when a pane closes.
func RunPopup(ctx context.Context, req Request, s Screen) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	keys, err := cancelreader.NewReader(s.Keys)
	if err != nil {
		return fmt.Errorf("source: read the keys: %w", err)
	}
	defer func() { _ = keys.Close() }()
	cmd := req.Command()
	terminal, err := s.start(cmd)
	if err != nil {
		return err
	}

	drawn, waited := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(drawn)
		_, _ = io.Copy(s.Output, terminal)
	}()
	var wg sync.WaitGroup
	wg.Go(func() { _, _ = io.Copy(terminal, keys) })
	wg.Go(func() { s.follow(terminal, waited) })
	wg.Go(func() {
		select {
		case <-waited:
		case <-ctx.Done():
			_ = terminal.Close() // sends the SIGHUP
			p := process{cmd: cmd, grace: blockGrace, kill: syscall.Kill, stdout: terminal}
			p.stopGroup(waited)
		}
	})

	err = cmd.Wait()
	close(waited)
	// The rest of what it drew. The wait has an end, because on Linux a process
	// it left in the background can hold the terminal open.
	select {
	case <-drawn:
	case <-time.After(blockGrace):
	}
	_ = terminal.Close()
	keys.Cancel()
	<-drawn
	wg.Wait()
	return err
}

// follow gives terminal each new size of s until ended is closed.
func (s Screen) follow(terminal *os.File, ended <-chan struct{}) {
	for {
		select {
		case <-ended:
			return
		case <-s.Resized:
			// A failure leaves the size it had, and there is no one to tell.
			_ = s.size(terminal)
		}
	}
}

// start starts cmd on a new pseudo terminal of the size of s and returns the
// end that takes the keys and gives the output. A close of it ends a read or
// write that waits on it.
func (s Screen) start(cmd *exec.Cmd) (*os.File, error) {
	opened, tty, err := pty.Open()
	if err != nil {
		return nil, fmt.Errorf("source: open a pseudo terminal: %w", err)
	}
	defer func() { _ = opened.Close() }()
	defer func() { _ = tty.Close() }() // the command holds its own copy
	terminal, err := nonblocking(opened)
	if err != nil {
		return nil, fmt.Errorf("source: open a pseudo terminal: %w", err)
	}
	if err := s.size(terminal); err != nil {
		_ = terminal.Close()
		return nil, fmt.Errorf("source: size the pseudo terminal: %w", err)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		_ = terminal.Close()
		return nil, err
	}
	return terminal, nil
}

// nonblocking returns a copy of f, which Close closes at once. With a
// descriptor that blocks, as pty.Open gives, Close waits for the read going on.
func nonblocking(f *os.File) (*os.File, error) {
	fd, err := unix.FcntlInt(f.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	if err := unix.SetNonblock(fd, true); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), f.Name()), nil
}
