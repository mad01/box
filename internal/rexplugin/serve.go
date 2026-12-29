package rexplugin

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"
)

const (
	// goneGrace is how long blocks get to close when no shutdown message says:
	// the server went away, or something else ends the plugin.
	goneGrace = time.Second
	// byeMargin is the part of the shutdown grace kept for the bye, since
	// the server counts a plugin that ends without one as crashed.
	byeMargin = 100 * time.Millisecond
)

// Serve answers the server on the control channel until it shuts the plugin
// down or closes the channel, or ctx ends, and closes every block before it
// returns. After ctx ended, the error is its cause. A read of in may still be
// waiting then.
func Serve(ctx context.Context, in io.Reader, out io.Writer, cfg Config) error {
	p := &plugin{
		cfg:    cfg,
		sender: &sender{out: out, log: cfg.Log},
		blocks: map[string]*block{},
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	reads := make(chan controlRead)
	go readControl(ctx, in, reads)
	for {
		select {
		case <-ctx.Done():
			p.closeBlocks(goneGrace)
			return context.Cause(ctx)
		case read := <-reads:
			if len(bytes.TrimSpace(read.line)) > 0 && p.handle(read.line) {
				return nil
			}
			if read.err != nil {
				p.closeBlocks(goneGrace)
			}
			if errors.Is(read.err, io.EOF) {
				return nil
			}
			if read.err != nil {
				return fmt.Errorf("rexplugin: read from the server: %w", read.err)
			}
		}
	}
}

// controlRead is what one read of the control channel gave. The last line can
// come with the error that ended the channel.
type controlRead struct {
	line []byte
	err  error
}

// readControl passes the lines of in to reads until in or ctx ends.
func readControl(ctx context.Context, in io.Reader, reads chan<- controlRead) {
	lines := bufio.NewReader(in)
	for {
		line, err := lines.ReadBytes('\n')
		select {
		case <-ctx.Done():
			return
		case reads <- controlRead{line: line, err: err}:
		}
		if err != nil {
			return
		}
	}
}

// plugin is the state of the control loop. Only the loop's goroutine uses it,
// so it has no lock, and what a block does runs on goroutines of the block.
type plugin struct {
	cfg          Config
	sender       *sender
	dataEndpoint string
	blocks       map[string]*block
	// closing has the blocks that left blocks and may still be closing, so a
	// shutdown waits for them too.
	closing []*block
}

// handle acts on one message of the server. It reports whether the plugin is
// done.
func (p *plugin) handle(line []byte) (done bool) {
	var m serverMessage
	if err := json.Unmarshal(line, &m); err != nil {
		p.cfg.Log.Printf("cannot read a %q message: %v", m.Type, err)
		p.sender.refuse(m.ID, codeBadRequest, "the message is malformed")
		return false
	}
	switch m.Type {
	case typeHello:
		p.welcome(m)
	case typePing:
		p.sender.reply(m.ID, nil)
	case typeBlockSnapshot:
		// Blocks have no state to save, but Rex kills a plugin that refuses.
		p.sender.reply(m.ID, nil)
	case typeBlockCreate, typeBlockRestore:
		p.createBlock(m)
	case typeBlockEvent:
		p.sender.post(ackMessage{Type: typeAck, BlockID: m.BlockID, Seq: m.Seq})
	case typeBlockCall, typeTerminalOpen, typeDataCancel, typeBlockClose:
		p.handleBlock(m)
	case typeAck, typeStopping:
		// Nothing to do: events are not resent, and shutdown follows stopping.
	case typeCancel:
		// Its id is that of the request the server gave up on, which still
		// gets its one reply when it ends. No recording has this message:
		// the shape is from the names in the rex binary.
	case typeShutdown:
		p.closeBlocks(time.Duration(m.GraceMS)*time.Millisecond - byeMargin)
		p.sender.post(byeMessage{Type: "bye", Reason: typeShutdown})
		return true
	default:
		p.cfg.Log.Printf("no support for a %q message", m.Type)
		p.sender.refuse(m.ID, codeNotSupported, fmt.Sprintf("no support for %s", m.Type))
	}
	return false
}

func (p *plugin) welcome(m serverMessage) {
	p.dataEndpoint = m.DataEndpoint
	p.sender.post(welcomeMessage{
		Type:        "welcome",
		APIRevision: apiRevision,
		Version:     p.cfg.Version,
		Creators:    p.cfg.Creators,
	})
}

// createBlock makes the block m asks for. When the server asks again for an id
// it has, the new block takes the place of the old one.
func (p *plugin) createBlock(m serverMessage) {
	if _, ok := p.blocks[m.BlockID]; ok {
		p.closeBlock(m.BlockID, noRequest)
	}
	b := newBlock(m.BlockID, p.sender)
	p.blocks[m.BlockID] = b
	b.create(m, p.cfg.NewBlock)
}

// handleBlock passes a message on to the block it names.
func (p *plugin) handleBlock(m serverMessage) {
	b, ok := p.blocks[m.BlockID]
	if !ok {
		p.sender.refuse(m.ID, codeNotFound, "no block "+m.BlockID)
		return
	}
	switch m.Type {
	case typeBlockCall:
		b.call(m)
	case typeTerminalOpen:
		b.openTerminal(m, p.dataEndpoint)
	case typeDataCancel:
		b.cancelTerminal(m.StreamID)
	case typeBlockClose:
		p.closeBlock(m.BlockID, m.ID)
	}
}

// closeBlock starts to close a block, which has to be there, and answers
// request id once that is done. No message reaches the block from here on.
func (p *plugin) closeBlock(blockID string, id uint64) {
	b := p.blocks[blockID]
	delete(p.blocks, blockID)
	p.closing = append(slices.DeleteFunc(p.closing, (*block).isIdle), b)
	b.close(id)
}

// closeBlocks closes every block and waits for them and for those that were
// closing already, for at most grace.
func (p *plugin) closeBlocks(grace time.Duration) {
	timeout := time.After(grace)
	for id := range p.blocks {
		p.closeBlock(id, noRequest)
	}
	for _, b := range p.closing {
		select {
		case <-b.idle:
		case <-timeout:
			p.cfg.Log.Printf("block %s did not close within %s", b.id, grace)
			return
		}
	}
}
