package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/board"
	"github.com/mad01/box/internal/boardconfig"
	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/listview"
	"github.com/mad01/box/internal/source"
)

const (
	// idPlaceholder is what an event's argv list writes where the card's id
	// goes.
	idPlaceholder = "{id}"
	// shellName is $0 of an event's shell line, so the card's id is $1.
	shellName = "box"
	// envID and envAction name the card's id and the emit action in the
	// environment of an event's command.
	envID     = "BOX_ID"
	envAction = "BOX_ACTION"
)

// errOptionID is why an argv list refuses a card id: in an argument that
// starts with {id}, an id that starts with "-" would be read as an option of
// the program, not as the card's id.
var errOptionID = errors.New("starts with - and would be read as an option")

// errNoBlock is why a board in a pane sends no event.
var errNoBlock = errors.New("the board is in no Rex block to send an event from")

// boardHost is where a board runs: in a pane, for the zero boardHost, or in a
// Rex block.
type boardHost struct {
	inBlock bool
	// env is added to the environment of every command the board starts.
	env []string
}

// launcher starts what a board starts for its cards: a card's own run action,
// and in dir, the folder of the board's commands, the events of the board file
// and the commands of its text panels.
type launcher struct {
	boardHost
	dir string
	// emitter takes the emit events. It is nil in a pane, where LoadForPane
	// lets no board through that has one.
	emitter listview.Emitter
	// previews holds the runner of each text panel, by panel; see attach.
	previews [2]*source.Preview
}

// attach gives each text panel of cfg the runner of its command, sending
// to that panel through send. Call it before the program runs. The close
// it returns stops the runs and waits for them.
func (l *launcher) attach(cfg boardconfig.Config, send func(tea.Msg)) (closeAll func()) {
	for i, p := range cfg.Panels {
		if p.Input.Cursor != nil {
			l.previews[i] = source.NewPreview(func(msg tea.Msg) {
				send(input.PanelMsg{Panel: i, Msg: msg})
			})
		}
	}
	return func() {
		for _, p := range l.previews {
			if p != nil {
				p.Close()
			}
		}
	}
}

// Preview runs the command of ev for text panel panel, in place of the run
// still going for it, if any, and returns the number of the run. A command
// eventArgv refuses is not run: the panel shows why.
func (l *launcher) Preview(panel int, ev board.Event) (run uint64) {
	p := l.previews[panel]
	if p == nil {
		return 0
	}
	req, err := l.request(ev)
	if err != nil {
		return p.Fail(err)
	}
	return p.Show(req)
}

// StopPreview stops the run for text panel panel, if there is one.
func (l *launcher) StopPreview(panel int) {
	if p := l.previews[panel]; p != nil {
		p.Stop()
	}
}

// Start starts a card's own run action, in a pane as list mode does. In a
// block, where the folder of this process is one Rex chose, it starts in dir.
func (l *launcher) Start(argv []string) error {
	s := actionStarter{env: l.env}
	if l.inBlock {
		s.dir = l.dir
	}
	return s.Start(argv)
}

// actionStarter starts the run actions of the cards of a block, with env added
// to the environment of this process, and in dir unless that is empty.
type actionStarter struct {
	env []string
	dir string
}

func (s actionStarter) Start(argv []string) error {
	return startDetached(source.Request{Argv: argv, Env: s.env, Dir: s.dir})
}

// Emit sends an emit event of the board file to the clients of the block.
func (l *launcher) Emit(action, id string) error {
	if l.emitter == nil {
		return errNoBlock
	}
	return l.emitter.Emit(action, id)
}

// Run starts the command of ev without waiting for it.
func (l *launcher) Run(ev board.Event) error {
	req, err := l.request(ev)
	if err != nil {
		return err
	}
	return startDetached(req)
}

// startDetached starts the command of req in a session of its own, so it
// outlives the board and never reads the terminal. Its output is discarded. A
// goroutine waits for it, which reaps it when it exits.
func startDetached(req source.Request) error {
	cmd := req.Command()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %q: %w", req.Argv[0], err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// Popup returns what opens the popup of ev. In a pane the program hands the
// tty to the command. The terminal of a block is no tty, so there a popupMsg
// asks the block to open it.
func (l *launcher) Popup(ev board.Event, done tea.ExecCallback) (tea.Cmd, error) {
	req, err := l.request(ev)
	if err != nil {
		return nil, err
	}
	if l.inBlock {
		return func() tea.Msg { return popupMsg{req: req, done: done} }, nil
	}
	return tea.ExecProcess(req.Command(), done), nil
}

// request returns the command of ev, to start in the folder of the board's
// commands with the card's id and the action's name in its environment, or
// the error of eventArgv.
func (l *launcher) request(ev board.Event) (source.Request, error) {
	argv, err := eventArgv(ev)
	if err != nil {
		return source.Request{}, err
	}
	return source.Request{
		Argv:    argv,
		Env:     slices.Concat(l.env, eventEnv(ev)),
		Dir:     l.dir,
		InBlock: l.inBlock,
	}, nil
}

// eventEnv returns what ev adds to the environment of its command.
func eventEnv(ev board.Event) []string {
	return []string{envID + "=" + ev.ID, envAction + "=" + ev.Action}
}

// eventArgv returns the argv of ev with the card's id filled in. An argv
// list gets the id wherever an argument holds {id}, and is refused with
// errOptionID when an argument starts with {id} and the id starts with "-":
// the id would start that argument, so the program would read it as an
// option. In the middle of an argument, as in --repo={id} or pr-{id}, the
// id cannot start an option. A shell line gets the id as $1 and is never
// rewritten, so no card id is read as shell or as an option of sh.
func eventArgv(ev board.Event) ([]string, error) {
	if ev.Command.Line != "" {
		return append(ev.Command.Argv(), shellName, ev.ID), nil
	}
	argv := ev.Command.Argv()
	for i, arg := range argv {
		if strings.HasPrefix(arg, idPlaceholder) && strings.HasPrefix(ev.ID, "-") {
			return nil, fmt.Errorf("%s: card id %q %w", argv[0], ev.ID, errOptionID)
		}
		argv[i] = strings.ReplaceAll(arg, idPlaceholder, ev.ID)
	}
	return argv, nil
}
