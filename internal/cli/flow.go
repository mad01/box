package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"strconv"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/pflag"

	"github.com/mad01/box/internal/flowview"
	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/listview"
	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
	"github.com/mad01/box/internal/rexplugin"
	"github.com/mad01/box/internal/source"
)

const (
	flowFlavor = "flow"

	flowFrame = time.Second / 30
	// queryWait is how long a terminal gets to say whether it shows images.
	queryWait = time.Second

	keyCtrlC   = 0x03
	keyRepaint = "r"
	// focusIn is what a terminal in mode 1004 sends when it gets the focus.
	focusIn = "\x1b[I"

	// clickAgain is how long after a click another one on the same card is taken
	// for the second half of a double click.
	clickAgain = 500 * time.Millisecond

	// The terminal reports clicks, with the cell as decimal numbers; and not.
	// While it does it selects no text, so only images ask for it.
	watchClicks   = "\x1b[?1000h\x1b[?1006h"
	unwatchClicks = "\x1b[?1006l\x1b[?1000l"

	// Alternate screen, no cursor, focus reports; and back.
	flowEnter = "\x1b[?1049h\x1b[?25l\x1b[?1004h" + pixel.WatchScheme
	flowLeave = unwatchClicks + pixel.UnwatchScheme + "\x1b[?1004l\x1b[?25h\x1b[?1049l"
	// What is between these two shows at once.
	syncStart = "\x1b[?2026h"
	syncEnd   = "\x1b[?2026l"
)

// leftClick is what the terminal sends when the left button goes down with no
// modifier key: the column and the row, from 1.
var leftClick = regexp.MustCompile(`\x1b\[<0;(\d+);(\d+)M`)

// errNoFlowBlock is the error of an emit action in a pane.
var errNoFlowBlock = errors.New("an emit action needs a Rex block")

// flowBlock is a Rex block that shows a protocol.Flow. It is no cardBlock:
// Bubble Tea draws cells, and this draws images past it.
type flowBlock struct {
	stop     func() // ends the producer and waits for it
	textSize pixel.TextSize
	starter  listview.Starter
	emitter  listview.Emitter // nil in a pane, which has nowhere to emit to

	mu      sync.Mutex
	flow    protocol.Flow
	problem string // what the last message or the producer's end got wrong
	// changed is closed at the next change, and a new one takes its place.
	changed chan struct{}
}

// newFlowBlock returns a flow block with the options given, as newCardBlock
// does for the other flavors. The emit actions of its cards go to events.
func newFlowBlock(given json.RawMessage, events blockEvents) (*flowBlock, error) {
	var producer source.Request
	b := emptyFlowBlock()
	if err := flowOptions(&producer, &b.textSize).set(given); err != nil {
		return nil, rexplugin.InvalidInputError{Reason: err.Error()}
	}
	b.starter = actionStarter{env: producer.Env, dir: producer.Dir}
	b.emitter = eventEmitter{events}
	if len(producer.Argv) > 0 {
		b.stop = source.StartProducer(producer, b.receive).Stop
	}
	return b, nil
}

// flowOptions returns the options of a flow block. Setting one sets producer or
// size.
func flowOptions(producer *source.Request, size *pixel.TextSize) blockOptions {
	flags := pflag.NewFlagSet(flowFlavor, pflag.ContinueOnError)
	addTextSizeFlag(flags, size)
	options := flagOptions(flags)
	maps.Copy(options, producerOptions(producer))
	return options
}

// emptyFlowBlock returns a flow block with no producer.
func emptyFlowBlock() *flowBlock {
	return &flowBlock{stop: func() {}, changed: make(chan struct{})}
}

// receive takes a message of the producer.
func (b *flowBlock) receive(msg tea.Msg) {
	switch msg := msg.(type) {
	case input.LineMsg:
		if err := b.take(msg.Message, msg.Err); err != nil {
			b.report(fmt.Sprintf("line %d: %v", msg.Line, err))
		}
	case input.EndMsg:
		if msg.Err != nil {
			b.report(fmt.Sprintf("input ended: %v", msg.Err))
		}
	}
}

// take shows a decoded message, or returns why it cannot.
func (b *flowBlock) take(msg protocol.Message, err error) error {
	if err != nil {
		return err
	}
	flow, ok := msg.(protocol.Flow)
	if !ok {
		return errors.New("a flow takes only flow messages")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.flow, b.problem = flowview.KeepOrder(b.flow, flow), ""
	b.tellChanged()
	return nil
}

func (b *flowBlock) report(problem string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.problem = problem
	b.tellChanged()
}

// act does what a click on card does. What goes wrong shows in the first row.
func (b *flowBlock) act(card protocol.FlowCard) {
	if err := b.tryAct(card); err != nil {
		b.report(fmt.Sprintf("click: %v", err))
	}
}

func (b *flowBlock) tryAct(card protocol.FlowCard) error {
	switch {
	case card.Click == nil:
		return nil
	case card.Click.Emit == "":
		return b.starter.Start(card.Click.Run)
	case b.emitter == nil:
		return errNoFlowBlock
	}
	return b.emitter.Emit(card.Click.Emit, card.ID)
}

// tellChanged has the open terminals draw. The caller holds mu.
func (b *flowBlock) tellChanged() {
	close(b.changed)
	b.changed = make(chan struct{})
}

func (b *flowBlock) current() (flow protocol.Flow, problem string, changed <-chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.flow, b.problem, b.changed
}

// Call runs applyMethod, which takes flow messages here.
func (b *flowBlock) Call(_ context.Context, method string, args json.RawMessage) (any, error) {
	if method != applyMethod {
		return nil, fmt.Errorf("no method %s", method)
	}
	messages, err := applyMessages(args)
	if err != nil {
		return nil, err
	}
	result := applyResult{Errors: []applyError{}}
	for i, raw := range messages {
		if err := b.take(protocol.Decode(raw)); err != nil {
			result.Errors = append(result.Errors, applyError{Index: i, Error: err.Error()})
			continue
		}
		result.Applied++
	}
	return result, nil
}

// Close stops the producer.
func (b *flowBlock) Close() error {
	b.stop()
	return nil
}

// RunTerminal shows the flow on t until ctx ends, or Ctrl+C closes the block.
func (b *flowBlock) RunTerminal(ctx context.Context, t rexplugin.Terminal) error {
	err := b.show(ctx, t)
	if errors.Is(err, ErrCanceled) {
		return nil
	}
	return err
}

// show draws the flow on t until ctx ends. It returns ErrCanceled after Ctrl+C.
func (b *flowBlock) show(ctx context.Context, t rexplugin.Terminal) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	keys := make(chan []byte)
	go readKeys(ctx, t.Input, keys)

	if _, err := io.WriteString(t.Output, flowEnter+pixel.Query); err != nil {
		return err
	}
	// The terminal may be gone by then, and there is nothing to put back.
	defer func() { _, _ = io.WriteString(t.Output, flowLeave) }()
	images, scheme, err := askTerminal(ctx, keys)
	if err != nil {
		return err
	}
	s := flowScreen{block: b, out: t.Output, size: t.Size, images: images, scheme: scheme}
	return s.run(ctx, keys, t.Resized)
}

// readKeys sends what comes in on r to keys, until r or ctx ends.
func readKeys(ctx context.Context, r io.Reader, keys chan<- []byte) {
	buf := make([]byte, 1024)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			select {
			case keys <- append([]byte(nil), buf[:n]...):
			case <-ctx.Done():
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// askTerminal waits for the answer to pixel.Query, and returns the scheme that
// came before it. No answer in queryWait is a no.
func askTerminal(ctx context.Context, keys <-chan []byte) (images bool, scheme pixel.Scheme, err error) {
	timeout := time.NewTimer(queryWait)
	defer timeout.Stop()
	var got []byte
	for {
		select {
		case <-ctx.Done():
			return false, scheme, ctx.Err()
		case <-timeout.C:
			return false, scheme, nil
		case b := <-keys:
			got = append(got, b...)
			if bytes.IndexByte(b, keyCtrlC) >= 0 {
				return false, scheme, ErrCanceled
			}
			scheme, _ = pixel.SchemeIn(got)
			if shows, known := pixel.Answer(got); known {
				return shows, scheme, nil
			}
		}
	}
}

// flowScreen shows a block's flow on one terminal.
type flowScreen struct {
	block  *flowBlock
	out    io.Writer
	size   rexplugin.Size
	images bool
	scheme pixel.Scheme
	view   *flowview.View // nil while the flow shows as text

	clicked   string // the id of the card clicked last, at clickedAt
	clickedAt time.Time
}

func (s *flowScreen) run(
	ctx context.Context,
	keys <-chan []byte,
	resized <-chan rexplugin.Size,
) error {
	tick := time.NewTicker(flowFrame)
	defer tick.Stop()
	tick.Stop() // runs only while something moves
	flow, problem, changed := s.block.current()
	err := s.start(flow, problem)
	for err == nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case b := <-keys:
			if bytes.IndexByte(b, keyCtrlC) >= 0 {
				return ErrCanceled
			}
			s.click(b, time.Now())
			scheme, said := pixel.SchemeIn(b)
			changed := said && scheme != s.scheme
			if changed {
				s.scheme = scheme
			}
			if changed || string(b) == keyRepaint || bytes.Contains(b, []byte(focusIn)) {
				err = s.start(flow, problem)
			}
		case s.size = <-resized:
			err = s.start(flow, problem)
		case <-changed:
			flow, problem, changed = s.block.current()
			err = s.change(flow, problem)
			if s.view != nil && s.view.Moving() {
				tick.Reset(flowFrame)
			}
		case now := <-tick.C:
			if s.view == nil || !s.view.Moving() {
				tick.Stop()
				continue
			}
			if err = s.view.Step(now); err == nil {
				err = s.flush()
			}
		}
	}
	return err
}

// click does the action of the card under each click in what the terminal sent.
func (s *flowScreen) click(sent []byte, now time.Time) {
	if s.view == nil {
		return
	}
	for _, at := range leftClick.FindAllSubmatch(sent, -1) {
		column, errColumn := strconv.Atoi(string(at[1]))
		row, errRow := strconv.Atoi(string(at[2]))
		if errColumn != nil || errRow != nil {
			continue // more digits than any terminal has cells
		}
		card, ok := s.view.CardAt(column-1, row-1)
		if !ok || card.ID == s.clicked && now.Sub(s.clickedAt) < clickAgain {
			continue
		}
		s.clicked, s.clickedAt = card.ID, now
		s.block.act(card)
	}
}

// start draws everything from nothing, as images when it can.
func (s *flowScreen) start(flow protocol.Flow, problem string) error {
	hadImages := s.view != nil
	s.view = nil
	if s.images && len(flow.Stages) > 0 {
		cell := pixel.Cell{W: float64(s.size.CellWidth), H: float64(s.size.CellHeight)}
		view, err := flowview.NewView(flowview.Size{
			Columns: s.size.Columns, Rows: s.size.Rows, Cell: cell, Text: s.block.textSize,
			Scheme: s.scheme,
		}, flow, problem)
		if err == nil {
			s.view = view
			view.Screen.WriteString(watchClicks)
			return s.flush()
		}
		if !errors.Is(err, flowview.ErrTooSmall) {
			return err
		}
	}
	var clear pixel.Screen
	if hadImages {
		clear.RemoveAll()
	}
	return s.write(unwatchClicks + clear.String() + flowview.Text(flow, problem, s.size.Columns, s.size.Rows))
}

// change shows a new flow, on top of the one that is there when it can.
func (s *flowScreen) change(flow protocol.Flow, problem string) error {
	if s.view == nil {
		return s.start(flow, problem)
	}
	err := s.view.Set(flow, problem, time.Now())
	if errors.Is(err, flowview.ErrTooSmall) {
		return s.start(flow, problem)
	}
	if err != nil {
		return err
	}
	return s.flush()
}

// flush sends what the view has drawn.
func (s *flowScreen) flush() error {
	drawn := s.view.Screen.String()
	s.view.Screen.Reset()
	return s.write(drawn)
}

func (s *flowScreen) write(drawn string) error {
	_, err := io.WriteString(s.out, syncStart+drawn+syncEnd)
	return err
}
