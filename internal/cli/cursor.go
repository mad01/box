package cli

import (
	"log"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/listview"
	"github.com/mad01/box/internal/source"
)

// cursorEvent is the block event a list with cursor_events sends when its
// cursor comes to rest, with a cursorPosition as its payload.
const cursorEvent = "cursor"

// cursorSchema is the JSON schema of cursorEvent's payload.
const cursorSchema = `{
	"type": "object",
	"properties": {
		"id": {"type": "string", "description": "The id of the card under the cursor, empty when there is none."}
	},
	"required": ["id"],
	"additionalProperties": false
}`

// cursorPosition is the payload of a cursorEvent.
type cursorPosition struct {
	ID string `json:"id"` // of the card under the cursor; empty for none
}

// cursorList is a list that reports where its cursor is after every message
// that can move it. A size or a mode report is none of those, so a list that
// waits for its first box does not report that it has none.
type cursorList struct {
	*listview.Model
	reporter *cursorReporter
}

func (l cursorList) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := l.Model.Update(msg)
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg, tea.MouseClickMsg, tea.MouseWheelMsg,
		input.LineMsg, input.FailMsg, input.EndMsg:
		l.report()
	}
	return l, cmd
}

func (l cursorList) Apply(line input.LineMsg) error {
	err := l.Model.Apply(line)
	l.report()
	return err
}

func (l cursorList) report() {
	id, _ := l.CursorID() // empty when no card is shown, and no card has an empty id
	l.reporter.at(id)
}

// cursorReporter sends a cursorEvent once the cursor has stayed on another
// card than that of the last event for source.CursorRest, so moving over many
// box sends nothing for those on the way.
type cursorReporter struct {
	events blockEvents

	mu sync.Mutex // held while sending, so the events go out in order
	// position is where the cursor is, and sent where the last event had it.
	// Each is nil before the first one.
	position, sent *cursorPosition
	timer          *time.Timer // sends position; nil before the first one
	closed         bool
}

// at takes the id of the card now under the cursor, empty for none.
func (r *cursorReporter) at(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.position != nil && r.position.ID == id {
		return
	}
	r.position = &cursorPosition{ID: id}
	if r.timer == nil {
		r.timer = time.AfterFunc(source.CursorRest, r.rested)
		return
	}
	r.timer.Reset(source.CursorRest)
}

// rested sends the position the cursor rests at, unless the last event had it.
// Rex logs why one was not sent.
func (r *cursorReporter) rested() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.sent != nil && *r.sent == *r.position {
		return
	}
	r.sent = r.position
	// This runs on a goroutine of its own, where a panic would end every block.
	err := source.CatchPanic(func() error { return r.events.Emit(cursorEvent, *r.position) })
	if err != nil {
		log.Printf("box plugin: %v", err)
	}
}

// close ends the reporter: once it returns, no event is sent.
func (r *cursorReporter) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	if r.timer != nil {
		r.timer.Stop()
	}
}
