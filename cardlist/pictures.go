package cardlist

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/host"
	"github.com/mad01/box/internal/picture"
	"github.com/mad01/box/internal/pixel"
)

// ErrCanceled is what Run returns for a program that Ctrl+C or an interrupt
// signal ended.
var ErrCanceled = host.ErrCanceled

// Pictured is a parent model with pictures: those its lists draw of their cards, and
// any Image of its own. Run looks for it, and never calls it at the same time as Update or View. A parent without
// one of the two methods gets text and no error, so have the compiler check it:
//
//	var _ cardlist.Pictured = (*screen)(nil)
type Pictured interface {
	// SetPen gets a pen once the terminal says that it shows images, another one
	// when its cells or its colors change, and the zero Pen when there can be no
	// pictures after all. It passes each on to the SetPen of its lists, and keeps
	// it for a list it makes later.
	//
	// This is also how a parent knows whether an Image shows: with no call yet, or
	// when pen == (Pen{}), it does not, and the parent can have text there.
	SetPen(pen Pen)
	// Pictures returns what Model.Pictures does, for the lists now on screen, and
	// each Image to show.
	Pictures() []Picture
}

// Pen is what a list draws its pictures with. A parent only passes it on.
type Pen struct{ pen *picture.Pen }

// Picture is a picture in its place on the screen. A parent only passes it on.
type Picture struct{ picture picture.Picture }

// SetPen has the list lay its cards out for pictures, or as text with the zero
// Pen. A list without Config.Pictures stays text.
func (m *Model) SetPen(pen Pen) { m.list.SetPen(m.penOf(pen)) }

// penOf returns pen in the list's text size, or nil for a list of text.
func (m *Model) penOf(pen Pen) *picture.Pen {
	if pen.pen == nil || !m.list.WantsPictures() {
		return nil
	}
	sized, err := pen.pen.Sized(m.list.TextSize())
	if err != nil {
		return nil // as the runner does when it can make no pen
	}
	return sized
}

// Pictures returns the pictures of the cards on screen, for a list whose first
// row is top rows down the screen. They are cut at the first and the last row of
// the list, so none covers a row of the parent. There are none before SetPen.
func (m *Model) Pictures(top int) []Picture {
	pictures := m.list.Pictures()
	all := make([]Picture, len(pictures))
	for i, p := range pictures {
		p.ID = fmt.Sprintf("%p/%s", m, p.ID) // another list may have the same card
		all[i] = Picture{p.Down(top)}
	}
	return all
}

// Run shows model on the controlling terminal until it quits, with the pictures
// of a Pictured, or of a Model that is the whole program. The program reads its
// keys from there too, so stdin stays free for the cards. A program without
// pictures can do with tea.NewProgram.
//
// feed sends the model its input, most often with Read. It has a goroutine of its
// own, and its ctx ends with the program; Run does not wait for it to return. It
// can be nil.
//
// With pictures the program has the whole screen, whatever the AltScreen of its
// View says. Only Run puts images there, and it clears all of them to draw anew,
// so the Images of that View stay empty, and a picture of the parent's own is an
// Image. A command of tea.ExecProcess that needs
// a terminal, such as an editor, gets its Stdout from the parent, os.Stdout for
// one: the output Bubble Tea would give it is a pipe here.
//
// Run returns ErrCanceled after Ctrl+C or an interrupt signal, and an error that
// wraps that of ctx when ctx ended the program.
func Run(
	ctx context.Context,
	model tea.Model,
	feed func(ctx context.Context, send func(tea.Msg)),
) error {
	start := func(send func(tea.Msg)) (stop func()) {
		ctx, cancel := context.WithCancel(ctx)
		if feed != nil {
			go feed(ctx, send)
		}
		return cancel
	}
	if picturedOf(model) != nil {
		model = &runView{model: model}
	}
	return host.Run(model, start, tea.WithContext(ctx))
}

// picturedOf returns model as a Pictured, or nil when it has no pictures.
func picturedOf(model tea.Model) Pictured {
	switch m := model.(type) {
	case *Model:
		if m.list.WantsPictures() {
			return whole{m}
		}
	case Pictured:
		return m
	}
	return nil
}

// whole is a list that has the screen to itself.
type whole struct{ *Model }

func (w whole) Pictures() []Picture { return w.Model.Pictures(0) }

// runView is a Pictured as the runner takes it, which knows nothing of the types
// of this package. The runner keeps the model it starts with, so runView holds
// the one the last Update returned.
type runView struct {
	model  tea.Model
	screen tea.WindowSizeMsg // the last one, zero before the first
}

func (v *runView) Init() tea.Cmd { return v.model.Init() }

func (v *runView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		v.screen = size
	}
	var cmd tea.Cmd
	v.model, cmd = v.model.Update(msg)
	return v, cmd
}

func (v *runView) View() tea.View {
	view := v.model.View()
	view.AltScreen = true // the places of the pictures count from its first row
	return view
}

func (v *runView) WantsPictures() bool { return true }

// TextSize is the usual one: each list sets its own, see Model.SetPen.
func (v *runView) TextSize() pixel.TextSize { return 0 }

func (v *runView) SetPen(pen *picture.Pen) {
	if p := picturedOf(v.model); p != nil {
		p.SetPen(Pen{pen})
	}
}

// Pictures returns the pictures of the parent that are on the screen. A terminal
// has no cell outside of it: it puts a picture for one in the last row or column,
// over what is there.
func (v *runView) Pictures() []picture.Picture {
	p := picturedOf(v.model)
	if p == nil {
		return nil
	}
	var all []picture.Picture
	for _, pic := range p.Pictures() {
		shown := pic.picture
		if shown.Column < 0 || shown.Column >= v.screen.Width {
			continue
		}
		shown.To = min(shown.To, float64(v.screen.Height))
		all = append(all, shown)
	}
	return all
}
