package source

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// testScreen is a Screen that keeps what a popup draws.
type testScreen struct {
	keys    *os.File // the end a test types into
	columns atomic.Int64
	resized chan struct{}

	mu   sync.Mutex
	text bytes.Buffer
}

func (s *testScreen) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text.Write(p)
}

func (s *testScreen) drawn() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text.String()
}

func (s *testScreen) waitFor(t *testing.T, text string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !strings.Contains(s.drawn(), text); {
		if time.Now().After(deadline) {
			t.Fatalf("the popup drew %q, want %q in it", s.drawn(), text)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (s *testScreen) press(t *testing.T, keys string) {
	t.Helper()
	if _, err := io.WriteString(s.keys, keys); err != nil {
		t.Fatal(err)
	}
}

// startPopup runs a shell script as a popup of 70 by 20 cells until ctx is
// done. The channel gets what RunPopup returned.
func startPopup(ctx context.Context, t *testing.T, script string) (
	s *testScreen, read *os.File, ended chan error,
) {
	t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = read.Close(), write.Close() })
	s = &testScreen{keys: write, resized: make(chan struct{}, 1)}
	s.columns.Store(70)
	ended = make(chan error, 1)
	req := Request{Argv: []string{"/bin/sh", "-c", script}, Env: []string{"WORD=from env"}}
	go func() {
		ended <- RunPopup(ctx, req, Screen{
			Keys:    read,
			Output:  s,
			Size:    func() (int, int) { return int(s.columns.Load()), 20 },
			Resized: s.resized,
		})
	}()
	return s, read, ended
}

func waitForPopup(t *testing.T, ended <-chan error) error {
	t.Helper()
	select {
	case err := <-ended:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("the popup did not end")
		return nil
	}
}

func TestPopupHasATerminalOfItsOwn(t *testing.T) {
	s, read, ended := startPopup(t.Context(), t, `
		test -t 0 && test -t 1 && test -t 2 && : </dev/tty && echo "a tty, $WORD"
		stty size
		read line; echo "got $line"
		trap 'stty size; exit 3' WINCH; echo ready
		while :; do sleep 0.05; done`)
	s.waitFor(t, "a tty, from env\r\n20 70\r\n")
	s.press(t, "typed\r")
	s.waitFor(t, "got typed\r\n")
	s.waitFor(t, "ready")
	s.columns.Store(90)
	s.resized <- struct{}{}
	s.waitFor(t, "20 90\r\n")

	var exit *exec.ExitError
	if err := waitForPopup(t, ended); !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Errorf("the popup ended with %v, want exit status 3", err)
	}
	// What is typed next is for whoever has the terminal next.
	s.press(t, "k")
	key := make([]byte, 8)
	if n, err := read.Read(key); err != nil || string(key[:n]) != "k" {
		t.Errorf("after the popup the keys are %q and %v, want k", key[:n], err)
	}
}

func TestPopupDrawsAllThatItsCommandWrote(t *testing.T) {
	const lines = 5000
	s, _, ended := startPopup(t.Context(), t,
		`i=0; while [ $((i += 1)) -le `+strconv.Itoa(lines)+` ]; do echo "line $i"; done`)
	if err := waitForPopup(t, ended); err != nil {
		t.Errorf("the popup ended with %v, want no error", err)
	}
	drawn := s.drawn()
	if got := strings.Count(drawn, "\r\n"); got != lines ||
		!strings.HasSuffix(drawn, "line 5000\r\n") {
		t.Errorf("the popup drew %d lines, want all %d", got, lines)
	}
}

func TestPopupEndsWithItsTerminal(t *testing.T) {
	for _, tc := range []struct{ name, script string }{
		{"it ends on SIGHUP", `trap 'echo hung up; exit' HUP; `},
		{"it ignores SIGHUP and SIGTERM", `trap '' HUP TERM; `},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			s, _, ended := startPopup(ctx, t, tc.script+
				`echo "group $$ "; while :; do sleep 0.05; done`)
			s.waitFor(t, "group ")
			s.waitFor(t, " \r\n")
			_, rest, _ := strings.Cut(s.drawn(), "group ")
			group, err := strconv.Atoi(strings.TrimSpace(rest))
			if err != nil {
				t.Fatal(err)
			}
			began := time.Now()
			cancel()
			if err := waitForPopup(t, ended); err == nil {
				t.Error("the popup ended with no error, want one")
			}
			if took := time.Since(began); took > 2*blockGrace {
				t.Errorf("the popup took %v to end, want at most %v", took, 2*blockGrace)
			}
			waitGroupGone(t, group)
		})
	}
}

// TestPopupDoesNotWaitForWhatItLeft pins that a program put in the background
// does not hold the popup open.
func TestPopupDoesNotWaitForWhatItLeft(t *testing.T) {
	_, _, ended := startPopup(t.Context(), t, `(trap '' HUP TERM; exec sleep 5) & echo done`)
	began := time.Now()
	if err := waitForPopup(t, ended); err != nil {
		t.Errorf("the popup ended with %v, want no error", err)
	}
	if took := time.Since(began); took > 3*time.Second {
		t.Errorf("the popup took %v to end, want it not to wait for the sleep", took)
	}
}

func TestPopupReportsACommandItCannotStart(t *testing.T) {
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = read.Close(), write.Close() })
	screen := Screen{Keys: read, Output: io.Discard, Size: func() (int, int) { return 80, 24 }}
	err = RunPopup(t.Context(), Request{Argv: []string{"no-such-program-xyz"}}, screen)
	if !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("RunPopup = %v, want exec.ErrNotFound", err)
	}
}
