package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mad01/box/internal/source"
)

const (
	cursorOptions = `{"cursor_events":true}`
	threeCards    = `[{"type":"snapshot","cards":[
		{"id":"a","lines":["first"]},{"id":"b","lines":["second"]},{"id":"c","lines":["third"]}]}]`

	keyDown      = "\x1b[B"
	keyUp        = "\x1b[A"
	keyBackspace = "\x7f"
)

// cursorBlock is a list block with an open terminal that keeps its events.
type cursorBlock struct {
	*openedBlock
	sent *sentEvents
}

func newCursorBlock(t *testing.T, options string) cursorBlock {
	t.Helper()
	sent := &sentEvents{}
	return cursorBlock{
		openedBlock: openTerminal(t, newBlockWith(t, "list", json.RawMessage(options), sent)),
		sent:        sent,
	}
}

// wantCursor lets the cursor rest and checks that the events since the last
// call put it on ids, in order.
func (b cursorBlock) wantCursor(t *testing.T, when string, ids ...string) {
	t.Helper()
	b.drawn()
	want := make([]string, 0, len(ids))
	for _, id := range ids {
		want = append(want, `cursor {"id":"`+id+`"}`)
	}
	if !slices.Equal(b.sent.events, want) {
		t.Errorf("%s: sent %q, want %q", when, b.sent.events, want)
	}
	b.sent.events = nil
}

func TestListBlockSendsItsCursor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newCursorBlock(t, cursorOptions)
		b.wantCursor(t, "before any message")
		apply(t, b.cardBlock, threeCards)
		b.wantCursor(t, "at the first cards", "a")
		b.press(t, keyDown)
		b.wantCursor(t, "after down", "b")
		b.press(t, " ")
		b.wantCursor(t, "after a mark")
		b.press(t, "third")
		b.wantCursor(t, "with a filter that hides the card", "c")
		b.press(t, "x")
		b.wantCursor(t, "with a filter that hides all", "")
		b.press(t, keyBackspace)
		b.wantCursor(t, "with a card shown again", "c")
	})
}

func TestListBlockSendsTheCursorAListChangeMoves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newCursorBlock(t, cursorOptions)
		apply(t, b.cardBlock, threeCards)
		b.wantCursor(t, "at the first cards", "a")
		apply(t, b.cardBlock, `[{"type":"card","id":"a","lines":["first, changed"]},
			{"type":"remove","id":"c"}]`)
		b.wantCursor(t, "after changes that leave the cursor on its card")
		apply(t, b.cardBlock, `[{"type":"remove","id":"a"}]`)
		b.wantCursor(t, "when its card is gone", "b")
		apply(t, b.cardBlock, `[{"type":"clear"}]`)
		b.wantCursor(t, "when every card is gone", "")
	})
}

func TestListBlockSaysThatItsFirstListIsEmpty(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newCursorBlock(t, cursorOptions)
		apply(t, b.cardBlock, `[{"type":"snapshot","cards":[]}]`)
		b.wantCursor(t, "with an empty list", "")
	})
}

func TestListBlockSendsNoCursorOnTheWay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newCursorBlock(t, cursorOptions)
		apply(t, b.cardBlock, threeCards)
		b.wantCursor(t, "at the first cards", "a")

		b.press(t, keyDown)
		time.Sleep(source.CursorRest - time.Millisecond)
		b.press(t, keyDown)
		b.wantCursor(t, "after two quick moves", "c")

		b.press(t, keyUp)
		time.Sleep(source.CursorRest - time.Millisecond)
		b.press(t, keyDown)
		b.wantCursor(t, "after a move there and back")
	})
}

func TestListBlockSendsNoCursorByDefault(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newCursorBlock(t, `{}`)
		apply(t, b.cardBlock, threeCards)
		b.press(t, keyDown)
		b.wantCursor(t, "with no options")
	})
}

func TestListBlockSendsNoCursorOnceClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newCursorBlock(t, cursorOptions)
		apply(t, b.cardBlock, threeCards)
		if err := b.Close(); err != nil {
			t.Fatal(err)
		}
		b.wantCursor(t, "after Close")
	})
}

func TestListBlockSendsTheCursorOfItsProducersCards(t *testing.T) {
	sent := make(chan string, 1)
	newBlockWith(t, "list", json.RawMessage(`{"cursor_events":true,"command":["/bin/echo",
		"{\"type\":\"card\",\"id\":\"a\",\"lines\":[\"first\"]}"]}`), eventChannel(sent))
	select {
	case got := <-sent:
		if want := `cursor {"id":"a"}`; got != want {
			t.Errorf("sent %s, want %s", got, want)
		}
	case <-time.After(producerWait):
		t.Error("no cursor event for the card of the producer")
	}
}

// eventChannel gets each event of a block, as sentEvents keeps it.
type eventChannel chan string

func (c eventChannel) Emit(name string, payload any) error {
	var text strings.Builder
	text.WriteString(name + " ")
	if err := json.NewEncoder(&text).Encode(payload); err != nil {
		return err
	}
	c <- strings.TrimSpace(text.String())
	return nil
}
