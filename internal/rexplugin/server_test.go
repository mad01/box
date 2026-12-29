package rexplugin

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// testTimeout ends a test that waits for something that does not come.
const testTimeout = 5 * time.Second

// testServer plays the Rex server's side of a session with Serve.
type testServer struct {
	t        *testing.T
	control  *os.File
	replies  chan map[string]any // the plugin's messages, without its acks
	acked    chan float64        // the seq of each ack
	served   chan error          // what Serve returned
	listener net.Listener        // the data socket
	terminal net.Conn            // the open terminal, once accepted
}

func startServer(t *testing.T, cfg Config) *testServer {
	t.Helper()
	if cfg.Log == nil {
		cfg.Log = log.New(t.Output(), "", 0)
	}
	// The path of a unix socket has to be short, which t.TempDir is not.
	dir, err := os.MkdirTemp("", "rex")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	listener, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	// The operating system's pipe holds what the server sends after the
	// plugin has stopped reading, as Rex does at a shutdown.
	in, control, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close() })
	fromPlugin, out := io.Pipe()
	s := &testServer{
		t:        t,
		control:  control,
		replies:  make(chan map[string]any, 100),
		acked:    make(chan float64, 100),
		served:   make(chan error, 1),
		listener: listener,
	}
	go s.readPlugin(fromPlugin)
	go func() {
		s.served <- Serve(t.Context(), in, out, cfg)
		_ = out.Close()
	}()
	t.Cleanup(func() { control.Close() })
	return s
}

func (s *testServer) readPlugin(from io.Reader) {
	lines := bufio.NewScanner(from)
	for lines.Scan() {
		var m map[string]any
		if err := json.Unmarshal(lines.Bytes(), &m); err != nil {
			s.t.Errorf("the plugin sent %q: %v", lines.Bytes(), err)
			return
		}
		if m["type"] == typeAck {
			s.acked <- m["seq"].(float64)
			continue
		}
		s.replies <- m
	}
}

// send writes raw control bytes to the plugin.
func (s *testServer) send(data []byte) {
	s.t.Helper()
	if _, err := s.control.Write(append(bytes.TrimSuffix(data, []byte("\n")), '\n')); err != nil {
		s.t.Fatalf("send %s: %v", data, err)
	}
}

// receive waits for a value on ch.
func receive[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(testTimeout):
		t.Fatalf("no %s within %s", what, testTimeout)
		panic("unreachable")
	}
}

// want checks that the plugin's next message, acks aside, is the JSON want.
func (s *testServer) want(want string) {
	s.t.Helper()
	var wanted map[string]any
	if err := json.Unmarshal([]byte(want), &wanted); err != nil {
		s.t.Fatalf("bad test JSON %s: %v", want, err)
	}
	if got := receive(s.t, s.replies, want); !reflect.DeepEqual(got, wanted) {
		s.t.Fatalf("the plugin sent %v, want %v", got, wanted)
	}
}

// wantAck waits until the plugin has acked seq.
func (s *testServer) wantAck(seq float64) {
	s.t.Helper()
	for receive(s.t, s.acked, "ack") < seq {
	}
}

// wantOutput checks the next bytes on the data socket, which it accepts first
// when the terminal is new.
func (s *testServer) wantOutput(want []byte) {
	s.t.Helper()
	if s.terminal == nil {
		conn, err := s.listener.Accept()
		if err != nil {
			s.t.Fatal(err)
		}
		s.t.Cleanup(func() { _ = conn.Close() })
		s.terminal = conn
	}
	if err := s.terminal.SetReadDeadline(time.Now().Add(testTimeout)); err != nil {
		s.t.Fatal(err)
	}
	got := make([]byte, len(want))
	if _, err := io.ReadFull(s.terminal, got); err != nil {
		s.t.Fatalf("read the terminal: %v, want %q", err, want)
	}
	if !bytes.Equal(got, want) {
		s.t.Fatalf("the terminal got %q, want %q", got, want)
	}
}

// wantDone checks that Serve has returned without an error.
func (s *testServer) wantDone() {
	s.t.Helper()
	if err := receive(s.t, s.served, "end of Serve"); err != nil {
		s.t.Fatalf("Serve = %v, want nil", err)
	}
}
