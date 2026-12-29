package rexplugin

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"testing"
	"time"
)

// funcBlock is a block made of the functions a test sets.
type funcBlock struct {
	call     func(ctx context.Context) (any, error)
	terminal func(ctx context.Context, t Terminal) error
	closing  func()        // runs first in Close, when set
	closed   chan struct{} // closed by Close
}

func (b *funcBlock) Call(ctx context.Context, _ string, _ json.RawMessage) (any, error) {
	return b.call(ctx)
}

func (b *funcBlock) RunTerminal(ctx context.Context, t Terminal) error {
	return b.terminal(ctx, t)
}

func (b *funcBlock) Close() error {
	if b.closing != nil {
		b.closing()
	}
	close(b.closed)
	return nil
}

// startBlocks starts a server and creates blocks on it, named by their keys.
func startBlocks(t *testing.T, blocks map[string]*funcBlock) *testServer {
	t.Helper()
	s := startServer(t, Config{NewBlock: func(in NewBlockInput) (Block, error) {
		b, ok := blocks[in.BlockID]
		if !ok {
			return nil, errors.New("no such flavor")
		}
		b.closed = make(chan struct{})
		return b, nil
	}})
	s.send(s.withDataSocket([]byte(`{"type":"hello","api_revision":64}`)))
	s.want(`{"type":"welcome","api_revision":64,"version":"","creators":null}`)
	for id := range blocks {
		s.send(fmt.Appendf(nil, `{"type":"block.create","id":1,"block_id":%q}`, id))
		s.want(`{"type":"reply","id":1}`)
	}
	return s
}

// openTerminal asks for a terminal of block a, as stream 7.
func (s *testServer) openTerminal() {
	s.t.Helper()
	header := make([]byte, tokenBytes)
	s.send(fmt.Appendf(nil,
		`{"type":"terminal.open","id":2,"block_id":"a","stream_id":7,"token":%q}`,
		base64.RawURLEncoding.EncodeToString(header)))
	s.want(`{"type":"reply","id":2}`)
	s.wantOutput(append([]byte{dataVersion}, header...))
}

func untilDone(ctx context.Context, _ Terminal) error {
	<-ctx.Done()
	return nil
}

func TestEndOfControlChannelClosesBlocks(t *testing.T) {
	b := &funcBlock{terminal: untilDone}
	s := startBlocks(t, map[string]*funcBlock{"a": b})
	s.openTerminal()

	s.control.Close()

	s.want(`{"type":"data.closed","block_id":"a","stream_id":7,"code":7,"count":0,` +
		`"message":"EOF","terminal_result":"failed"}`)
	s.wantDone()
	receive(t, b.closed, "Close")
}

func TestUnknownMessages(t *testing.T) {
	s := startBlocks(t, nil)

	s.send([]byte(`{"type":"new.notice","block_id":"a"}`))
	s.send([]byte(`this is not JSON`))
	s.send([]byte(`{"type":"cancel","id":3,"cause":"other"}`))
	s.send([]byte(`{"type":"new.request","id":4,"timeout_ms":1000}`))
	s.want(`{"type":"reply","id":4,` +
		`"error":{"code":"not_supported","message":"no support for new.request"}}`)
	s.send([]byte(`{"type":"ping","id":"five"}`))
	s.send([]byte(`{"type":"ping","id":6,"seq":"not a number"}`))
	s.want(`{"type":"reply","id":6,` +
		`"error":{"code":"bad_request","message":"the message is malformed"}}`)
	s.send([]byte(`{"type":"ping","id":7}`))
	s.want(`{"type":"reply","id":7}`)
}

func TestRequestsForMissingBlocks(t *testing.T) {
	s := startBlocks(t, nil)

	s.send([]byte(`{"type":"block.call","id":1,"block_id":"a","method":"push"}`))
	s.want(`{"type":"reply","id":1,"error":{"code":"not_found","message":"no block a"}}`)

	s.send([]byte(`{"type":"block.create","id":2,"block_id":"b"}`))
	s.want(`{"type":"reply","id":2,"error":{"code":"internal","message":"no such flavor"}}`)
	for _, request := range []string{"block.call", "terminal.open"} {
		s.send(fmt.Appendf(nil, `{"type":%q,"id":3,"block_id":"b"}`, request))
		s.want(`{"type":"reply","id":3,` +
			`"error":{"code":"not_found","message":"the block was not created"}}`)
	}
	s.send([]byte(`{"type":"block.close","id":4,"block_id":"b"}`))
	s.want(`{"type":"reply","id":4}`)
}

func TestSlowCallHoldsUpOnlyItsBlock(t *testing.T) {
	slow := &funcBlock{call: func(ctx context.Context) (any, error) {
		<-ctx.Done()
		return nil, errors.New("gave up")
	}}
	quick := &funcBlock{call: func(context.Context) (any, error) { return "quick", nil }}
	s := startBlocks(t, map[string]*funcBlock{"slow": slow, "quick": quick})

	s.send([]byte(`{"type":"block.call","id":2,"block_id":"slow"}`))
	s.send([]byte(`{"type":"ping","id":3}`))
	s.want(`{"type":"reply","id":3}`)
	s.send([]byte(`{"type":"block.call","id":4,"block_id":"quick"}`))
	s.want(`{"type":"reply","id":4,"result":"quick"}`)

	s.send([]byte(`{"type":"block.close","id":5,"block_id":"slow"}`))
	s.want(`{"type":"reply","id":2,"error":{"code":"internal","message":"gave up"}}`)
	s.want(`{"type":"reply","id":5}`)
}

func TestShutdownDoesNotWaitForeverForABlock(t *testing.T) {
	stuck := make(chan struct{})
	defer close(stuck)
	b := &funcBlock{call: func(context.Context) (any, error) {
		<-stuck
		return nil, nil
	}}
	s := startBlocks(t, map[string]*funcBlock{"a": b})

	s.send([]byte(`{"type":"block.call","id":2,"block_id":"a"}`))
	s.send([]byte(`{"type":"shutdown","grace_ms":150}`))
	s.want(`{"type":"bye","reason":"shutdown"}`)
	s.wantDone()
}

func TestShutdownWaitsForABlockThatIsClosing(t *testing.T) {
	b := &funcBlock{closing: func() { time.Sleep(50 * time.Millisecond) }}
	s := startBlocks(t, map[string]*funcBlock{"a": b})

	s.send([]byte(`{"type":"block.close","id":2,"block_id":"a"}`))
	s.send([]byte(`{"type":"shutdown","grace_ms":5000}`))
	s.want(`{"type":"reply","id":2}`)
	s.want(`{"type":"bye","reason":"shutdown"}`)
	s.wantDone()
}

func TestASecondCreateReplacesTheBlock(t *testing.T) {
	made := make(chan *funcBlock, 2)
	s := startServer(t, Config{NewBlock: func(NewBlockInput) (Block, error) {
		b := &funcBlock{closed: make(chan struct{})}
		made <- b
		return b, nil
	}})

	s.send([]byte(`{"type":"block.create","id":1,"block_id":"a"}`))
	s.want(`{"type":"reply","id":1}`)
	s.send([]byte(`{"type":"block.restore","id":2,"block_id":"a"}`))
	s.want(`{"type":"reply","id":2}`)
	receive(t, (<-made).closed, "Close of the first block")
	second := <-made
	select {
	case <-second.closed:
		t.Fatal("the second block is closed too")
	default:
	}
	s.send([]byte(`{"type":"block.close","id":3,"block_id":"a"}`))
	s.want(`{"type":"reply","id":3}`)
	receive(t, second.closed, "Close of the second block")
}

// TestAPanicEndsOnlyItsRequest would end the test itself with a panic that got
// past the block.
func TestAPanicEndsOnlyItsRequest(t *testing.T) {
	bad := &funcBlock{
		call:     func(context.Context) (any, error) { panic("bad call") },
		terminal: func(context.Context, Terminal) error { panic("bad draw") },
		closing:  func() { panic("bad close") },
	}
	good := &funcBlock{call: func(context.Context) (any, error) { return "fine", nil }}
	s := startBlocks(t, map[string]*funcBlock{"a": bad, "good": good})

	for id := 10; id < 12; id++ { // a panic leaves the block's queue running
		s.send(fmt.Appendf(nil, `{"type":"block.call","id":%d,"block_id":"a"}`, id))
		s.want(fmt.Sprintf(`{"type":"reply","id":%d,`+
			`"error":{"code":"internal","message":"panic: bad call"}}`, id))
	}
	s.openTerminal()
	s.want(`{"type":"data.closed","block_id":"a","stream_id":7,"code":7,"count":0,` +
		`"message":"panic: bad draw","terminal_result":"failed"}`)
	s.send([]byte(`{"type":"block.close","id":12,"block_id":"a"}`))
	s.want(`{"type":"reply","id":12,"error":{"code":"internal","message":"panic: bad close"}}`)

	s.send([]byte(`{"type":"block.call","id":13,"block_id":"good"}`))
	s.want(`{"type":"reply","id":13,"result":"fine"}`)
}

func TestEmitRefusesAnOversizedEvent(t *testing.T) {
	var out bytes.Buffer
	events := &Events{blockID: "a", sender: &sender{out: &out, log: log.New(t.Output(), "", 0)}}

	err := events.Emit("action", strings.Repeat("x", maxEventBytes))
	if err == nil || !strings.Contains(err.Error(), "event action is over 1 MiB") {
		t.Errorf("Emit of an oversized event = %v, want an error that says so", err)
	}
	if out.Len() > 0 {
		t.Errorf("Emit sent %d bytes of an oversized event, want none", out.Len())
	}

	if err := events.Emit("action", "small"); err != nil {
		t.Fatalf("Emit after an oversized event = %v, want nil", err)
	}
	want := `{"type":"block.action","block_id":"a","seq":1,` +
		`"action":{"type":"event","payload":{"name":"action","payload":"small"}}}` + "\n"
	if out.String() != want {
		t.Errorf("Emit sent %s, want %s", out.String(), want)
	}
}

func TestTerminalEnds(t *testing.T) {
	const closed = `{"type":"data.closed","block_id":"a","stream_id":7,"count":0,`
	tests := []struct {
		name     string
		terminal func(context.Context, Terminal) error
		end      func(*testServer)
		want     string
	}{
		{
			name:     "the block is done",
			terminal: func(context.Context, Terminal) error { return nil },
			end:      func(*testServer) {},
			want:     closed + `"terminal_result":"done"}`,
		},
		{
			name:     "the block fails",
			terminal: func(context.Context, Terminal) error { return errors.New("no cards") },
			end:      func(*testServer) {},
			want:     closed + `"code":7,"message":"no cards","terminal_result":"failed"}`,
		},
		{
			name:     "the server cancels it",
			terminal: untilDone,
			end: func(s *testServer) {
				s.send([]byte(`{"type":"data.cancel","block_id":"a","stream_id":7}`))
			},
			want: closed + `"code":7,"message":"EOF","terminal_result":"failed"}`,
		},
		{
			name:     "the server closes the socket",
			terminal: untilDone,
			end:      func(s *testServer) { _ = s.terminal.Close() },
			want:     closed + `"code":7,"message":"EOF","terminal_result":"failed"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := startBlocks(t, map[string]*funcBlock{"a": {terminal: tt.terminal}})
			s.openTerminal()
			tt.end(s)
			s.want(tt.want)
		})
	}
}

func TestTerminalOpenReportsAFailedConnection(t *testing.T) {
	s := startBlocks(t, map[string]*funcBlock{"a": {terminal: untilDone}})
	_ = s.listener.Close()

	s.send(fmt.Appendf(nil, `{"type":"terminal.open","id":2,"block_id":"a","token":%q}`,
		base64.RawURLEncoding.EncodeToString(make([]byte, tokenBytes))))
	s.want(`{"type":"reply","id":2}`)
	closed := receive(t, s.replies, "data.closed")
	message, _ := closed["message"].(string)
	if closed["type"] != "data.closed" || !strings.HasPrefix(message, "connect the terminal: ") {
		t.Errorf("the plugin sent %v, want a data.closed that names the connection", closed)
	}
}
