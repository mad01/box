package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mad01/box/internal/board"
	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/protocol"
	"github.com/mad01/box/internal/render"
	"github.com/mad01/box/internal/rexplugin"
)

// These tests start real programs, so they wait on the real clock.

// boardPanels is a board of a list and a text panel that follows its cursor.
// The commands of its events write what they got to files in the folder they
// start in.
const boardPanels = `
layout: {columns: [todo, detail]}
panels:
  todo:
    show: list
    input: {run: [sh, cards.sh]}
    on:
      note: {run: 'echo "$BOX_ID $BOX_ACTION $WORD" >noted'}
      open: {popup: 'echo "popup of $1 on $TERM"; read line; echo "$line" >typed'}
  detail:
    show: text
    input: {run: ["sh", "-c", 'echo "preview of $1 $WORD"', "sh", "{id}"], cursor: todo}
`

const boardCards = `
echo '{"type":"card","id":"a","lines":["first card"],"actions":{"enter":{"emit":"open"},"x":{"emit":"note"}}}'
echo '{"type":"card","id":"b","lines":["second card"],"actions":{"enter":{"emit":"open"},"x":{"emit":"note"}}}'
`

// boardFolder returns a folder with a board file of text and its cards.sh.
func boardFolder(t *testing.T, text string) (dir string) {
	t.Helper()
	dir = t.TempDir()
	for name, content := range map[string]string{"board.yaml": text, "cards.sh": boardCards} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// boardBlock returns a board block of 240 by 24 cells.
func boardBlock(t *testing.T, options map[string]any) *cardBlock {
	t.Helper()
	encoded, err := json.Marshal(options)
	if err != nil {
		t.Fatal(err)
	}
	b := newBlockWith(t, "board", encoded, nil)
	b.view.Update(tea.WindowSizeMsg{Width: 240, Height: 24})
	return b
}

func waitForFile(t *testing.T, path, want string) {
	t.Helper()
	var got []byte
	waitUntil(t, "a line in "+path, func() bool {
		got, _ = os.ReadFile(path) // not there yet reads as no line
		return strings.HasSuffix(string(got), "\n")
	})
	if string(got) != want+"\n" {
		t.Errorf("%s has %q, want %q", path, got, want)
	}
}

func TestBoardBlockShowsBothPanels(t *testing.T) {
	dir := boardFolder(t, boardPanels)
	b := boardBlock(t, map[string]any{
		"file": filepath.Join(dir, "board.yaml"), "env": map[string]string{"WORD": "from env"},
	})
	waitForScreen(t, b, "todo", "detail", "first card", "second card", "preview of a from env")
	b.view.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	waitForScreen(t, b, "preview of b from env")

	// The text panel takes the keys now, so down moves no cursor.
	b.view.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	b.view.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	b.view.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	b.view.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	b.view.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	waitForFile(t, filepath.Join(dir, "noted"), "b note from env")
}

// TestBoardBlockFlipsBetweenViews has a summary that never ends for the first
// card, so what a flip and a cursor move stop shows. Each command adds a line to
// runs, with its name and the card.
func TestBoardBlockFlipsBetweenViews(t *testing.T) {
	dir := boardFolder(t, `
layout: {columns: [todo, detail]}
panels:
  todo: {show: list, input: {run: [sh, five.sh]}}
  detail:
    show: text
    input: {cursor: todo}
    views:
      - title: SUMMARY
        run: 'echo "sum $1" >>runs; if [ "$1" = 1 ]; then echo $$ >slow; sleep 60 | cat; fi; echo "summary of $1"'
      - {title: DIFF, key: d, run: 'echo "diff $1" >>runs; echo "diff of $1"'}
`)
	var script strings.Builder
	for id := range 5 {
		fmt.Fprintf(&script, `echo '{"type":"card","id":"%d","lines":["card %[1]d"]}'`+"\n", id+1)
	}
	if err := os.WriteFile(filepath.Join(dir, "five.sh"), []byte(script.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	b := boardBlock(t, map[string]any{"file": filepath.Join(dir, "board.yaml")})
	waitForScreen(t, b, "card 5", "SUMMARY", "loading")
	flip := tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
	down := tea.KeyPressMsg{Code: tea.KeyDown}

	leaveSlow := func(key tea.KeyPressMsg, want string) {
		t.Helper()
		slow := waitForGroupFile(t, filepath.Join(dir, "slow"))
		b.view.Update(key)
		waitForScreen(t, b, want)
		if groupRuns(slow) {
			t.Errorf("the summary of the first card still runs after %q", key.Keystroke())
		}
		if err := os.Remove(filepath.Join(dir, "slow")); err != nil {
			t.Fatal(err)
		}
	}
	leaveSlow(flip, "diff of 1")
	b.view.Update(flip) // the summary was stopped, so it runs again
	leaveSlow(down, "summary of 2")
	for range 3 {
		b.view.Update(down)
	}
	waitForScreen(t, b, "summary of 5")
	b.view.Update(flip)
	waitForScreen(t, b, "diff of 5")

	runs, err := os.ReadFile(filepath.Join(dir, "runs"))
	want := "sum 1\ndiff 1\nsum 1\nsum 2\nsum 5\ndiff 5\n"
	if err != nil || string(runs) != want {
		t.Errorf("runs = %q %v, want %q", runs, err, want)
	}
}

// TestBoardBlockTakesTheBoardAsAnOption also moves the commands to cwd, which
// is the only folder a board without a file can have.
func TestBoardBlockTakesTheBoardAsAnOption(t *testing.T) {
	dir := boardFolder(t, "")
	b := boardBlock(t, map[string]any{"cwd": dir, "config": map[string]any{
		"title":  "caf\u00e9 \U0001f600",
		"layout": map[string]any{"rows": []string{"todo", "log"}, "first": "40%"},
		"panels": map[string]any{
			"todo": map[string]any{
				"show": "list", "input": map[string]any{"run": []string{"sh", "cards.sh"}},
			},
			"log": map[string]any{
				"show": "feed", "max": 5,
				"input": map[string]any{"follow": "log.jsonl", "last": 1},
			},
		},
	}})
	waitForScreen(t, b, "caf\u00e9 \U0001f600", "todo", "first card", "log")
	line := `{"type":"card","id":"l","lines":["a log line"]}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "log.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	waitForScreen(t, b, "a log line")
}

func TestBoardBlockDrawsTheSpansACommandPrints(t *testing.T) {
	dir := boardFolder(t, `
layout: {columns: [todo, detail]}
panels:
  todo: {show: list, input: {run: [sh, cards.sh]}}
  detail:
    show: text
    style: {syntax: spans}
    input:
      run: 'echo "[{\"text\":\"RISK of $1\",\"color\":\"red\",\"bold\":true}]"; echo not json'
      cursor: todo
`)
	b := boardBlock(t, map[string]any{"file": filepath.Join(dir, "board.yaml")})
	waitForScreen(t, b, "RISK of a", "not json", "1 error", "line 2: protocol: bad JSON")
	want := render.Paint("RISK of a", protocol.ColorRed, true)
	if got := b.view.View().Content; !strings.Contains(got, want) {
		t.Errorf("screen = %q, want %q in it", got, want)
	}
}

// TestBoardConfigTakesEscapedText has an emoji the way many JSON encoders
// write it, which YAML has no escape for.
func TestBoardConfigTakesEscapedText(t *testing.T) {
	var spec boardSpec
	err := boardOptions(&spec).set(json.RawMessage(`{"config":{"title":"\ud83d\ude00 <a&b>\n",` +
		`"layout":{"columns":["a","b"]},"panels":{"a":{"show":"list","input":{"run":["x"]}},` +
		`"b":{"show":"feed","max":1000000,"input":{"run":["x"]}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := spec.load()
	if err != nil {
		t.Fatal(err)
	}
	if want := "\U0001f600 <a&b> "; cfg.Title != want || cfg.Panels[1].Max != 1000000 {
		t.Errorf(
			"the title is %q and max %d, want %q and 1000000",
			cfg.Title,
			cfg.Panels[1].Max,
			want,
		)
	}
}

func TestBoardBlockStartsItsCommandsInCwd(t *testing.T) {
	file, cwd := boardFolder(t, boardPanels), boardFolder(t, "")
	b := boardBlock(t, map[string]any{"file": filepath.Join(file, "board.yaml"), "cwd": cwd})
	waitForScreen(t, b, "first card")
	b.view.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	b.view.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	waitForFile(t, filepath.Join(cwd, "noted"), "a note ")
}

func TestBoardBlockShowsAFailedCommand(t *testing.T) {
	const text = `
layout: {rows: [a, b]}
panels:
  a: {show: list, input: {run: '. ./cards.sh; echo "it broke" >&2; exit 3'}}
  b: {show: text, input: {run: 'echo half; exit 4', cursor: a}}
`
	b := boardBlock(t, map[string]any{"file": filepath.Join(boardFolder(t, text), "board.yaml")})
	waitForScreen(t, b, "first card", "input ended", "exit status 3: it broke",
		"half", "exit status 4")
}

func TestBoardBlockRefusesOptions(t *testing.T) {
	dir := boardFolder(t, "layout: {columns: [a]}\n")
	bad, missing := filepath.Join(dir, "board.yaml"), filepath.Join(dir, "none.yaml")
	for _, tc := range []struct{ name, options string }{
		{"options: set one of file and config", ``},
		{"options: set one of file and config", `{"file":"` + bad + `","config":{}}`},
		{"options: file: want an absolute path", `{"file":"board.yaml"}`},
		{"options: file: boardconfig: open " + missing + ": no such file", `{"file":"` + missing + `"}`},
		{"options: file: boardconfig: invalid board file: " + bad + ": line 1: ", `{"file":"` + bad + `"}`},
		{"options: config: want an object", `{"config":"layout: {}"}`},
		{"options: config: boardconfig: invalid board file: line 1: ", `{"config":{"nope":1}}`},
		{`options: no option "command", want one of config, cwd, env, file`, `{"command":["ls"]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newCardBlock("board", json.RawMessage(tc.options), nil)
			if tc.options == "" {
				_, err = newCardBlock("board", nil, nil)
			}
			if _, ok := errors.AsType[rexplugin.InvalidInputError](err); !ok ||
				!strings.HasPrefix(err.Error(), tc.name) {
				t.Errorf(
					"options %s = %v, want an InvalidInputError with %q",
					tc.options,
					err,
					tc.name,
				)
			}
		})
	}
}

// emitBoard is a board whose cards emit an action that goes out as a block
// event, and one that has no event.
const emitBoard = `
layout: {columns: [todo, log]}
panels:
  todo:
    show: list
    input: {run: [sh, emit.sh]}
    on: {triage: {emit: true}}
  log: {show: feed, input: {follow: log.jsonl}}
`

func TestBoardBlockSendsAnEmitEventAsAListDoes(t *testing.T) {
	dir := boardFolder(t, emitBoard)
	var script strings.Builder
	for _, id := range []string{"a", "b"} {
		fmt.Fprintf(&script, `echo '{"type":"card","id":%q,"lines":["card %s"],`+
			`"actions":{"enter":{"emit":"triage"},"x":{"emit":"triaeg"}}}'`+"\n", id, id)
	}
	if err := os.WriteFile(filepath.Join(dir, "emit.sh"), []byte(script.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	sent := &sentEvents{}
	options := json.RawMessage(fmt.Sprintf(`{"file":%q}`, filepath.Join(dir, "board.yaml")))
	b := newBlockWith(t, "board", options, sent)
	b.view.Update(tea.WindowSizeMsg{Width: 240, Height: 24})
	waitForScreen(t, b, "card a", "card b")

	b.view.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	// Marks the second card first: the events follow the screen.
	space := tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	for _, key := range []tea.KeyPressMsg{
		{Code: tea.KeyDown}, space, {Code: tea.KeyUp}, space, {Code: tea.KeyEnter},
	} {
		b.view.Update(key)
	}
	want := []string{
		`action {"action":"triage","id":"a"}`,
		`action {"action":"triage","id":"a"}`,
		`action {"action":"triage","id":"b"}`,
	}
	if !slices.Equal(sent.events, want) {
		t.Errorf("sent %q, want %q", sent.events, want)
	}
	b.view.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	b.view.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	waitForScreen(t, b, "emit triaeg: the panel has no event of that name under on")
	if len(sent.events) != len(want) {
		t.Errorf("a name with no event sent %q, want nothing", sent.events[len(want):])
	}
}

func TestBoardBlockTakesNoMessages(t *testing.T) {
	b := boardBlock(t, map[string]any{
		"file": filepath.Join(boardFolder(t, boardPanels), "board.yaml"),
	})
	_, err := b.Call(t.Context(), applyMethod, json.RawMessage(`{"messages":[]}`))
	if want := "apply: a board takes no messages, its panels have inputs"; err == nil ||
		err.Error() != want {
		t.Errorf("apply = %v, want %q", err, want)
	}
}

// waitForOutput waits until the terminal of o got text, and returns all it
// got since the last call.
func (o *openedBlock) waitForOutput(t *testing.T, text string) (got string) {
	t.Helper()
	waitUntil(t, fmt.Sprintf("%q on the terminal", text), func() bool {
		got += o.output.take()
		return strings.Contains(got, text)
	})
	return got
}

func TestBoardBlockOpensAPopup(t *testing.T) {
	dir := boardFolder(t, boardPanels)
	b := boardBlock(t, map[string]any{"file": filepath.Join(dir, "board.yaml")})
	waitForScreen(t, b, "first card")
	o := openTerminal(t, b)
	o.waitForOutput(t, "first card")

	o.press(t, "\r")
	o.waitForOutput(t, "popup of a on xterm-256color\r\n")
	o.press(t, "typed in the popup\r")
	waitForFile(t, filepath.Join(dir, "typed"), "typed in the popup")

	// The board draws all of its screen again and has the keys back.
	o.waitForOutput(t, "second card")
	o.press(t, "second")
	waitForScreen(t, b, "1/2")
	if screen := ansi.Strip(b.view.View().Content); !strings.Contains(screen, "> second ") {
		t.Errorf("after the popup the board shows %q, want the filter second", screen)
	}
}

func TestBoardBlockClosesOnEsc(t *testing.T) {
	dir := boardFolder(t, "esc-quits: true"+boardPanels)
	b := boardBlock(t, map[string]any{"file": filepath.Join(dir, "board.yaml")})
	waitForScreen(t, b, "first card")
	o := openTerminal(t, b)
	o.press(t, "second")
	waitForScreen(t, b, "1/2")
	o.press(t, "\x1b") // clears the filter
	waitForScreen(t, b, "2/2")
	select {
	case err := <-o.ended:
		t.Fatalf("RunTerminal = %v after esc cleared the filter, want it to go on", err)
	default:
	}
	o.press(t, "\x1b")
	if err := <-o.ended; err != nil {
		t.Errorf("RunTerminal = %v after esc with nothing to clear, want nil", err)
	}
}

// TestBoardBlockEndsWithEverythingItStarted closes a board whose commands all
// ignore SIGTERM, with a popup open, as fast as Rex wants a plugin to end.
func TestBoardBlockEndsWithEverythingItStarted(t *testing.T) {
	const stubborn = `trap "" HUP TERM; echo $$ >$NAME; while :; do sleep 0.05; done`
	command := func(name string) string {
		return `'` + strings.ReplaceAll(stubborn, "$NAME", name) + `'`
	}
	card := `{"type":"card","id":"a","lines":["first card"],"actions":{"enter":{"emit":"open"}}}`
	dir := boardFolder(t, `
layout: {columns: [todo, detail]}
panels:
  todo:
    show: list
    input: {run: "echo '`+strings.ReplaceAll(card, `"`, `\"`)+`'", refresh: [{stream: `+
		command("trigger")+`}]}
    on: {open: {popup: `+command("popup")+`}}
  detail: {show: text, input: {run: `+command("preview")+`, cursor: todo}}
`)
	b := boardBlock(t, map[string]any{"file": filepath.Join(dir, "board.yaml")})
	waitForScreen(t, b, "first card")
	o := openTerminal(t, b)
	o.press(t, "\r")
	groups := map[string]int{}
	for _, name := range []string{"trigger", "preview", "popup"} {
		groups[name] = waitForGroupFile(t, filepath.Join(dir, name))
	}

	began := time.Now()
	o.close(t)
	if err := b.Close(); err != nil {
		t.Errorf("Close = %v, want no error", err)
	}
	if took := time.Since(began); took > 900*time.Millisecond {
		t.Errorf("the block took %v to end, want less than the 0.9 seconds a plugin has", took)
	}
	for name, group := range groups {
		if groupRuns(group) {
			t.Errorf("the block is closed, and its %s still runs", name)
		}
	}
}

// panickyView panics on every line and keeps the other messages.
type panickyView struct {
	tea.Model
	got []tea.Msg
}

func (v *panickyView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	panel := msg.(board.PanelMsg)
	switch msg := panel.Msg.(type) {
	case input.LineMsg:
		panic("bad card")
	case input.TextMsg:
		if msg.Text != "" {
			panic("bad text")
		}
	}
	v.got = append(v.got, msg)
	return v, nil
}

func TestBoardBlockOutlivesAPanic(t *testing.T) {
	log.SetOutput(t.Output())
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	view := &panickyView{}
	shared := newSharedView(view)
	shared.receivePanel(board.PanelMsg{Panel: 0, Msg: input.LineMsg{}})
	shared.receivePanel(board.PanelMsg{Panel: 1, Msg: input.TextMsg{Text: "x", Run: 7}})
	if len(view.got) != 2 {
		t.Fatalf("the board got %v, want a failure for each panel", view.got)
	}
	line, _ := view.got[0].(board.PanelMsg).Msg.(input.FailMsg)
	text, _ := view.got[1].(board.PanelMsg).Msg.(input.TextMsg)
	if line.Err == nil || line.Err.Error() != "panic: bad card" ||
		text.Err == nil || text.Err.Error() != "panic: bad text" || text.Run != 7 {
		t.Errorf("the board got %v, want the panic for each panel", view.got)
	}
}
