package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// stopGrace is how long a stopped command's process group has between
// SIGTERM and SIGKILL, and how long Wait waits for the command's stderr to
// close once it has exited. A command can have a grace of its own.
const stopGrace = time.Second

// blockGrace is the stopGrace of a command a Rex block runs. A stop has to end
// inside the second Rex gives a plugin to shut down, also when a process that
// left the group holds the stderr open for one more grace.
//
// When such a command ends on its own, what it left running in its group is
// stopped at once, not when the block closes: the id of a group that has
// emptied can go to a stranger, and then the later stop would hit it.
const blockGrace = 400 * time.Millisecond

// groupPoll is how often a stop looks whether the process group is gone.
const groupPoll = 10 * time.Millisecond

// stderrTailBytes bounds the stderr kept per command, for the line an error
// shows.
const stderrTailBytes = 512

// maxNameBytes bounds the command name an error shows, so the stderr line
// after it stays in sight.
const maxNameBytes = 60

// command is one argv to start.
type command struct {
	argv []string
	dir  string
	// env is added to this process's environment for the command. Nil
	// leaves the command this process's environment as it is. A PATH in it is
	// also where the program is looked for.
	env []string
	// stdin, when set, is the command's standard input. It is closed in this
	// process once the command has started or failed to, so a write to its
	// other end fails once the command is gone. Nil means /dev/null.
	stdin *os.File
	// grace takes the place of stopGrace. Zero means stopGrace.
	grace time.Duration
	// stopRest also stops what the command left running in its process group
	// when it ended on its own.
	stopRest bool
	// kill takes the place of syscall.Kill in tests. Nil means that.
	kill func(pid int, sig syscall.Signal) error
}

// newCommand returns the command of req, with the stop rules of a Rex block
// when one runs it.
func newCommand(req Request) command {
	c := command{argv: req.Argv, dir: req.Dir, env: req.Env}
	if req.InBlock {
		c.grace, c.stopRest = blockGrace, true
	}
	return c
}

// process is a started command.
type process struct {
	cmd    *exec.Cmd
	grace  time.Duration
	kill   func(pid int, sig syscall.Signal) error
	stdout *os.File // the read end of the command's standard output
	stderr *stderrTail
}

// run starts c, passes the lines of its standard output to send as
// input.LineMsg and returns once c has exited: nil on a clean exit, else an
// error naming c that ends with the last line of its stderr. When ctx is
// done it stops c's process group.
func (c command) run(ctx context.Context, send func(tea.Msg)) error {
	name := commandName(c.argv)
	end, err := c.runReading(ctx, func(r io.Reader) error { return readLines(r, send) })
	if err != nil {
		return startError(name, err)
	}
	return exitError(name, end)
}

// startError says the command called name did not start, and why.
func startError(name string, err error) error {
	return fmt.Errorf("source: start %s: %w", name, err)
}

// exit is how a started command ended.
type exit struct {
	waitErr    error  // what Wait returned
	readErr    error  // why reading its standard output failed
	stderrLine string // the last line of its stderr with text in it
}

// runReading starts c, hands its standard output to read and returns how c
// ended once it has exited. The error is set only when c did not start.
// When ctx is done it stops c's process group.
func (c command) runReading(ctx context.Context, read func(io.Reader) error) (exit, error) {
	p, err := c.start()
	if err != nil {
		return exit{}, err
	}
	waited := make(chan struct{})
	var wg sync.WaitGroup
	var stopped bool
	wg.Go(func() { stopped = p.stopOnDone(ctx, waited) })

	readErr := read(p.stdout)
	_ = p.stdout.Close()
	waitErr := p.cmd.Wait()
	close(waited)
	wg.Wait()
	// Not twice: the group is gone after a stop. ctx cannot tell, since it may
	// have ended just after the command did.
	if c.stopRest && !stopped {
		p.stopGroup(waited)
	}
	return exit{waitErr: waitErr, readErr: readErr, stderrLine: p.stderr.lastLine()}, nil
}

// start starts c in a process group of its own, so a stop reaches every
// process it starts, with its standard output on a pipe.
func (c command) start() (*process, error) {
	if c.stdin != nil {
		defer c.stdin.Close()
	}
	if c.dir != "" {
		// Without this, a missing folder reads as if the program were missing.
		if _, err := os.Stat(c.dir); err != nil {
			return nil, err
		}
	}
	stdout, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer w.Close() // the command holds its own copy

	grace := c.grace
	if grace == 0 {
		grace = stopGrace
	}
	kill := c.kill
	if kill == nil {
		kill = syscall.Kill
	}
	cmd := Request{Argv: c.argv, Env: c.env, Dir: c.dir}.Command()
	if c.stdin != nil {
		cmd.Stdin = c.stdin
	}
	stderr := &stderrTail{}
	cmd.Stdout, cmd.Stderr = w, stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = grace
	if err := cmd.Start(); err != nil {
		_ = stdout.Close()
		return nil, err
	}
	return &process{cmd: cmd, grace: grace, kill: kill, stdout: stdout, stderr: stderr}, nil
}

// envValue returns the value env, a list of KEY=value, gives the variable
// called name. Of several it is the last, as for the command itself.
func envValue(env []string, name string) (string, bool) {
	for _, entry := range slices.Backward(env) {
		if value, ok := strings.CutPrefix(entry, name+"="); ok {
			return value, true
		}
	}
	return "", false
}

// lookPath finds the program called name in the folders of path, as
// exec.LookPath does in those of this process's own PATH. Like exec, it
// starts nothing from a relative folder.
func lookPath(name, path string) (string, error) {
	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) {
			continue
		}
		if found, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return found, nil
		}
	}
	return name, &exec.Error{Name: name, Err: exec.ErrNotFound}
}

// stopOnDone stops p's process group once ctx is done. It returns once waited
// is closed, after the command was waited for, or the stop is over, and
// reports whether it stopped the group.
func (p *process) stopOnDone(ctx context.Context, waited <-chan struct{}) (stopped bool) {
	select {
	case <-waited:
		return false
	case <-ctx.Done():
		p.stopGroup(waited)
		return true
	}
}

// stopGroup stops every process in p's process group: SIGTERM, then after
// the grace SIGKILL and a close of stdout, which a process outside the group
// may still hold open. It returns sooner when the group is gone and waited is
// closed. The group keeps its id for as long as a process is in it, also
// after the command itself was waited for.
func (p *process) stopGroup(waited <-chan struct{}) {
	group := -p.cmd.Process.Pid
	_ = p.kill(group, syscall.SIGTERM)
	grace := time.NewTimer(p.grace)
	defer grace.Stop()
	poll := time.NewTicker(groupPoll)
	defer poll.Stop()
	for waited != nil || p.kill(group, 0) == nil {
		select {
		case <-waited:
			waited = nil
		case <-poll.C:
		case <-grace.C:
			_ = p.kill(group, syscall.SIGKILL)
			_ = p.stdout.Close()
			return
		}
	}
}

// exitError says how the command called name ended, or returns nil for a
// clean exit.
func exitError(name string, end exit) error {
	if cause := end.failure(); cause != nil {
		return fmt.Errorf("source: %s: %w", name, cause)
	}
	if end.readErr != nil {
		return fmt.Errorf("source: read %s: %w", name, end.readErr)
	}
	return nil
}

// failure is why the command exited with a failure: the Wait error, then
// the last line of its stderr when it wrote one. It is nil for a clean exit.
func (e exit) failure() error {
	// ErrWaitDelay means the command exited cleanly and something it left
	// running held its stderr open: only the stderr tail is lost.
	if e.waitErr == nil || errors.Is(e.waitErr, exec.ErrWaitDelay) {
		return nil
	}
	if e.stderrLine == "" {
		return e.waitErr
	}
	return fmt.Errorf("%w: %s", e.waitErr, e.stderrLine)
}

// commandName names argv in an error: its words joined by spaces, a word
// that is empty or holds white space quoted, cut to maxNameBytes.
func commandName(argv []string) string {
	words := make([]string, len(argv))
	for i, word := range argv {
		if word == "" || strings.ContainsFunc(word, unicode.IsSpace) {
			word = strconv.Quote(word)
		}
		words[i] = word
	}
	name := strings.Join(words, " ")
	if len(name) <= maxNameBytes {
		return name
	}
	cut := maxNameBytes
	for cut > 0 && !utf8.RuneStart(name[cut]) {
		cut--
	}
	return name[:cut] + "..."
}

// stderrTail keeps the last stderrTailBytes a command writes to its stderr.
// exec copies into it from one goroutine and Wait returns after that copy
// ends, so reading it after Wait needs no lock.
type stderrTail struct {
	buf []byte
}

// Write keeps the end of what was written so far. It never fails.
func (s *stderrTail) Write(p []byte) (int, error) {
	n := len(p)
	if len(p) > stderrTailBytes {
		p = p[len(p)-stderrTailBytes:]
	}
	s.buf = append(s.buf, p...)
	if over := len(s.buf) - stderrTailBytes; over > 0 {
		s.buf = append(s.buf[:0], s.buf[over:]...)
	}
	return n, nil
}

// lastLine returns the last line with text in it, trimmed. Of a line longer
// than the tail it keeps the end.
func (s *stderrTail) lastLine() string {
	text := strings.TrimSpace(strings.ToValidUTF8(string(s.buf), ""))
	return strings.TrimSpace(text[strings.LastIndexByte(text, '\n')+1:])
}
