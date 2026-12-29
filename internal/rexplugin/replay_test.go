package rexplugin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// The recorded sessions with a real Rex server.
const (
	controlSession    = "control-session.log"
	terminalSession   = "control-and-data-session.log"
	failedCallSession = "failed-call-and-done-session.log"
	// A restart of the plugin: one process saves its block and shuts down,
	// and the next one gets the block back.
	snapshotSession = "snapshot-session.log"
	restoreSession  = "restore-session.log"
	// A block with options, two that are refused for theirs, and a restart,
	// after which the first block comes back with the options it had.
	optionsSession        = "options-session.log"
	optionsRestoreSession = "options-restore-session.log"
)

// recordedBlock does what the block of a recorded session did.
type recordedBlock struct {
	create func(options json.RawMessage) error // refuses the block, when set
	output []string                            // drawn at the start, and one more after each resize
	call   func(method string, args json.RawMessage) (any, error)
	drawn  func() error // runs after the first draw, when set
	quit   string       // the input that ends the terminal, when set
	input  chan string
}

func (b *recordedBlock) Call(_ context.Context, method string, args json.RawMessage) (any, error) {
	return b.call(method, args)
}

func (b *recordedBlock) RunTerminal(ctx context.Context, t Terminal) error {
	go b.readInput(t)
	for i, text := range b.output {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil
			case <-t.Resized:
			}
		}
		if _, err := t.Output.Write([]byte(text)); err != nil {
			return err
		}
		if i == 0 && b.drawn != nil {
			if err := b.drawn(); err != nil {
				return err
			}
		}
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case in := <-b.input:
			if b.quit != "" && strings.Contains(in, b.quit) {
				return nil
			}
		}
	}
}

func (b *recordedBlock) readInput(t Terminal) {
	buf := make([]byte, 1024)
	for {
		n, err := t.Input.Read(buf)
		if err != nil {
			return
		}
		b.input <- string(buf[:n])
	}
}

func (b *recordedBlock) Close() error { return nil }

// TestReplay plays the server's half of each recorded session and checks that
// the plugin answers what the recorded plugin did.
func TestReplay(t *testing.T) {
	push := func(method string, args json.RawMessage) (any, error) {
		var card struct{ ID, Text string }
		if err := json.Unmarshal(args, &card); err != nil {
			return nil, err
		}
		if method != "push" || card.ID != "pr-1" || card.Text != "fix the thing" {
			return nil, errors.New("not the recorded call: " + method + string(args))
		}
		return map[string]int{"count": 1}, nil
	}
	fail := func(string, json.RawMessage) (any, error) {
		return nil, errors.New("plug/probe.lua:6: boom happened")
	}
	takeOptions := func(options json.RawMessage) error {
		switch string(options) {
		case `{"card_style":"line","rank":true}`:
			return nil
		case `{"nope":1}`:
			return InvalidInputError{
				`options: validating root: unexpected additional properties ["nope"]`,
			}
		case `5`:
			return InvalidInputError{"options must be an object"}
		default:
			return errors.New("not the recorded options: " + string(options))
		}
	}
	tests := []struct {
		name  string
		block recordedBlock
		emit  bool // emit the recorded event after the first draw
	}{
		// This session was recorded without its data socket. Its plugin was
		// the one of terminalSession, and so was its first frame.
		{controlSession, recordedBlock{
			call:   push,
			output: terminalOutput(readTranscript(t, terminalSession))[:1],
		}, true},
		{terminalSession, recordedBlock{
			call:   push,
			output: terminalOutput(readTranscript(t, terminalSession)),
		}, false},
		{failedCallSession, recordedBlock{
			call:   fail,
			output: terminalOutput(readTranscript(t, failedCallSession)),
			quit:   "q",
		}, false},
		{snapshotSession, recordedBlock{
			output: terminalOutput(readTranscript(t, snapshotSession)),
		}, false},
		{restoreSession, recordedBlock{
			output: terminalOutput(readTranscript(t, restoreSession)),
		}, false},
		{optionsSession, recordedBlock{create: takeOptions}, false},
		{optionsRestoreSession, recordedBlock{create: takeOptions}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chunks := readTranscript(t, tt.name)
			cfg := recordedConfig(t, chunks)
			cfg.NewBlock = func(in NewBlockInput) (Block, error) {
				b := tt.block
				if b.create != nil {
					if err := b.create(in.Options); err != nil {
						return nil, err
					}
				}
				b.input = make(chan string, 10)
				if tt.emit {
					b.drawn = func() error {
						return in.Events.Emit("picked", map[string]string{"id": "pr-1"})
					}
				}
				return &b, nil
			}
			startServer(t, cfg).replay(chunks)
		})
	}
}

// recordedConfig returns the version and creators the recorded plugin
// offered. The replay compares the welcome made from them to the recorded one,
// so a field Creator lacks shows as a difference.
func recordedConfig(t *testing.T, chunks []chunk) Config {
	t.Helper()
	for _, c := range chunks {
		if c.fromPlugin {
			var welcome welcomeMessage
			if err := json.Unmarshal(c.bytes, &welcome); err != nil {
				t.Fatal(err)
			}
			return Config{Version: welcome.Version, Creators: welcome.Creators}
		}
	}
	t.Fatal("no welcome in the transcript")
	return Config{}
}

// replay sends the server's chunks and checks the plugin's, up to the end of
// the session.
func (s *testServer) replay(chunks []chunk) {
	s.t.Helper()
	for _, c := range chunks {
		switch {
		case c.data && c.fromPlugin:
			s.wantOutput(c.bytes)
		case c.data:
			if _, err := s.terminal.Write(c.bytes); err != nil {
				s.t.Fatal(err)
			}
		case c.fromPlugin:
			for line := range strings.Lines(string(c.bytes)) {
				s.wantMessage(line)
			}
		default:
			s.send(s.withDataSocket(c.bytes))
		}
	}
	s.wantDone()
}

func (s *testServer) wantMessage(line string) {
	s.t.Helper()
	var ack ackMessage
	if err := json.Unmarshal([]byte(line), &ack); err != nil {
		s.t.Fatal(err)
	}
	if ack.Type == typeAck {
		s.wantAck(float64(ack.Seq))
		return
	}
	s.want(line)
}

// withDataSocket points a recorded hello at the test's data socket. The one
// it names belonged to the recorded server. Other messages pass unchanged.
func (s *testServer) withDataSocket(message []byte) []byte {
	s.t.Helper()
	var hello map[string]any
	if json.Unmarshal(message, &hello) != nil || hello["type"] != typeHello {
		return message
	}
	hello["data_endpoint"] = s.listener.Addr().String()
	line, err := json.Marshal(hello)
	if err != nil {
		s.t.Fatal(err)
	}
	return line
}
