package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"sync"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/spf13/pflag"

	"github.com/mad01/box/internal/board"
	"github.com/mad01/box/internal/feedview"
	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/listview"
	"github.com/mad01/box/internal/protocol"
	"github.com/mad01/box/internal/rexplugin"
	"github.com/mad01/box/internal/source"
)

// applyMethod is the block method that takes card messages.
const applyMethod = "apply"

// applySchema is the JSON schema of applyMethod's arguments. It leaves the
// rules for a message to protocol.Decode, so there is one set of them and a
// bad message gets an error of its own instead of failing the whole call.
const applySchema = `{
	"type": "object",
	"properties": {
		"messages": {
			"type": "array",
			"description": "Card messages, applied in order: header, card, remove, snapshot or clear, or flow for a flow block, as box docs describes them.",
			"items": {"type": "object"}
		}
	},
	"required": ["messages"]
}`

// blockMethods returns the methods of a block.
func blockMethods() map[string]rexplugin.Method {
	return map[string]rexplugin.Method{
		applyMethod: {
			Description: "Apply card messages to a list or a feed, or flow messages to a flow. Returns how many were " +
				"applied, and an error with its index in messages for each one that was not. " +
				"A board takes none.",
			InputSchema: json.RawMessage(applySchema),
		},
	}
}

// actionEvent is the block event an emit action sends, with a
// listview.Emitted as its payload.
const actionEvent = "action"

// actionSchema is the JSON schema of actionEvent's payload.
const actionSchema = `{
	"type": "object",
	"properties": {
		"action": {"type": "string", "description": "The NAME of the card's {\"emit\": \"NAME\"} action."},
		"id": {"type": "string", "description": "The card's id."}
	},
	"required": ["action", "id"],
	"additionalProperties": false
}`

// blockEventSchemas returns the events of a block, each with the schema of its
// payload. Flavors share them, but a feed sends none, and a board sends only
// the actions its file gives an emit event.
func blockEventSchemas() map[string]json.RawMessage {
	return map[string]json.RawMessage{
		actionEvent: json.RawMessage(actionSchema),
		cursorEvent: json.RawMessage(cursorSchema),
	}
}

// blockEvents sends a block's events; a rexplugin.Events does.
type blockEvents interface {
	Emit(name string, payload any) error
}

// eventEmitter sends each emit action as an actionEvent.
type eventEmitter struct{ events blockEvents }

func (e eventEmitter) Emit(action, id string) error {
	return e.events.Emit(actionEvent, listview.Emitted{Action: action, ID: id})
}

// cardView is the model of a mode, as a block shows it.
type cardView interface {
	tea.Model
	// Apply does what Update does with line, and returns why the view did not
	// take it.
	Apply(line input.LineMsg) error
}

// blockFlavor is a kind of block: one mode of box.
type blockFlavor struct {
	name, title, description string
	setup                    blockSetup
}

// blockSetup returns the options of a new block, and what makes the block once
// they are set, or says what is wrong with them. Its emit actions go to events.
type blockSetup func(events blockEvents) (options blockOptions, start func() (*cardBlock, error))

var blockFlavors = []blockFlavor{
	{
		"list", "Card list", "A list of cards to filter, mark and act on",
		cardSetup(listBlockView),
	},
	{
		"feed", "Card feed", "A log of cards that follows its newest entry",
		cardSetup(feedBlockView),
	},
	{
		"board", "Card board", "Two panels of cards in one split, as a board file sets them",
		boardSetup,
	},
}

// cardSetup sets up a block that gets its cards from a producer and from its
// apply method. view returns the flags that shape the view, and what makes the
// view once they are set.
func cardSetup(view func(events blockEvents) (*pflag.FlagSet, newCardView)) blockSetup {
	return func(events blockEvents) (blockOptions, func() (*cardBlock, error)) {
		flags, newView := view(events)
		var producer source.Request
		options := flagOptions(flags)
		maps.Copy(options, producerOptions(&producer))
		return options, func() (*cardBlock, error) {
			v, stopView, err := newView(producer)
			if err != nil {
				return nil, err
			}
			b := &cardBlock{view: newSharedView(v), stop: stopView}
			if len(producer.Argv) > 0 {
				p := source.StartProducer(producer, b.view.receive)
				b.stop = func() {
					p.Stop()
					stopView()
				}
			}
			return b, nil
		}
	}
}

// newCardView makes the view of a block with the producer given, whose Argv is
// empty when the block has none, or says why the options do not fit the view.
// stop ends what the view does by itself.
type newCardView func(producer source.Request) (view cardView, stop func(), err error)

// listBlockView has the run actions of the cards start as the producer does,
// so env and cwd count without a producer too.
func listBlockView(events blockEvents) (*pflag.FlagSet, newCardView) {
	cfg := listview.Config{Emitter: eventEmitter{events}}
	flags := listFlags(&cfg)
	var cursorEvents bool
	flags.BoolVar(&cursorEvents, "cursor-events", false,
		"send the event cursor when the cursor comes to rest on another card")
	return flags, func(producer source.Request) (cardView, func(), error) {
		cfg.Starter = actionStarter{env: producer.Env, dir: producer.Dir}
		list := listview.New(cfg)
		if !cursorEvents {
			return list, func() {}, nil
		}
		reporter := &cursorReporter{events: events}
		return cursorList{Model: list, reporter: reporter}, reporter.close, nil
	}
}

func feedBlockView(blockEvents) (*pflag.FlagSet, newCardView) {
	var cfg feedview.Config
	flags := feedFlags(&cfg)
	return flags, func(producer source.Request) (cardView, func(), error) {
		if len(producer.Argv) == 0 && (producer.Env != nil || producer.Dir != "") {
			return nil, nil, errors.New("env and cwd need a command")
		}
		return feedview.New(cfg), func() {}, nil
	}
}

// optionsSchema returns the JSON schema of the options a block of the flavor
// takes.
func (f blockFlavor) optionsSchema() (json.RawMessage, error) {
	options, _ := f.setup(nil)
	return options.schema()
}

// cardBlock is a Rex block that shows one of the modes. It keeps its cards
// while no terminal is open, so messages can come before the first one.
type cardBlock struct {
	view *sharedView
	// stop ends the commands that fill the view and waits for them, and has
	// the view send no more events.
	stop func()
	// opensPopups says that an action can open a popup, and popups has those
	// that are open or still being stopped, on every terminal of the block.
	opensPopups bool
	popups      sync.WaitGroup
}

// newCardBlock returns a block of flavor with the options given, what the
// caller sent or nil for none, or an error that says what is wrong with them.
// Its emit actions go to events. The commands the options name run from here
// until Close.
func newCardBlock(
	flavor string,
	given json.RawMessage,
	events blockEvents,
) (*cardBlock, error) {
	i := slices.IndexFunc(blockFlavors, func(f blockFlavor) bool { return f.name == flavor })
	if i < 0 {
		return nil, rexplugin.InvalidInputError{Reason: fmt.Sprintf("no flavor %q", flavor)}
	}
	options, start := blockFlavors[i].setup(events)
	if err := options.set(given); err != nil {
		return nil, rexplugin.InvalidInputError{Reason: err.Error()}
	}
	b, err := start()
	if err != nil {
		return nil, rexplugin.InvalidInputError{Reason: "options: " + err.Error()}
	}
	return b, nil
}

// Call runs applyMethod, the one method there is.
func (b *cardBlock) Call(_ context.Context, method string, args json.RawMessage) (any, error) {
	if method != applyMethod {
		return nil, fmt.Errorf("no method %s", method)
	}
	view, ok := b.view.view.(cardView)
	if !ok {
		return nil, fmt.Errorf("%s: a board takes no messages, its panels have inputs", applyMethod)
	}
	messages, err := applyMessages(args)
	if err != nil {
		return nil, err
	}
	return b.view.apply(view, messages), nil
}

// applyMessages returns the messages in the arguments of applyMethod.
func applyMessages(args json.RawMessage) ([]json.RawMessage, error) {
	var in struct {
		Messages []json.RawMessage `json:"messages"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return nil, fmt.Errorf("%s: read the arguments: %w", applyMethod, err)
	}
	if in.Messages == nil {
		return nil, fmt.Errorf("%s: messages is required", applyMethod)
	}
	return in.Messages, nil
}

// RunTerminal shows the block on t. What quits the mode, Ctrl+C or an Esc in a
// list with esc_quits or a board with esc-quits, ends it without an error, which closes
// the block.
func (b *cardBlock) RunTerminal(ctx context.Context, t rexplugin.Terminal) error {
	size := newTerminalSize(t.Size)
	var popups *popupTerminal
	if b.opensPopups {
		var err error
		if popups, err = b.newPopupTerminal(t, size); err != nil {
			return err
		}
		defer popups.close()
		t.Input = popups.screen.Keys
	}
	filter := func(_ tea.Model, msg tea.Msg) tea.Msg {
		switch msg := msg.(type) {
		case tea.WindowSizeMsg:
			// The program sends the size it starts with from a goroutine of its
			// own, so that one can arrive after a resize. Every size becomes the
			// newest.
			return *size.newest.Load()
		case popupMsg:
			return popups.run(ctx, msg)
		}
		return msg
	}

	out := io.Writer(newlineWriter{t.Output})
	var model tea.Model = b.view
	if b.view.wantsPictures() {
		w := newPictureWriter(out, b.view, cellOf(t.Size))
		size.pictures, out, model = w, w, pictured{sharedView: b.view, writer: w}
	}
	err := runOn(model, b.changes(ctx, t.Resized, size),
		tea.WithContext(ctx),
		tea.WithInput(t.Input),
		tea.WithOutput(out),
		tea.WithWindowSize(t.Size.Columns, t.Size.Rows),
		tea.WithFilter(filter),
		tea.WithEnvironment(t.Env),
		// Without a tty to look at, the program would draw with no color.
		tea.WithColorProfile(colorprofile.Env(t.Env)),
		// Signals are for the plugin, which may run other blocks.
		tea.WithoutSignalHandler(),
	)
	if errors.Is(err, ErrCanceled) {
		return nil
	}
	return err
}

// changes returns the feed of a program on a terminal of the block, for runOn.
// It puts each size from resized in size and sends it, and sends a changedMsg
// when the view changed, until it is stopped or ctx ends.
func (b *cardBlock) changes(
	ctx context.Context,
	resized <-chan rexplugin.Size,
	size *terminalSize,
) func(send func(tea.Msg)) (stop func()) {
	return func(send func(tea.Msg)) (stop func()) {
		ctx, cancel := context.WithCancel(ctx)
		// On its own, because a send waits while a popup has the terminal, and
		// the popup needs the new sizes too.
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case newest := <-resized:
					size.set(newest)
				}
			}
		}()
		// Taken before the program first draws, so no change falls in between.
		changed := b.view.nextChange()
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-size.forProgram:
					send(*size.newest.Load())
				case <-changed:
					changed = b.view.nextChange()
					send(changedMsg{})
				}
			}
		}()
		return cancel
	}
}

// Close stops the commands that fill the block, each with the processes it
// started, and waits for the popups its terminals had open.
func (b *cardBlock) Close() error {
	b.stop()
	b.popups.Wait()
	return nil
}

// terminalSize is the newest size of a terminal of a block.
type terminalSize struct {
	newest atomic.Pointer[tea.WindowSizeMsg]
	// pictures takes the size of a cell; nil without pictures.
	pictures *pictureWriter
	// forProgram and forPopup get a value when the size changed. Each holds
	// one, so a set waits for neither.
	forProgram, forPopup chan struct{}
}

func newTerminalSize(size rexplugin.Size) *terminalSize {
	s := &terminalSize{forProgram: make(chan struct{}, 1), forPopup: make(chan struct{}, 1)}
	s.newest.Store(&tea.WindowSizeMsg{Width: size.Columns, Height: size.Rows})
	return s
}

func (s *terminalSize) set(size rexplugin.Size) {
	if s.pictures != nil {
		cell := cellOf(size)
		s.pictures.cell.Store(&cell)
	}
	s.newest.Store(&tea.WindowSizeMsg{Width: size.Columns, Height: size.Rows})
	for _, changed := range []chan struct{}{s.forProgram, s.forPopup} {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
}

// newlineWriter writes each newline as a carriage return and a newline. A
// tty does that for a program, and Bubble Tea counts on it when it moves the
// cursor down, but a block's terminal gets the bytes as they are.
type newlineWriter struct{ out io.Writer }

func (w newlineWriter) Write(p []byte) (int, error) {
	if _, err := w.out.Write(bytes.ReplaceAll(p, []byte("\n"), []byte("\r\n"))); err != nil {
		return 0, err
	}
	return len(p), nil
}

// changedMsg makes a program draw the view again after something else, such as
// a new card or a key in another terminal, changed it.
type changedMsg struct{}

// sharedView is a view several goroutines use at a time: the program of each
// open terminal, which takes it as its model, the calls that apply messages to
// it, and the commands that fill it. Terminals open at the same time share all
// of it, the size too, which is that of the terminal that sent one last.
type sharedView struct {
	mu   sync.Mutex
	view tea.Model // stays the one it was made with
	// lines counts the messages applied so far, bad ones included, so the
	// footer numbers them as it numbers lines on stdin. The lines of a
	// producer have numbers of their own.
	lines int
	// changed is closed at the next change, and a new one takes its place.
	changed chan struct{}
}

func newSharedView(view tea.Model) *sharedView {
	return &sharedView{view: view, changed: make(chan struct{})}
}

func (v *sharedView) Init() tea.Cmd { return v.view.Init() }

func (v *sharedView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	v.mu.Lock()
	defer v.mu.Unlock()
	_, cmd := v.view.Update(msg)
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg, tea.MouseClickMsg, tea.MouseWheelMsg, board.PanelMsg:
		v.tellChanged() // the program that got it draws anyway, but others do not
	}
	return v, cmd
}

func (v *sharedView) View() tea.View {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.view.View()
}

// nextChange returns a channel that is closed when the view next changes.
func (v *sharedView) nextChange() <-chan struct{} {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.changed
}

// tellChanged has the open terminals draw the view again. The caller holds mu.
func (v *sharedView) tellChanged() {
	close(v.changed)
	v.changed = make(chan struct{})
}

// receive gives the view a message of a command that fills it, as a program
// gives it the messages of input.Read.
func (v *sharedView) receive(msg tea.Msg) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.view.Update(msg)
	v.tellChanged()
}

// applyResult is what applyMethod returns.
type applyResult struct {
	Applied int          `json:"applied"`
	Errors  []applyError `json:"errors"`
}

// applyError says why the message at Index, counted from 0, was not applied.
type applyError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

// apply decodes messages and applies them in order to view, which is the one v
// shares, as input.Read and the view do with lines on stdin. A bad one does not
// stop the rest. Open terminals draw the result once, with all of them applied.
func (v *sharedView) apply(view cardView, messages []json.RawMessage) applyResult {
	v.mu.Lock()
	defer v.mu.Unlock()
	result := applyResult{Errors: []applyError{}}
	for i, raw := range messages {
		v.lines++
		msg, err := protocol.Decode(raw)
		err = view.Apply(input.LineMsg{Line: v.lines, Message: msg, Err: err})
		if err != nil {
			result.Errors = append(result.Errors, applyError{Index: i, Error: err.Error()})
			continue
		}
		result.Applied++
	}
	v.tellChanged()
	return result
}
