package host

import (
	"encoding/json"
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/protocol"
)

// SharedView is a view several goroutines use at a time: the program of each
// open terminal, which takes it as its model, the calls that apply messages to
// it, and the commands that fill it. Terminals open at the same time share all
// of it, the size too, which is that of the terminal that sent one last.
type SharedView struct {
	mu   sync.Mutex
	view tea.Model // stays the one it was made with
	// lines counts the messages applied so far, bad ones included, so the
	// footer numbers them as it numbers lines on stdin. The lines of a
	// producer have numbers of their own.
	lines int
	// changed is closed at the next change, and a new one takes its place.
	changed chan struct{}
}

func NewSharedView(view tea.Model) *SharedView {
	return &SharedView{view: view, changed: make(chan struct{})}
}

// Model returns the view v shares. Only v may call what changes it.
func (v *SharedView) Model() tea.Model { return v.view }

func (v *SharedView) Init() tea.Cmd { return v.view.Init() }

func (v *SharedView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	v.mu.Lock()
	defer v.mu.Unlock()
	_, cmd := v.view.Update(msg)
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg, tea.MouseClickMsg, tea.MouseWheelMsg, input.PanelMsg:
		v.tellChanged() // the program that got it draws anyway, but others do not
	}
	return v, cmd
}

func (v *SharedView) View() tea.View {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.view.View()
}

// NextChange returns a channel that is closed when the view next changes.
func (v *SharedView) NextChange() <-chan struct{} {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.changed
}

// tellChanged has the open terminals draw the view again. The caller holds mu.
func (v *SharedView) tellChanged() {
	close(v.changed)
	v.changed = make(chan struct{})
}

// Receive gives the view a message of a command that fills it, as a program
// gives it the messages of input.Read.
func (v *SharedView) Receive(msg tea.Msg) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.view.Update(msg)
	v.tellChanged()
}

// CardView is the model of a mode that takes card messages.
type CardView interface {
	tea.Model
	// Apply does what Update does with line, and returns why the view did not
	// take it.
	Apply(line input.LineMsg) error
}

// ApplyResult says what Apply did with the messages it got.
type ApplyResult struct {
	Applied int          `json:"applied"`
	Errors  []ApplyError `json:"errors"`
}

// ApplyError says why the message at Index, counted from 0, was not applied.
type ApplyError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

// Apply decodes messages and applies them in order to view, which is the one v
// shares, as input.Read and the view do with lines on stdin. A bad one does not
// stop the rest. Open terminals draw the result once, with all of them applied.
func (v *SharedView) Apply(view CardView, messages []json.RawMessage) ApplyResult {
	v.mu.Lock()
	defer v.mu.Unlock()
	result := ApplyResult{Errors: []ApplyError{}}
	for i, raw := range messages {
		v.lines++
		msg, err := protocol.Decode(raw)
		err = view.Apply(input.LineMsg{Line: v.lines, Message: msg, Err: err})
		if err != nil {
			result.Errors = append(result.Errors, ApplyError{Index: i, Error: err.Error()})
			continue
		}
		result.Applied++
	}
	v.tellChanged()
	return result
}
