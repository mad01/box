package source

import (
	"context"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/input"
)

// startProducer starts a shell script as a producer and stops it when the
// test ends.
func startProducer(t *testing.T, script string, env ...string) (*Producer, *recorder) {
	t.Helper()
	rec := newRecorder()
	p := StartProducer(Request{Argv: []string{"/bin/sh", "-c", script}, Env: env}, rec.send)
	t.Cleanup(p.Stop)
	return p, rec
}

// printGroup is a script line that prints a card whose id is the shell's pid,
// which is its process group.
const printGroup = `echo "{\"type\":\"card\",\"id\":\"$$\",\"lines\":[\"x\"]}"; `

// waitForGroup waits for the card of printGroup and returns the group.
func waitForGroup(t *testing.T, rec *recorder) int {
	t.Helper()
	msgs := rec.waitFor(t, "the first card", func(msgs []tea.Msg) bool {
		return len(cardIDs(msgs)) > 0
	})
	group, err := strconv.Atoi(cardIDs(msgs)[0])
	if err != nil {
		t.Fatal(err)
	}
	return group
}

// waitForEnd waits for the EndMsg of a producer and returns its error.
func waitForEnd(t *testing.T, rec *recorder) error {
	t.Helper()
	msgs := rec.waitFor(t, "the end", func(msgs []tea.Msg) bool {
		return slices.ContainsFunc(msgs, isEnd)
	})
	return msgs[slices.IndexFunc(msgs, isEnd)].(input.EndMsg).Err
}

func isEnd(msg tea.Msg) bool {
	_, ok := msg.(input.EndMsg)
	return ok
}

// stubborn is a script line that leaves a process running that ignores
// SIGTERM and holds none of the script's output.
const stubborn = `(trap '' TERM; exec sleep 60) >/dev/null 2>&1 & `

func TestProducerStopEndsTheWholeGroup(t *testing.T) {
	for _, tc := range []struct{ name, script string }{
		{"a pipeline", printGroup + `sleep 60 | cat`},
		{"a process that ignores SIGTERM", stubborn + printGroup + `sleep 60`},
		{"a script that ends its own group", `trap 'kill 0' EXIT; ` + printGroup + `sleep 60`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, rec := startProducer(t, tc.script)
			group := waitForGroup(t, rec)
			began := time.Now()
			p.Stop()
			if took := time.Since(began); took > 2*blockGrace {
				t.Errorf("Stop took %v, want at most %v", took, 2*blockGrace)
			}
			waitGroupGone(t, group)
			if slices.ContainsFunc(rec.snapshot(), isEnd) {
				t.Error("the stop sent an EndMsg, want none")
			}
		})
	}
}

func TestProducerEndStopsWhatItLeft(t *testing.T) {
	_, rec := startProducer(t, stubborn+printGroup)
	group := waitForGroup(t, rec)
	if err := waitForEnd(t, rec); err != nil {
		t.Errorf("the producer ended with %v, want no error", err)
	}
	waitGroupGone(t, group)
}

// TestProducerEndsOnAPanic would end the test itself with a panic that got
// past the producer.
func TestProducerEndsOnAPanic(t *testing.T) {
	log.SetOutput(t.Output())
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	rec := newRecorder()
	send := func(msg tea.Msg) {
		rec.send(msg)
		panic("bad card")
	}
	p := StartProducer(Request{Argv: []string{"/bin/sh", "-c", printGroup + `sleep 60`}}, send)
	t.Cleanup(p.Stop)

	if err := waitForEnd(t, rec); err == nil || err.Error() != "panic: bad card" {
		t.Errorf("the producer ended with %v, want the panic", err)
	}
	waitGroupGone(t, waitForGroup(t, rec))
}

func TestStoppedGroupIsSignaledOnce(t *testing.T) {
	for _, tc := range []struct {
		name string
		argv []string
		want []syscall.Signal
	}{
		// No shell here: one can lose a SIGTERM that comes as it starts a program.
		// Nor a program that floods its output: reading what is left in the pipe
		// can then outlast the grace.
		{"it ends on SIGTERM", []string{"cat"}, []syscall.Signal{syscall.SIGTERM}},
		{
			"it ignores SIGTERM",
			[]string{"/bin/sh", "-c", `trap '' TERM; ` + printGroup + `sleep 60`},
			[]syscall.Signal{syscall.SIGTERM, syscall.SIGKILL},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdin, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close() // open until the end, so cat waits for more
			if _, err := w.WriteString("a line\n"); err != nil {
				t.Fatal(err)
			}
			var sent []syscall.Signal
			c := command{
				argv: tc.argv, stdin: stdin, grace: blockGrace, stopRest: true,
				kill: func(pid int, sig syscall.Signal) error {
					if sig != 0 {
						sent = append(sent, sig)
					}
					return syscall.Kill(pid, sig)
				},
			}
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			_ = c.produce(ctx, func(tea.Msg) { stop() })
			if !slices.Equal(sent, tc.want) {
				t.Errorf("a stop sent %v, want %v", sent, tc.want)
			}
		})
	}
}

// TestProducerKillsItsOwnGroupAlone would end the test itself if the
// producer's kill 0 reached it.
func TestProducerKillsItsOwnGroupAlone(t *testing.T) {
	_, other := startProducer(t, printGroup+`sleep 60`)
	otherGroup := waitForGroup(t, other)
	_, rec := startProducer(t, printGroup+`kill 0`)
	if err := waitForEnd(t, rec); err == nil || !strings.Contains(err.Error(), "terminated") {
		t.Errorf("the producer ended with %v, want a SIGTERM", err)
	}
	if err := syscall.Kill(-otherGroup, 0); err != nil {
		t.Errorf("the other producer is gone too: %v", err)
	}
}

func TestProducerFindsItsProgramOnThePathOfItsEnv(t *testing.T) {
	dir := t.TempDir()
	program := "#!/bin/sh\necho '" + cardLine("found") + "'\n"
	if err := os.WriteFile(filepath.Join(dir, "cards-test-producer"), []byte(program), 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(path string) (*recorder, error) {
		rec := newRecorder()
		p := StartProducer(
			Request{Argv: []string{"cards-test-producer"}, Env: []string{"PATH=" + path}},
			rec.send,
		)
		t.Cleanup(p.Stop)
		return rec, waitForEnd(t, rec)
	}
	rec, err := run("/nowhere:" + dir)
	if ids := cardIDs(rec.snapshot()); err != nil || !slices.Equal(ids, []string{"found"}) {
		t.Errorf("got the cards %v and %v, want [found] and no error", ids, err)
	}
	if _, err := run("/nowhere"); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("off the PATH the producer ended with %v, want exec.ErrNotFound", err)
	}
}

func TestProducerNamesAMissingFolder(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone")
	rec := newRecorder()
	p := StartProducer(Request{Argv: []string{"/bin/cat"}, Dir: missing}, rec.send)
	t.Cleanup(p.Stop)
	if err := waitForEnd(t, rec); !errors.Is(err, os.ErrNotExist) ||
		!strings.Contains(err.Error(), missing) {
		t.Errorf("the producer ended with %v, want an error that names %s", err, missing)
	}
}
