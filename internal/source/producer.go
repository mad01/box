package source

import (
	"context"
	"fmt"
	"io"
	"log"
	"runtime/debug"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/input"
)

// Producer is a command that prints the card lines of one Rex block. It runs
// once, in a process group of its own, so a command that signals its group
// (kill 0) reaches neither this process nor another Producer. blockGrace says
// how it is stopped.
type Producer struct {
	cancel context.CancelFunc
	done   chan struct{} // closed once the command and its group are gone
}

// StartProducer starts req's command and returns at once. The lines of its
// standard output go to send as input.LineMsg, and its end as one
// input.EndMsg. The error of that is nil on a clean exit. Else it is the exit
// status with the last line of the command's stderr, or why the command did
// not start. It leaves out the command, unlike the errors of Start: a block
// has only the one, and its name would push the cause off a narrow footer.
// All other stderr is dropped. The EndMsg is quiet, since a block's producer may
// well print its cards once and be done. No EndMsg comes for a Stop.
//
// send is called from one goroutine, and it must return. A panic in it on a
// line stops the command and is the error of the EndMsg.
func StartProducer(req Request, send func(tea.Msg)) *Producer {
	ctx, cancel := context.WithCancel(context.Background())
	p := &Producer{cancel: cancel, done: make(chan struct{})}
	req.InBlock = true
	c := newCommand(req)
	go func() {
		defer close(p.done)
		err := c.produce(ctx, send)
		if ctx.Err() == nil {
			// Logged is all a panic on the end can be: nothing comes after it.
			_ = CatchPanic(func() error {
				send(input.EndMsg{Err: err, Quiet: true})
				return nil
			})
		}
	}()
	return p
}

// produce runs c as run does, but its error is only the cause. When reading
// c's output fails, it stops c, and that is the cause.
func (c command) produce(ctx context.Context, send func(tea.Msg)) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	end, err := c.runReading(ctx, func(r io.Reader) error {
		err := CatchPanic(func() error { return readLines(r, send) })
		if err != nil {
			stop() // nothing reads the rest
		}
		return err
	})
	if err != nil {
		return err
	}
	if end.readErr != nil {
		return end.readErr
	}
	return end.failure()
}

// CatchPanic runs f and turns a panic in it into an error. The blocks of a
// plugin share one process, so a panic over the lines of one command would
// end them all. Its stack goes to stderr, which Rex logs for a plugin.
func CatchPanic(f func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("source: panic: %v\n%s", r, debug.Stack())
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return f()
}

// Stop stops the command's process group, SIGTERM and then SIGKILL after
// blockGrace, and returns once it is gone and send is no longer called.
func (p *Producer) Stop() {
	p.cancel()
	<-p.done
}
