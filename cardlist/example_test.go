package cardlist_test

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/cardlist"
)

// cards is what a producer writes: the card protocol of `box docs`.
const cards = `
{"type":"header","text":"Deploy targets"}
{"type":"card","id":"staging","lines":["staging","healthy"],"actions":{"enter":{"emit":"deploy"}}}
{"type":"card","id":"prod","lines":["prod","2 alerts"],"actions":{"enter":{"emit":"deploy"}}}
`

// titleRows is how many rows screen draws above the list, and logoColumns how much
// of them its logo takes.
const (
	titleRows   = 2
	logoColumns = 5
)

// screen is a program with rows of its own and the card list below them.
type screen struct {
	list     *cardlist.Model
	logo     image.Image
	pictures bool // the terminal shows images
	picked   []string
}

var _ cardlist.Pictured = (*screen)(nil)

func newScreen() *screen {
	s := &screen{logo: drawLogo()}
	s.list = cardlist.New(cardlist.Config{
		Style:    cardlist.CardSpace,
		Starter:  cardlist.ProcessStarter{},
		Emitter:  s,
		Pictures: true,
	})
	return s
}

// drawLogo draws a green square. A program with a PNG decodes it once instead.
func drawLogo() image.Image {
	const side = 64
	logo := image.NewNRGBA(image.Rect(0, 0, side, side))
	for i := range side * side {
		logo.Set(i%side, i/side, color.NRGBA{G: 160, B: 80, A: 255})
	}
	return logo
}

// Emit takes the emit action of a card. The list calls it from Update.
func (s *screen) Emit(action, id string) error {
	s.picked = append(s.picked, action+" "+id)
	return nil
}

func (s *screen) Init() tea.Cmd { return s.list.Init() }

func (s *screen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Esc is for the list first: it clears the marks, then the filter.
	if key, ok := msg.(tea.KeyPressMsg); ok && key.Keystroke() == "esc" && !s.list.EscClears() {
		return s, tea.Quit
	}
	// The rest goes on to the list: keys, cards and the terminal's reports. The
	// list gets the size of its own part of the screen, and clicks from there.
	_, cmd := s.list.Update(cardlist.Below(msg, titleRows))
	return s, cmd
}

func (s *screen) View() tea.View {
	id, _ := s.list.CursorID()
	id = cardlist.Sanitize(id) // it comes from the feed as it is, see CursorID
	left := ""                 // of the title: blank cells for the logo, where it shows
	if s.pictures {
		left = strings.Repeat(" ", logoColumns)
	}
	v := s.list.View() // has the mouse mode of the list too
	v.Content = left + "my program\n" + left + "at " + id + "\n" + v.Content
	return v
}

// SetPen and Pictures have Run draw the cards as images, and the logo.
func (s *screen) SetPen(pen cardlist.Pen) {
	s.pictures = pen != (cardlist.Pen{})
	s.list.SetPen(pen)
}

func (s *screen) Pictures() []cardlist.Picture {
	in := cardlist.Place{Rows: titleRows, Columns: logoColumns - 1}
	logo := cardlist.Image("logo", s.logo, in)
	return append(s.list.Pictures(titleRows), logo)
}

// A program shows the list below two rows of its own and takes the emit actions
// of its cards.
func Example() {
	s := newScreen()
	// No terminal here, so no Run; see its example.
	p := tea.NewProgram(s,
		tea.WithInput(nil), tea.WithOutput(io.Discard), tea.WithWindowSize(60, 20))
	go func() {
		cardlist.Read(strings.NewReader(cards), p.Send)

		// What a user would type: down to prod, its enter action, and out.
		p.Send(tea.KeyPressMsg{Code: tea.KeyDown})
		p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
		p.Send(tea.KeyPressMsg{Code: tea.KeyEscape})
	}()
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	fmt.Println(s.picked)
	// Output: [deploy prod]
}

// On a terminal, Run shows the same program with its cards as images, and its logo.
func ExampleRun() {
	err := cardlist.Run(context.Background(), newScreen(),
		func(_ context.Context, send func(tea.Msg)) {
			cardlist.Read(strings.NewReader(cards), send)
		})
	if err != nil && !errors.Is(err, cardlist.ErrCanceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
