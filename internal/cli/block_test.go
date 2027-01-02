package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/mad01/box/internal/host"
	"github.com/mad01/box/internal/listview"
	"github.com/mad01/box/internal/rexplugin"
)

// newTestBlock returns a list block with no options whose cards emit nothing.
func newTestBlock(t *testing.T) *cardBlock { return newBlockWith(t, "list", nil, nil) }

// newBlockWith returns a block, and closes it when the test ends.
func newBlockWith(
	t *testing.T,
	flavor string,
	options json.RawMessage,
	events blockEvents,
) *cardBlock {
	t.Helper()
	b, err := newCardBlock(flavor, options, events)
	if err != nil {
		t.Fatalf("new %s block with options %s: %v", flavor, options, err)
	}
	t.Cleanup(func() { _ = b.Close() })
	return b
}

// sentEvents keeps the events of a block, each as its name and payload.
type sentEvents struct {
	events []string
	err    error // what Emit returns
}

func (s *sentEvents) Emit(name string, payload any) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	s.events = append(s.events, name+" "+string(encoded))
	return s.err
}

// openedBlock is a block with an open terminal, inside a synctest bubble.
type openedBlock struct {
	*cardBlock
	keys    *io.PipeWriter
	resized chan rexplugin.Size
	ended   chan error // gets what RunTerminal returned
	cancel  context.CancelFunc
	output  *output
}

// openTerminal opens a terminal of 80 by 24 cells on b, and closes it when
// the test ends.
func openTerminal(t *testing.T, b *cardBlock) *openedBlock {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	input, keys := io.Pipe()
	o := &openedBlock{
		cardBlock: b,
		keys:      keys,
		resized:   make(chan rexplugin.Size, 1),
		ended:     make(chan error, 1),
		cancel:    cancel,
		output:    &output{},
	}
	go func() {
		o.ended <- b.RunTerminal(ctx, rexplugin.Terminal{
			Size:    rexplugin.Size{Columns: 80, Rows: 24},
			Env:     []string{"TERM=xterm-256color", "COLORTERM=truecolor"},
			Input:   input,
			Output:  o.output,
			Resized: o.resized,
		})
	}()
	t.Cleanup(func() {
		cancel()
		_ = keys.Close()
	})
	return o
}

// drawn returns what the block drew since the last call, once it is done
// drawing.
func (o *openedBlock) drawn() string {
	time.Sleep(time.Second) // the bubble's clock: many frames, no real wait
	synctest.Wait()
	return o.output.take()
}

func (o *openedBlock) press(t *testing.T, keys string) {
	t.Helper()
	if _, err := io.WriteString(o.keys, keys); err != nil {
		t.Fatalf("send keys %q: %v", keys, err)
	}
}

// close ends the terminal as the server does.
func (o *openedBlock) close(t *testing.T) {
	t.Helper()
	o.cancel()
	if err := <-o.ended; !errors.Is(err, context.Canceled) {
		t.Errorf("RunTerminal = %v after its context ended, want context.Canceled", err)
	}
}

// output keeps what a block writes.
type output struct {
	mu   sync.Mutex
	text strings.Builder
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.text.Write(p)
}

func (o *output) take() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	defer o.text.Reset()
	return o.text.String()
}

// apply calls the block's apply method with messages, a JSON array.
func apply(t *testing.T, b *cardBlock, messages string) host.ApplyResult {
	t.Helper()
	got, err := b.Call(t.Context(), applyMethod, json.RawMessage(`{"messages":`+messages+`}`))
	if err != nil {
		t.Fatalf("apply %s: %v", messages, err)
	}
	result, ok := got.(host.ApplyResult)
	if !ok {
		t.Fatalf("apply returned a %T, want a host.ApplyResult", got)
	}
	return result
}

const twoCards = `[
	{"type":"header","text":"NEEDS REVIEW"},
	{"type":"card","id":"a","lines":["first card"],"tone":"red"},
	{"type":"card","id":"b","lines":["second card"]}
]`

func wantDrawn(t *testing.T, when, screen string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !strings.Contains(ansi.Strip(screen), text) {
			t.Errorf("%s the block drew %q, want %q in it", when, screen, text)
		}
	}
}

func TestListBlockShowsCardsFromBeforeItsTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		block := newTestBlock(t)
		apply(t, block, twoCards)
		screen := openTerminal(t, block).drawn()
		wantDrawn(t, "at the start", screen, "NEEDS REVIEW", "first card", "second card", "2/2")
		if !strings.Contains(screen, "\x1b[31;1mfirst card") {
			t.Errorf("drew %q, want the first card in red and bold", screen)
		}
	})
}

func TestListBlockShowsMessagesWithoutAKey(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openTerminal(t, newTestBlock(t))
		wantDrawn(t, "at the start", o.drawn(), "waiting for cards")
		apply(t, o.cardBlock, twoCards)
		wantDrawn(t, "after apply", o.drawn(), "NEEDS REVIEW", "first card", "second card")
		apply(t, o.cardBlock, `[{"type":"remove","id":"b"}]`)
		wantDrawn(t, "after a remove", o.drawn(), "1/1")
	})
}

func TestListBlockTakesKeys(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openTerminal(t, newTestBlock(t))
		apply(t, o.cardBlock, twoCards)
		o.drawn()
		o.press(t, "\x1b[B") // down
		o.drawn()
		if id, _ := o.view.Model().(*listview.Model).CursorID(); id != "b" {
			t.Errorf("after down the cursor is on card %q, want b", id)
		}
		o.press(t, "first")
		wantDrawn(t, "after typing a filter", o.drawn(), "first", "1/2")
	})
}

// TestListBlockFollowsItsSize resizes at once, when the size the terminal
// opened with may still be on its way to the view.
func TestListBlockFollowsItsSize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		block := newTestBlock(t)
		apply(t, block, `[{"type":"card","id":"a","lines":["`+strings.Repeat("x", 100)+`"]}]`)
		o := openTerminal(t, block)
		for _, size := range []rexplugin.Size{{Columns: 40, Rows: 10}, {Columns: 60, Rows: 12}} {
			o.resized <- size
			o.drawn()
			rows := strings.Split(o.view.View().Content, "\n")
			width := ansi.StringWidth(slices.MaxFunc(rows, func(a, b string) int {
				return ansi.StringWidth(a) - ansi.StringWidth(b)
			}))
			if width != size.Columns || len(rows) != size.Rows {
				t.Errorf("resized to %dx%d, the list is %dx%d",
					size.Columns, size.Rows, width, len(rows))
			}
		}
	})
}

// TestListBlockReturnsTheCarriage checks that the cursor goes back to the
// first column on a new line: the terminal of a block is no tty, which would
// see to that.
func TestListBlockReturnsTheCarriage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		block := newTestBlock(t)
		apply(t, block, twoCards)
		screen := openTerminal(t, block).drawn()
		if !strings.Contains(screen, "\n") {
			t.Fatalf("drew %q, want a newline in it", screen)
		}
		if strings.Contains(strings.ReplaceAll(screen, "\r\n", ""), "\n") {
			t.Errorf("drew %q, want each newline after a carriage return", screen)
		}
	})
}

func TestListBlockEndsWithItsTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openTerminal(t, newTestBlock(t))
		o.drawn()
		o.close(t)
	})
}

func TestListBlockClosesOnCtrlC(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openTerminal(t, newTestBlock(t))
		o.drawn()
		o.press(t, "\x03")
		if err := <-o.ended; err != nil {
			t.Errorf("RunTerminal = %v after ctrl+c, want nil", err)
		}
	})
}

func TestListBlockKeepsItsListForTheNextTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openTerminal(t, newTestBlock(t))
		apply(t, o.cardBlock, twoCards)
		o.press(t, "first")
		o.drawn()
		o.close(t)
		screen := openTerminal(t, o.cardBlock).drawn()
		wantDrawn(t, "in a second terminal", screen, "> first", "first card", "1/2")
	})
}

func TestListBlockShowsKeysInEveryTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		block := newTestBlock(t)
		apply(t, block, twoCards)
		first, second := openTerminal(t, block), openTerminal(t, block)
		first.drawn()
		second.drawn()
		first.press(t, "first")
		wantDrawn(t, "after typing in the other terminal", second.drawn(), "1/2")
		first.press(t, "\x1b[200~nothing\x1b[201~") // a paste
		wantDrawn(t, "after a paste in the other terminal", second.drawn(), "nothing", "0/2")
	})
}

func TestListBlockTakesOptions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		block := newBlockWith(
			t,
			"list",
			json.RawMessage(`{"card_style":"line","newest":"top"}`),
			nil,
		)
		apply(t, block, twoCards)
		screen := ansi.Strip(openTerminal(t, block).drawn())
		wantDrawn(t, "with a line under each card", screen, "────")
		if strings.Index(screen, "second card") > strings.Index(screen, "first card") {
			t.Errorf("with the newest on top the block drew %q, want the second card first", screen)
		}
	})
}

func TestListBlockClosesOnEsc(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openTerminal(t, newBlockWith(t, "list", json.RawMessage(`{"esc_quits":true}`), nil))
		o.press(t, "word")
		o.drawn()
		o.press(t, "\x1b") // clears the filter
		o.drawn()
		select {
		case err := <-o.ended:
			t.Fatalf("RunTerminal = %v after esc cleared the filter, want it to go on", err)
		default:
		}
		o.press(t, "\x1b")
		if err := <-o.ended; err != nil {
			t.Errorf("RunTerminal = %v after esc with nothing to clear, want nil", err)
		}
	})
}

func TestListBlockStaysOnEscByDefault(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openTerminal(t, newTestBlock(t))
		o.press(t, "\x1b")
		o.drawn()
		o.close(t) // fails when the terminal has already ended
	})
}

const triageCards = `[
	{"type":"card","id":"a","lines":["first"],
		"actions":{"enter":{"emit":"triage"},"x":{"emit":"ignore"}}},
	{"type":"card","id":"b","lines":["second"],
		"actions":{"enter":{"emit":"triage"},"x":{"emit":"ignore"}}}
]`

func TestListBlockEmitsEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sent := &sentEvents{}
		o := openTerminal(t, newBlockWith(t, "list", nil, sent))
		apply(t, o.cardBlock, triageCards)
		o.press(t, "\r")
		wantDrawn(t, "after enter", o.drawn(), "emitted 1")
		// Marks the second card first: the events follow the screen.
		for _, key := range []string{"\x1b[B", " ", "\x1b[A", " ", "x"} {
			o.press(t, key)
			o.drawn()
		}
		want := []string{
			`action {"action":"triage","id":"a"}`,
			`action {"action":"ignore","id":"a"}`,
			`action {"action":"ignore","id":"b"}`,
		}
		if !slices.Equal(sent.events, want) {
			t.Errorf("sent %q, want %q", sent.events, want)
		}
	})
}

func TestListBlockShowsAFailedEmit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openTerminal(
			t,
			newBlockWith(t, "list", nil, &sentEvents{err: errors.New("server is gone")}),
		)
		apply(t, o.cardBlock, triageCards)
		o.press(t, "\r")
		wantDrawn(t, "after enter", o.drawn(), "1 failed: server is gone")
	})
}

func TestApplyReportsEachBadMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		block := newTestBlock(t)
		apply(t, block, `[{"type":"clear"}]`)
		got := apply(t, block, `[
			{"type":"card","id":"a","lines":["kept"]},
			{"type":"nope"},
			{"type":"card","lines":["no id"]},
			{"type":"card","id":"b","lines":[]},
			{"type":"remove","id":"gone"}
		]`)
		want := host.ApplyResult{Applied: 2, Errors: []host.ApplyError{
			{Index: 1, Error: `protocol: unknown message type "nope"`},
			{Index: 2, Error: "liststore: card id is required"},
			{Index: 3, Error: "protocol: invalid message: card: lines: got 0, want 1 to 3"},
		}}
		if got.Applied != want.Applied || !slices.Equal(got.Errors, want.Errors) {
			t.Errorf("apply = %+v, want %+v", got, want)
		}
		// The footer counts on from the clear before.
		wantDrawn(t, "after bad messages", openTerminal(t, block).drawn(),
			"kept", "3 errors", "line 5: ")
	})
}

func TestApplyWithoutErrorsHasAnEmptyList(t *testing.T) {
	encoded, err := json.Marshal(apply(t, newTestBlock(t), `[]`))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"applied":0,"errors":[]}`; string(encoded) != want {
		t.Errorf("apply = %s, want %s", encoded, want)
	}
}

func TestListBlockRefusesABadCall(t *testing.T) {
	cases := []struct{ name, method, args, want string }{
		{"unknown method", "push", `{}`, "no method push"},
		{"no messages", applyMethod, `{}`, "apply: messages is required"},
		{
			"messages of the wrong type",
			applyMethod,
			`{"messages":"x"}`,
			"apply: read the arguments",
		},
		{"no arguments", applyMethod, ``, "apply: read the arguments"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newTestBlock(t).Call(t.Context(), tc.method, json.RawMessage(tc.args))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Call error = %v, want %q in it", err, tc.want)
			}
		})
	}
}

const datedCards = `[
	{"type":"card","id":"old","lines":["old entry"],"at":"2026-12-21T11:00:00Z"},
	{"type":"card","id":"new","lines":["new entry"],"at":"2026-12-22T11:00:00Z"}
]`

func TestFeedBlockTakesOptions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		block := newBlockWith(t, "feed",
			json.RawMessage(`{"max":2,"newest":"top","clock":"date-time"}`), nil)
		apply(t, block, `[{"type":"card","id":"dropped","lines":["over the limit"]}]`)
		apply(t, block, datedCards)
		screen := ansi.Strip(openTerminal(t, block).drawn())
		wantDrawn(t, "at the start", screen, "Dec 21", "Dec 22", "2/2", "following")
		if strings.Contains(screen, "over the limit") {
			t.Errorf("drew %q, want the newest 2 entries alone", screen)
		}
		if strings.Index(screen, "new entry") > strings.Index(screen, "old entry") {
			t.Errorf("drew %q, want the newest entry on top", screen)
		}
	})
}

// TestFeedBlockReplacesARepeatedCard checks what a producer counts on that
// sends its last events again when it starts again.
func TestFeedBlockReplacesARepeatedCard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		block := newBlockWith(t, "feed", nil, nil)
		apply(t, block, datedCards)
		got := apply(t, block, `[{"type":"card","id":"old","lines":["old, changed"]}]`)
		if got.Applied != 1 || len(got.Errors) != 0 {
			t.Errorf("apply of a repeated card = %+v, want it applied", got)
		}
		screen := ansi.Strip(openTerminal(t, block).drawn())
		wantDrawn(t, "after a repeated card", screen, "old, changed", "new entry", "2/2")
		if strings.Index(screen, "old, changed") > strings.Index(screen, "new entry") {
			t.Errorf("drew %q, want the repeated card in its old place", screen)
		}
	})
}

func TestFeedBlockReportsEachBadMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		block := newBlockWith(t, "feed", nil, nil)
		got := apply(t, block, `[{"type":"card","lines":["no id is fine"]},{"type":"nope"}]`)
		want := []host.ApplyError{{Index: 1, Error: `protocol: unknown message type "nope"`}}
		if got.Applied != 1 || !slices.Equal(got.Errors, want) {
			t.Errorf("apply = %+v, want 1 applied and the errors %+v", got, want)
		}
		wantDrawn(t, "after a bad message", openTerminal(t, block).drawn(),
			"no id is fine", "1 error", "line 2: ")
	})
}
