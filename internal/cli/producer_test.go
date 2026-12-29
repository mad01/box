package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mad01/box/internal/rexplugin"
)

// These tests start real programs, so they wait on the real clock.

// producerWait bounds every wait for a producer.
const producerWait = 10 * time.Second

func waitUntil(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(producerWait); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// producerBlock returns a block that is 200 cells wide and whose producer is
// the shell script.
func producerBlock(t *testing.T, flavor, script string) *cardBlock {
	t.Helper()
	options, err := json.Marshal(map[string]any{"command": []string{"/bin/sh", "-c", script}})
	if err != nil {
		t.Fatal(err)
	}
	b := newBlockWith(t, flavor, options, nil)
	b.view.Update(tea.WindowSizeMsg{Width: 200, Height: 24})
	return b
}

// waitForScreen waits until b shows every one of texts.
func waitForScreen(t *testing.T, b *cardBlock, texts ...string) {
	t.Helper()
	for _, text := range texts {
		waitUntil(t, strconv.Quote(text)+" on screen", func() bool {
			return strings.Contains(ansi.Strip(b.view.View().Content), text)
		})
	}
}

func TestBlockShowsWhatItsProducerPrints(t *testing.T) {
	const script = `
		echo '{"type":"card","id":"a","lines":["from the producer"]}'
		echo 'not json'
		sleep 60`
	for _, flavor := range []string{"list", "feed"} {
		t.Run(flavor, func(t *testing.T) {
			b := producerBlock(t, flavor, script)
			waitForScreen(t, b, "from the producer", "1/1", "1 error", "line 2: protocol: bad JSON")
			apply(t, b, `[{"type":"card","id":"b","lines":["from apply"]}]`)
			waitForScreen(t, b, "from the producer", "from apply", "2/2")
		})
	}
}

func TestBlockShowsHowItsProducerEnded(t *testing.T) {
	const card = `echo '{"type":"card","id":"a","lines":["still here"]}'; `
	for _, tc := range []struct {
		name, script string
		want         []string
		endShows     bool // whether the footer has the notice of the end
	}{
		{
			"with an error",
			card + `echo "it broke" >&2; exit 3`,
			[]string{"still here", "input ended", "1 error", "input: exit status 3: it broke"},
			true,
		},
		// An empty body tells a clean end from a producer that still runs.
		{"cleanly with no card", `echo noise >&2`, []string{"no cards"}, false},
	} {
		for _, flavor := range []string{"list", "feed"} {
			t.Run(tc.name+" in a "+flavor, func(t *testing.T) {
				b := producerBlock(t, flavor, tc.script)
				waitForScreen(t, b, tc.want...)
				screen := ansi.Strip(b.view.View().Content)
				if strings.Contains(screen, "noise") {
					t.Errorf("the block shows %q, want no stderr after a clean end", screen)
				}
				if got := strings.Contains(screen, "input ended"); got != tc.endShows {
					t.Errorf(
						"the block shows %q, notice of the end = %v, want %v",
						screen,
						got,
						tc.endShows,
					)
				}
			})
		}
	}
}

// TestListBlockRunsActionsWithItsEnvAndCwd has a card start a script that
// writes the folder it runs in and a variable to a file.
func TestListBlockRunsActionsWithItsEnvAndCwd(t *testing.T) {
	const script = `printf '%s\n' "$(pwd -P) $WORD" >"$1"`
	for _, tc := range []struct {
		name    string
		options map[string]any
	}{
		{"with a producer", map[string]any{"command": []string{"sleep", "60"}}},
		{"with cards from apply alone", map[string]any{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			tc.options["env"], tc.options["cwd"] = map[string]string{"WORD": "from env"}, dir
			options, err := json.Marshal(tc.options)
			if err != nil {
				t.Fatal(err)
			}
			b := newBlockWith(t, "list", options, nil)

			out := filepath.Join(dir, "out")
			run, err := json.Marshal([]string{"sh", "-c", script, "sh", out})
			if err != nil {
				t.Fatal(err)
			}
			apply(t, b, `[{"type":"card","id":"a","lines":["a"],"actions":{"enter":{"run":`+
				string(run)+`}}}]`)
			b.view.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			waitForFile(t, out, dir+" from env")
		})
	}
}

// runningPlugin is a plugin a test sends the messages of a server to.
type runningPlugin struct {
	in    io.WriteCloser
	ended chan error // gets what the plugin returned
}

func startPlugin(t *testing.T) *runningPlugin {
	t.Helper()
	cfg, err := pluginConfig(t.Output())
	if err != nil {
		t.Fatal(err)
	}
	in, w := io.Pipe()
	p := &runningPlugin{in: w, ended: make(chan error, 1)}
	go func() { p.ended <- rexplugin.Serve(t.Context(), in, io.Discard, cfg) }()
	t.Cleanup(func() { _ = w.Close() })
	return p
}

// startPluginCommand starts the plugin as Rex does: runPlugin on two pipes.
func startPluginCommand(t *testing.T) *runningPlugin {
	t.Helper()
	in, toPlugin, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	fromPlugin, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, f := range []*os.File{in, toPlugin, fromPlugin, out} {
			_ = f.Close()
		}
	})
	// runPlugin closes the descriptors it gets, so it gets copies.
	readFD, readErr := syscall.Dup(int(in.Fd()))
	writeFD, writeErr := syscall.Dup(int(out.Fd()))
	if err := errors.Join(readErr, writeErr); err != nil {
		t.Fatal(err)
	}
	p := &runningPlugin{in: toPlugin, ended: make(chan error, 1)}
	go func() { p.ended <- runPlugin(fmt.Sprintf("%d,%d", readFD, writeFD), t.Output()) }()
	return p
}

func (p *runningPlugin) send(t *testing.T, message string) {
	t.Helper()
	if _, err := io.WriteString(p.in, message+"\n"); err != nil {
		t.Fatalf("send %s: %v", message, err)
	}
}

// ignoreTerm is a script line after which nothing the script starts ends on
// SIGTERM, nor the script itself.
const ignoreTerm = `trap '' TERM; `

// makeBlock sends a message of the kind that makes a block with a producer,
// and returns the process group of the producer once it runs. The producer's
// script starts with setup.
func (p *runningPlugin) makeBlock(t *testing.T, kind, id string, setup ...string) int {
	t.Helper()
	file := filepath.Join(t.TempDir(), "group")
	script := strings.Join(setup, "") + `echo $$ >"$FILE"; sleep 60 | cat`
	options, err := json.Marshal(map[string]any{
		"command": []string{"sh", "-c", script},
		"env":     map[string]string{"FILE": file},
	})
	if err != nil {
		t.Fatal(err)
	}
	p.send(t, `{"type":"`+kind+`","id":1,"block_id":"`+id+`","flavor":"feed","options":`+
		string(options)+`}`)
	return waitForGroupFile(t, file)
}

// waitForGroupFile waits until a script has written its process group, a line
// of its own, to file and returns it.
func waitForGroupFile(t *testing.T, file string) (group int) {
	t.Helper()
	waitUntil(t, "a process group in "+file, func() bool {
		text, _ := os.ReadFile(file) // not there yet reads as no line
		line, whole := strings.CutSuffix(string(text), "\n")
		var err error
		group, err = strconv.Atoi(line)
		return whole && err == nil
	})
	return group
}

func groupRuns(group int) bool { return syscall.Kill(-group, 0) == nil }

// waitGroupEnds waits less long than the scripts of these tests run, so a
// process that was left running fails the test.
func waitGroupEnds(t *testing.T, group int) {
	t.Helper()
	waitUntil(t, "the end of the process group", func() bool { return !groupRuns(group) })
}

// wantEndedWithPlugin checks that the producer that leads group was stopped
// before the plugin was done, not after: a real plugin is gone by then. Call
// it as soon as the plugin has returned.
func wantEndedWithPlugin(t *testing.T, group int) {
	t.Helper()
	if syscall.Kill(group, 0) == nil {
		t.Error("the plugin is done, and its producer still runs")
	}
	waitGroupEnds(t, group) // the rest of the group
}

func TestProducerLivesAsLongAsItsBlock(t *testing.T) {
	p := startPlugin(t)
	created := p.makeBlock(t, "block.create", "created")
	restored := p.makeBlock(t, "block.restore", "restored")
	other := p.makeBlock(t, "block.create", "other")

	for _, block := range []struct {
		id    string
		group int
	}{{"created", created}, {"restored", restored}} {
		p.send(t, `{"type":"block.close","id":2,"block_id":"`+block.id+`"}`)
		waitUntil(t, "the end of the producer of "+block.id, func() bool {
			return !groupRuns(block.group)
		})
	}
	if !groupRuns(other) {
		t.Error("the producer of the block that is still open is gone")
	}

	p.send(t, `{"type":"shutdown","grace_ms":1000}`)
	if err := <-p.ended; err != nil {
		t.Errorf("Serve = %v after a shutdown, want nil", err)
	}
	if groupRuns(other) {
		t.Error("the plugin is done, and a producer still runs")
	}
}

func TestProducerEndsWhenAShutdownFollowsTheClose(t *testing.T) {
	p := startPlugin(t)
	group := p.makeBlock(t, "block.create", "a", ignoreTerm)
	p.send(t, `{"type":"block.close","id":2,"block_id":"a"}`)
	p.send(t, `{"type":"shutdown","grace_ms":1000}`)
	if err := <-p.ended; err != nil {
		t.Errorf("Serve = %v after a shutdown, want nil", err)
	}
	wantEndedWithPlugin(t, group)
}

// TestProducerEndsOnASignal sends each signal to the test itself, which it
// would end if the plugin did not take it.
func TestProducerEndsOnASignal(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP} {
		t.Run(sig.String(), func(t *testing.T) {
			p := startPluginCommand(t)
			group := p.makeBlock(t, "block.create", "a", ignoreTerm)
			if err := syscall.Kill(os.Getpid(), sig); err != nil {
				t.Fatal(err)
			}
			if err := <-p.ended; err == nil || !strings.Contains(err.Error(), sig.String()) {
				t.Errorf("the plugin ended with %v, want an error that names %q", err, sig)
			}
			wantEndedWithPlugin(t, group)
		})
	}
}

func TestProducerEndsWithTheServer(t *testing.T) {
	p := startPlugin(t)
	group := p.makeBlock(t, "block.create", "a")
	_ = p.in.Close()
	if err := <-p.ended; err != nil {
		t.Errorf("Serve = %v after the server went away, want nil", err)
	}
	if groupRuns(group) {
		t.Error("the plugin is done, and its producer still runs")
	}
}
