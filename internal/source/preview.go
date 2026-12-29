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
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/input"
)

// CursorRest is how long a cursor stays on a card before what follows the
// cursor acts on it, so moving over many box starts nothing for those on the
// way. It is longer than the time between two repeats of a held key, 90 ms at
// the macOS default, and short enough that a card the user stops at shows at
// once. A Preview waits it before it runs a command, in a field, so tests can
// shorten it. A list block waits it before it sends its cursor event.
const CursorRest = 150 * time.Millisecond

// previewTimeout bounds one run of a preview command. A Preview keeps it in a
// field, so tests can shorten it.
const previewTimeout = 30 * time.Second

// maxPreviewBytes caps the standard output one run of a preview command
// gives.
const maxPreviewBytes = 1 << 20

// previewCutLine is the last line of the text of a run whose output passed
// maxPreviewBytes.
var previewCutLine = fmt.Sprintf("[output cut at %d MiB]\n", maxPreviewBytes>>20)

// errTookTooLong is why a preview run stopped at its timeout failed.
var errTookTooLong = errors.New("took too long")

// Request is a command to run: by a Preview for one card, by a Producer for as
// long as a block lives, or by RunPopup.
type Request struct {
	// Argv is the argv to start, with no shell added.
	Argv []string
	// Env is added to the process environment (os.Environ) of the command. A
	// PATH in it is also where the program is looked for.
	Env []string
	// Dir is the working directory. Empty means the current one.
	Dir string
	// InBlock says that a Rex block runs the command; see blockGrace.
	InBlock bool
}

// Command returns the command of r, not started and with no input or output
// set.
func (r Request) Command() *exec.Cmd {
	cmd := exec.Command(r.Argv[0], r.Argv[1:]...)
	if path, ok := envValue(r.Env, "PATH"); ok && filepath.Base(r.Argv[0]) == r.Argv[0] {
		cmd.Path, cmd.Err = lookPath(r.Argv[0], path)
	}
	cmd.Dir = r.Dir
	if r.Env != nil {
		cmd.Env = append(os.Environ(), r.Env...)
	}
	return cmd
}

// Preview runs one command at a time for a text panel and sends each
// result as an input.TextMsg.
type Preview struct {
	send    func(tea.Msg)
	timeout time.Duration      // previewTimeout, shorter in tests
	wake    chan struct{}      // a Show came; holds one at most
	results chan previewResult // a run ended; holds one at most, as one runs at a time
	closing chan struct{}      // closed by Close
	wg      sync.WaitGroup     // the loop and the run going

	mu      sync.Mutex
	newest  shown              // the last Show
	stopRun context.CancelFunc // stops the run going; nil when none
	closed  bool

	// The loop owns these.
	pending settler // the Show in want, until its run starts; CursorRest, shorter in tests
	want    shown   // the Show the loop took last
	running bool
}

// shown is one Show, Fail or Stop: the request of a Show, or the error a Fail
// sends in place of a run, and its number, one more than the one before it.
type shown struct {
	req  Request
	fail error
	seq  uint64
}

// previewResult is what the run for the Show numbered seq gave.
type previewResult struct {
	seq uint64
	msg input.TextMsg
}

// NewPreview returns a Preview that sends through send. Call Close when done.
func NewPreview(send func(tea.Msg)) *Preview {
	return newPreview(send, CursorRest, previewTimeout)
}

// newPreview is NewPreview with the settle and the timeout given.
func newPreview(send func(tea.Msg), settle, timeout time.Duration) *Preview {
	p := &Preview{
		send:    send,
		timeout: timeout,
		wake:    make(chan struct{}, 1),
		results: make(chan previewResult, 1),
		closing: make(chan struct{}),
		pending: settler{settle: settle},
	}
	p.wg.Go(p.loop)
	return p
}

// Show asks for the output of req's command. It stops the run in progress,
// if any, whose result is then never sent: only the newest Show's result
// reaches send. After a settle of CursorRest with no newer Show, the
// command runs and its output is sent; a steady flow of Shows holds the run
// off until it rests.
//
// It returns the number of the run, above zero, which the TextMsg has too. A
// caller that asked for a newer one drops a message with an older number:
// send may have been called with it just before.
//
// The output is the command's standard output read whole, invalid UTF-8
// replaced. Past maxPreviewBytes the command is stopped and the text ends
// with a line that says it was cut. A run that fails sends the text with
// the error, which names the command and ends with the last line of its
// stderr; a run past previewTimeout is stopped and fails with
// errTookTooLong.
//
// Show returns at once: it never waits for a command or for send.
func (p *Preview) Show(req Request) (run uint64) {
	req.Argv, req.Env = slices.Clone(req.Argv), slices.Clone(req.Env)
	return p.replace(shown{req: req})
}

// Fail sends an input.TextMsg with err and no text at once, in place of a
// run, unless a newer Show or Fail came first. Like Show, it stops the run
// in progress, whose result is then never sent, returns at once and gives the
// number the message has.
func (p *Preview) Fail(err error) (run uint64) { return p.replace(shown{fail: err}) }

// Stop stops the run in progress, or drops the one that has not started, and
// sends nothing. It returns at once.
func (p *Preview) Stop() { p.replace(shown{}) }

// replace makes next the newest Show, numbered one past the one before it,
// stops the run in progress and wakes the loop. It returns the number. After
// Close it does nothing and returns 0.
func (p *Preview) replace(next shown) (seq uint64) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return 0
	}
	next.seq = p.newest.seq + 1
	p.newest = next
	if p.stopRun != nil {
		p.stopRun()
	}
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
	return next.seq
}

// Close stops the run in progress and waits for every goroutine of p, so
// nothing is sent once it returns. Show after Close does nothing. A send in
// progress holds Close up, so call it where send returns, such as after the
// program it sends to has ended, not from that program's update loop.
func (p *Preview) Close() {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		if p.stopRun != nil {
			p.stopRun()
		}
		close(p.closing)
	}
	p.mu.Unlock()
	p.wg.Wait()
}

// loop takes Shows and ended runs until Close. It is the only goroutine
// that calls send.
func (p *Preview) loop() {
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		due := p.next(timer)
		select {
		case <-p.closing:
			return
		case <-p.wake:
			p.take()
		case res := <-p.results:
			p.ran(res)
		case <-due:
		}
	}
}

// take takes the newest Show. It drops the pending one, whose settle must not
// count for this one: with it, settler would start a run while Shows still
// come. A Show is then pending until it settles, and a Fail sends its error.
func (p *Preview) take() {
	p.mu.Lock()
	p.want = p.newest
	p.mu.Unlock()
	p.pending.clear()
	switch {
	case p.want.fail != nil:
		p.deliver(p.want.seq, input.TextMsg{Err: p.want.fail})
	case len(p.want.req.Argv) > 0:
		p.pending.trigger(time.Now())
	}
}

// next starts the run for the Show in want once it has settled and no run
// is going. Otherwise it returns a channel that gets a value when the Show
// has settled, or nil when no Show is pending or a run is going.
func (p *Preview) next(timer *time.Timer) <-chan time.Time {
	if p.running {
		return nil
	}
	wait, now := p.pending.due(timer)
	if now {
		p.pending.clear()
		p.startRun(p.want)
	}
	return wait
}

// startRun runs the command of want on a goroutine of its own, unless a
// newer Show came, whose take is then due, or p is closed. The result goes
// to p.results.
func (p *Preview) startRun(want shown) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || want.seq != p.newest.seq {
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	p.stopRun = stop
	p.running = true
	p.wg.Go(func() {
		defer stop()
		p.results <- previewResult{seq: want.seq, msg: runText(ctx, want.req, p.timeout)}
	})
}

// ran takes the result of the run that ended and sends it, unless a newer
// Show came.
func (p *Preview) ran(res previewResult) {
	p.running = false
	p.mu.Lock()
	p.stopRun = nil
	p.mu.Unlock()
	p.deliver(res.seq, res.msg)
}

// deliver sends msg, numbered seq, when it is for the newest Show and p is not
// closed.
func (p *Preview) deliver(seq uint64, msg input.TextMsg) {
	msg.Run = seq
	p.mu.Lock()
	fresh := seq == p.newest.seq && !p.closed
	p.mu.Unlock()
	if fresh {
		p.send(msg)
	}
}

// runText runs req's command and returns its standard output as a TextMsg,
// as Show says. When ctx is done it stops the command.
func runText(ctx context.Context, req Request, timeout time.Duration) input.TextMsg {
	c := newCommand(req)
	name := commandName(c.argv)
	timed, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	running, stop := context.WithCancel(timed)
	defer stop()

	var out []byte
	end, err := c.runReading(running, func(r io.Reader) error {
		var readErr error
		out, readErr = io.ReadAll(io.LimitReader(r, maxPreviewBytes+1))
		if len(out) > maxPreviewBytes {
			stop() // the rest is not wanted
		}
		return readErr
	})
	if err != nil {
		return input.TextMsg{Err: startError(name, err)}
	}
	text := previewText(out)
	if len(out) > maxPreviewBytes {
		return input.TextMsg{Text: text} // the cut stopped it, not a failure
	}
	if errors.Is(timed.Err(), context.DeadlineExceeded) && end.failure() != nil {
		// Say why it was stopped, not the signal that stopped it.
		end.waitErr = fmt.Errorf("%w, stopped after %v", errTookTooLong, timeout)
	}
	return input.TextMsg{Text: text, Err: exitError(name, end)}
}

// previewText is out as text, each invalid UTF-8 sequence replaced by
// U+FFFD. Output past maxPreviewBytes is cut there and ends with
// previewCutLine.
func previewText(out []byte) string {
	if len(out) <= maxPreviewBytes {
		return strings.ToValidUTF8(string(out), "�")
	}
	text := strings.ToValidUTF8(string(out[:maxPreviewBytes]), "�")
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text + previewCutLine
}
