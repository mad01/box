package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/board"
	"github.com/mad01/box/internal/boardconfig"
	"github.com/mad01/box/internal/host"
	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/source"
)

// boardSpec is what the options of a board block say.
type boardSpec struct {
	file   string   // the path of a board file; or config
	config []byte   // the board itself, as a JSON object
	env    []string // for the board's commands, on top of os.Environ
	cwd    string   // where they start; empty means the file's folder
}

// setConfig sets the config to value, a JSON object.
func (s *boardSpec) setConfig(value json.RawMessage) error {
	var keys map[string]any
	if err := json.Unmarshal(value, &keys); err != nil || keys == nil {
		return errors.New("want an object")
	}
	// Encoded again for load: JSON may escape an emoji as two surrogates, which
	// YAML refuses, and Marshal writes it as it is.
	var err error
	s.config, err = json.Marshal(keys)
	return err
}

// load reads and checks the board. JSON is YAML too, so a config goes through
// the checks of a board file. It has no folder, so its commands and its
// relative paths start in cwd, or in the folder of this process.
func (s boardSpec) load() (boardconfig.Config, error) {
	if (s.file == "") == (s.config == nil) {
		return boardconfig.Config{}, errors.New("set one of file and config")
	}
	if s.config != nil {
		dir, err := filepath.Abs(s.cwd)
		if err != nil {
			return boardconfig.Config{}, fmt.Errorf("config: %w", err)
		}
		cfg, err := boardconfig.Parse(s.config, dir)
		if err != nil {
			return boardconfig.Config{}, fmt.Errorf("config: %w", err)
		}
		return cfg, nil
	}
	cfg, err := boardconfig.Load(s.file)
	if err != nil {
		return boardconfig.Config{}, fmt.Errorf("file: %w", err)
	}
	if s.cwd != "" {
		cfg.Dir = s.cwd
	}
	return cfg, nil
}

// boardSetup sets up a block that shows what box board shows. Of the emit
// actions, those the board file gives an emit event go to events.
func boardSetup(events blockEvents) (blockOptions, func() (*cardBlock, error)) {
	var spec boardSpec
	return boardOptions(&spec), func() (*cardBlock, error) {
		cfg, err := spec.load()
		if err != nil {
			return nil, err
		}
		l := &launcher{
			boardHost: boardHost{inBlock: true, env: spec.env},
			dir:       cfg.Dir,
			emitter:   eventEmitter{events},
		}
		view := host.NewSharedView(board.New(cfg, l))
		return &cardBlock{
			view:        view,
			stop:        l.startBoard(cfg, func(msg tea.Msg) { receivePanel(view, msg) }),
			opensPopups: true,
		}, nil
	}
}

// receivePanel gives view, a board, a message for one of its panels. The
// commands of the board send from goroutines of their own, where a panic would end every
// block, so one shows as a failure of the panel instead.
func receivePanel(view *host.SharedView, msg tea.Msg) {
	receive := func(msg tea.Msg) error {
		return source.CatchPanic(func() error {
			view.Receive(msg)
			return nil
		})
	}
	err := receive(msg)
	panel, ok := msg.(input.PanelMsg)
	if !ok || err == nil {
		return
	}
	var failed tea.Msg = input.FailMsg{Err: err}
	if text, ok := panel.Msg.(input.TextMsg); ok {
		failed = input.TextMsg{Err: err, Run: text.Run}
	}
	_ = receive(input.PanelMsg{Panel: panel.Panel, Msg: failed})
}
