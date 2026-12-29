package rexplugin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"sync"
)

// block runs the server's requests for one block, in the order they came and
// off the control loop, so a slow block holds up neither the others nor the
// server's pings.
//
// The control loop calls its methods. Work a method hands to enqueue runs on
// another goroutine, and only that work touches impl.
type block struct {
	id     string
	sender *sender

	// ctx ends when the block starts to close, with io.EOF as its cause.
	ctx     context.Context
	cancel  context.CancelCauseFunc
	idle    chan struct{} // closed once all queued work is done
	streams map[uint64]context.CancelCauseFunc

	impl      Block // nil until created, and when NewBlock refused
	terminals sync.WaitGroup
}

func newBlock(id string, s *sender) *block {
	ctx, cancel := context.WithCancelCause(context.Background())
	idle := make(chan struct{})
	close(idle)
	return &block{
		id:      id,
		sender:  s,
		ctx:     ctx,
		cancel:  cancel,
		idle:    idle,
		streams: map[uint64]context.CancelCauseFunc{},
	}
}

// enqueue runs work after all work queued before it, without waiting for it.
// Work answers request id itself, unless it panics: then enqueue refuses it.
func (b *block) enqueue(id uint64, work func()) {
	before, done := b.idle, make(chan struct{})
	b.idle = done
	go func() {
		defer close(done)
		<-before
		err := b.guard(func() error {
			work()
			return nil
		})
		if err != nil {
			b.sender.refuse(id, codeInternal, err.Error())
		}
	}()
}

// guard runs work and turns a panic in it into an error. All blocks share this
// process, so a panic that got further would end the others too.
func (b *block) guard(work func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			b.sender.log.Printf("block %s: panic: %v\n%s", b.id, r, debug.Stack())
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return work()
}

// isIdle reports whether all queued work is done.
func (b *block) isIdle() bool {
	select {
	case <-b.idle:
		return true
	default:
		return false
	}
}

// create makes the block with newBlock.
func (b *block) create(m serverMessage, newBlock func(NewBlockInput) (Block, error)) {
	b.enqueue(m.ID, func() {
		impl, err := newBlock(NewBlockInput{
			SessionID: m.SessionID,
			BlockID:   m.BlockID,
			Creator:   m.Creator,
			Flavor:    m.Flavor,
			Options:   m.Options,
			Events:    &Events{blockID: m.BlockID, sender: b.sender},
		})
		if err != nil {
			code := codeInternal
			if _, ok := errors.AsType[InvalidInputError](err); ok {
				code = codeInvalidInput
			}
			b.sender.refuse(m.ID, code, err.Error())
			return
		}
		b.impl = impl
		b.sender.reply(m.ID, nil)
	})
}

// call runs a method of the block's API.
func (b *block) call(m serverMessage) {
	b.enqueue(m.ID, func() {
		if b.impl == nil {
			b.sender.refuse(m.ID, codeNotFound, "the block was not created")
			return
		}
		result, err := b.impl.Call(b.ctx, m.Method, m.Args)
		if err != nil {
			b.sender.refuse(m.ID, codeInternal, err.Error())
			return
		}
		b.sender.reply(m.ID, result)
	})
}

// openTerminal starts a terminal of the block on the data socket at endpoint.
// It runs until the block ends it, or the server through cancelTerminal or
// close.
func (b *block) openTerminal(m serverMessage, endpoint string) {
	ctx, cancel := context.WithCancelCause(b.ctx)
	b.streams[m.StreamID] = cancel
	b.enqueue(m.ID, func() {
		if b.impl == nil {
			cancel(io.EOF)
			b.sender.refuse(m.ID, codeNotFound, "the block was not created")
			return
		}
		header, err := dataHeader(m.Token)
		if err != nil {
			cancel(io.EOF)
			b.sender.refuse(m.ID, codeBadRequest, err.Error())
			return
		}
		// The recorded plugin replied before it connected, so do the same.
		b.sender.reply(m.ID, nil)
		b.terminals.Go(func() {
			defer cancel(io.EOF)
			s := stream{endpoint: endpoint, header: header, size: m.Size, env: m.Env}
			err := b.guard(func() error { return s.run(ctx, b.impl) })
			b.sender.post(closedMessage(m, s.sent.Load(), err))
		})
	})
}

// closedMessage reports the end of the terminal that open opened, after sent
// output bytes. err is nil when the block ended it on its own.
func closedMessage(open serverMessage, sent uint64, err error) dataClosedMessage {
	closed := dataClosedMessage{
		Type:           "data.closed",
		BlockID:        open.BlockID,
		StreamID:       open.StreamID,
		Count:          sent,
		TerminalResult: terminalResultDone,
	}
	if err != nil {
		closed.Code = closeCodeFailed
		closed.Message = err.Error()
		closed.TerminalResult = terminalResultFailed
	}
	return closed
}

// cancelTerminal ends the terminal on a stream, if it is open.
func (b *block) cancelTerminal(streamID uint64) {
	if cancel, ok := b.streams[streamID]; ok {
		delete(b.streams, streamID)
		cancel(io.EOF)
	}
}

// close ends the block's terminals, closes the block and then answers request
// id.
func (b *block) close(id uint64) {
	b.cancel(io.EOF)
	b.enqueue(id, func() {
		b.terminals.Wait()
		if b.impl != nil {
			if err := b.impl.Close(); err != nil {
				b.sender.log.Printf("close block %s: %v", b.id, err)
			}
		}
		b.sender.reply(id, nil)
	})
}
