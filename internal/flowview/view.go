package flowview

import (
	"cmp"
	"errors"
	"image"
	"slices"
	"time"

	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
)

// The ids of the images that are no card, and the layers from back to front.
const (
	backgroundID = 1
	firstCardID  = 2

	layerBackground = -1
	layerCard       = 1
	layerMoving     = 2
	layerNote       = 3
)

// ErrTooSmall says that a terminal has no room for the images, or does not say
// how large its cells are. Text needs neither.
var ErrTooSmall = errors.New("flowview: no room to draw")

// View is a flow on one terminal. Its methods write what changes to Screen,
// for the caller to send.
type View struct {
	Screen pixel.Screen

	size    Size
	pen     pen
	flow    protocol.Flow
	problem string
	cards   map[place]*sprite
	notes   map[int]note // what is under the title of each stage
	nextID  int
}

// place is a card in one stage. A card can be in several.
type place struct{ id, stage string }

func placeOf(c protocol.FlowCard) place { return place{c.ID, c.Stage} }

// note is the line under the title of a stage, on the screen.
type note struct {
	image int
	text  string
}

// sprite is a card on the screen.
type sprite struct {
	image    int
	card     protocol.FlowCard
	width    float64
	at       point // where it is
	from, to point
	start    time.Time
	moving   bool
	drawn    image.Image // with nothing faded
	fade     fade
	leaving  bool // it goes when it has faded out
}

// fade is the way of a card from one opacity to another, 0 to 1.
type fade struct {
	now, from, to float64
	start         time.Time
}

// arrival fades in what is new, once the cards before it have made room. At the
// zero time, when all is drawn anew, it is there at once.
func arrival(now time.Time) fade {
	if now.IsZero() {
		return fade{now: 1, to: 1}
	}
	return fade{to: 1, start: now.Add(moveTime - fadeTime)}
}

func (f *fade) turn(to float64, start time.Time) { f.from, f.to, f.start = f.now, to, start }

func (f *fade) step(now time.Time) {
	f.now = f.from + (f.to-f.from)*progress(f.start, now, fadeTime)
}

// NewView draws flow on a terminal that was empty, with every card in its
// place. It returns ErrTooSmall when it cannot.
func NewView(size Size, flow protocol.Flow, problem string) (*View, error) {
	v := &View{size: size, flow: flow, problem: problem, nextID: firstCardID}
	v.Screen.Cell = size.Cell
	if err := v.Repaint(); err != nil {
		return nil, err
	}
	return v, nil
}

// Repaint draws everything anew, also after the terminal lost its images. A
// card that was on its way is there at once.
func (v *View) Repaint() error {
	l, ok := newLayout(v.size, v.flow)
	if !ok {
		return ErrTooSmall
	}
	p, err := newPen(l, v.size.Scheme)
	if err != nil {
		return err
	}
	v.pen, v.cards = p, map[place]*sprite{}
	v.notes = map[int]note{}
	v.Screen.RemoveAll()
	v.Screen.WriteString("\x1b[2J")
	v.writeHeader()
	if err := v.Screen.Upload(backgroundID, p.background(v.flow)); err != nil {
		return err
	}
	v.Screen.Place(backgroundID, 1, 0, 0, layerBackground)
	return v.settle(time.Time{})
}

// Set shows flow in place of the one before, and in the first row what is
// wrong, if anything. Step then moves the cards that changed their place.
func (v *View) Set(flow protocol.Flow, problem string, now time.Time) error {
	sameStages := slices.EqualFunc(flow.Stages, v.flow.Stages,
		func(a, b protocol.Stage) bool { return a.ID == b.ID && a.Title == b.Title })
	sameHeader := flow.Title == v.flow.Title && problem == v.problem
	sameKey := slices.Equal(flow.Key, v.flow.Key)
	v.flow, v.problem = flow, problem
	if !sameStages || !sameKey {
		return v.Repaint()
	}
	if !sameHeader {
		v.writeHeader()
	}
	return v.settle(now)
}

func (v *View) writeHeader() {
	v.Screen.WriteString("\x1b[H\x1b[2K" + header(v.flow.Title, v.problem, v.size.Columns))
}

// settle makes the cards on the screen those of the flow.
func (v *View) settle(now time.Time) error {
	all, hidden := v.pen.arrange(v.flow)
	v.follow(all)
	wanted := map[place]bool{}
	for _, p := range all {
		if p.hidden {
			continue
		}
		wanted[placeOf(p.card)] = true
		if err := v.put(p, now); err != nil {
			return err
		}
	}
	for at, s := range v.cards {
		if !wanted[at] && !s.leaving {
			s.to, s.moving, s.leaving = s.at, false, true
			s.fade.turn(0, now)
		}
	}
	for i, n := range hidden {
		text := v.flow.Stages[i].Note
		if n > 0 {
			text = moreText(n)
		}
		if err := v.note(i, text); err != nil {
			return err
		}
	}
	return nil
}

// follow gives a card that left a stage the first stage it is new in, so that it
// moves there instead of leaving here and arriving there. all is what the flow
// has now.
func (v *View) follow(all []placed) {
	wanted := map[place]bool{}
	for _, p := range all {
		wanted[placeOf(p.card)] = true
	}
	left := map[string][]*sprite{}
	for _, s := range v.sprites() {
		if at := placeOf(s.card); !wanted[at] && !s.leaving {
			left[at.id] = append(left[at.id], s)
		}
	}
	for _, p := range all {
		at, from := placeOf(p.card), left[p.card.ID]
		_, shown := v.cards[at]
		if shown || p.hidden || len(from) == 0 {
			continue
		}
		s := from[0]
		left[at.id] = from[1:]
		delete(v.cards, placeOf(s.card))
		s.card.Stage = at.stage
		v.cards[at] = s
	}
}

// note shows a line under the title of a stage, or nothing for an empty one.
func (v *View) note(stage int, text string) error {
	n, known := v.notes[stage]
	if n.text == text {
		return nil
	}
	if text == "" {
		v.Screen.Remove(n.image)
		delete(v.notes, stage)
		return nil
	}
	if !known {
		n.image = v.nextID
		v.nextID++
	}
	n.text = text
	v.notes[stage] = n
	if err := v.Screen.Upload(n.image, v.pen.stageNote(text)); err != nil {
		return err
	}
	at := v.pen.layout.note(stage)
	v.Screen.Place(n.image, 1, at.x, at.y, layerNote)
	return nil
}

// put shows a new card in its place, or sends one that is there on its way.
func (v *View) put(p placed, now time.Time) error {
	at := placeOf(p.card)
	s, known := v.cards[at]
	if !known {
		s = &sprite{image: v.nextID, at: p.at, to: p.at, fade: arrival(now)}
		v.nextID++
		v.cards[at] = s
	}
	redraw := !known || !s.card.SameLook(p.card) || s.width != p.width
	s.card, s.width = p.card, p.width
	if redraw {
		s.drawn = v.pen.card(p.card, p.width)
		if err := v.show(s); err != nil {
			return err
		}
	}
	if s.leaving {
		s.fade.turn(1, now)
		s.leaving = false
	}
	if s.to != p.at {
		s.from, s.to, s.start, s.moving = s.at, p.at, now, true
	}
	return nil
}

// show sends the image of a card as faded as it is now, and puts it in its place.
func (v *View) show(s *sprite) error {
	if err := v.Screen.Upload(s.image, pixel.Faded(s.drawn, s.fade.now)); err != nil {
		return err
	}
	v.Screen.Place(s.image, 1, s.at.x, s.at.y, layerCard)
	return nil
}

// CardAt returns the card at a cell of the terminal, both counted from 0. A card
// that fades out is none.
func (v *View) CardAt(column, row int) (card protocol.FlowCard, ok bool) {
	x := (float64(column) + 0.5) * v.size.Cell.W
	y := (float64(row) + 0.5) * v.size.Cell.H
	for _, s := range v.cards {
		inside := x >= s.at.x && x < s.at.x+s.width && y >= s.at.y && y < s.at.y+v.pen.cardH
		if inside && !s.leaving {
			return s.card, true
		}
	}
	return protocol.FlowCard{}, false
}

// Moving says whether Step has something to move.
func (v *View) Moving() bool {
	for _, s := range v.cards {
		if s.moving || s.fade.now != s.fade.to {
			return true
		}
	}
	return false
}

// Step moves everything that is on its way to where it is at now.
func (v *View) Step(now time.Time) error {
	for _, s := range v.sprites() {
		if s.fade.now != s.fade.to {
			s.fade.step(now)
			if s.leaving && s.fade.now == 0 {
				v.Screen.Remove(s.image)
				delete(v.cards, placeOf(s.card))
				continue
			}
			if err := v.show(s); err != nil {
				return err
			}
		}
		if !s.moving {
			continue
		}
		done, layer := progress(s.start, now, moveTime), layerMoving
		if done == 1 {
			s.moving, layer = false, layerCard
		}
		s.at = point{
			x: s.from.x + (s.to.x-s.from.x)*done,
			y: s.from.y + (s.to.y-s.from.y)*done,
		}
		v.Screen.Place(s.image, 1, s.at.x, s.at.y, layer)
	}
	return nil
}

// sprites returns the cards in the order they came, so that what Step writes
// does not change from run to run.
func (v *View) sprites() []*sprite {
	all := make([]*sprite, 0, len(v.cards))
	for _, s := range v.cards {
		all = append(all, s)
	}
	slices.SortFunc(all, func(a, b *sprite) int { return cmp.Compare(a.image, b.image) })
	return all
}

// progress returns the part of its way that something sent at start has made,
// when all of it takes the time given.
func progress(start, now time.Time, all time.Duration) float64 {
	t := float64(now.Sub(start)) / float64(all)
	return ease(min(1, max(0, t)))
}
