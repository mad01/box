package board

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/boardconfig"
	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/listview"
)

// Event is one emit action on one card, matched to the command the board
// file gives that action under the panel's on key.
type Event struct {
	// Command is the command to start, as the board file wrote it.
	Command boardconfig.Command
	// Action is the emit action's name, and ID the card's id.
	Action string
	ID     string
}

// Launcher starts what a board starts for its cards. The board itself does
// no I/O: it hands each start to its Launcher.
type Launcher interface {
	// Starter starts a card's own run action.
	listview.Starter
	// Emitter sends the emit action of an emit event to the clients of the Rex
	// block the board shows in.
	listview.Emitter
	// Run starts the command of a run event without waiting for it.
	Run(ev Event) error
	// Popup returns what has the program run the command of a popup event
	// with the terminal handed over, and then send the message done makes of
	// how it ended. On an error nothing starts, and the board shows the error
	// in the panel.
	Popup(ev Event, done tea.ExecCallback) (tea.Cmd, error)
	// Preview runs ev's command for text panel panel and sends its output
	// there as an input.TextMsg in an input.PanelMsg, without waiting for it. It
	// returns the number of the run, which that message has as its Run. A
	// newer call replaces one still running. ev.Action is empty. A command
	// the Launcher refuses is not run: the TextMsg carries only the error.
	Preview(panel int, ev Event) (run uint64)
	// StopPreview stops the run for text panel panel, if there is one, and
	// sends nothing.
	StopPreview(panel int)
}

// popupDoneMsg reports a popup that ended cleanly. Nothing reads it; the
// program draws the board again after any message.
type popupDoneMsg struct{}

// emitter is the listview.Emitter of one list panel. It turns an emit
// action into the event the panel's on key names.
type emitter struct {
	board *Model
	panel int
	on    map[string]boardconfig.Event
}

// Emit starts the run event that action names, sends an emit event, or queues
// a popup for the board to open once the panel's update is done. An action the panel has no
// event for is an error, which the panel shows in its footer.
func (e *emitter) Emit(action, id string) error {
	spec, ok := e.on[action]
	if !ok {
		return fmt.Errorf("emit %s: the panel has no event of that name under on", action)
	}
	if spec.Emit {
		return e.board.launcher.Emit(action, id)
	}
	if spec.Run != nil {
		return e.board.launcher.Run(Event{Command: *spec.Run, Action: action, ID: id})
	}
	e.board.popups = append(e.board.popups, popup{
		panel: e.panel,
		event: Event{Command: *spec.Popup, Action: action, ID: id},
	})
	return nil
}

// popup is a popup event waiting to open, with the panel it came from.
type popup struct {
	panel int
	event Event
}

// openPopups returns the command that opens the queued popups one after
// the other, each with the terminal to itself, and empties the queue. It is
// nil when none is queued. A popup that fails, or that the Launcher refuses
// to start, reports to its panel as an input.FailMsg, which the panel shows
// in its footer.
func (m *Model) openPopups() tea.Cmd {
	if len(m.popups) == 0 {
		return nil
	}
	cmds := make([]tea.Cmd, 0, len(m.popups))
	for _, p := range m.popups {
		done := popupResult(p)
		cmd, err := m.launcher.Popup(p.event, done)
		if err != nil {
			cmd = func() tea.Msg { return done(err) }
		}
		cmds = append(cmds, cmd)
	}
	m.popups = nil
	return tea.Sequence(cmds...)
}

// popupResult returns the callback that turns the end of popup p into a
// message for the board.
func popupResult(p popup) tea.ExecCallback {
	return func(err error) tea.Msg {
		if err == nil {
			return popupDoneMsg{}
		}
		return input.PanelMsg{
			Panel: p.panel,
			Msg:   input.FailMsg{Err: fmt.Errorf("popup %s: %w", p.event.Action, err)},
		}
	}
}
