package flowview

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
)

var split = Size{Columns: 86, Rows: 42, Cell: pixel.Cell{W: 17, H: 36}}

func testFlow(cards ...protocol.FlowCard) protocol.Flow {
	return protocol.Flow{
		Title: "PR FLOW",
		Stages: []protocol.Stage{
			{ID: "new", Title: "Opened"},
			{ID: "review", Title: "Waiting on review"},
			{ID: "done", Title: "Merged"},
		},
		Cards: cards,
	}
}

func card(id, stage string) protocol.FlowCard {
	return protocol.FlowCard{ID: id, Stage: stage, Name: id}
}

// in is the place of a card in a stage.
func in(stage, id string) place { return place{id: id, stage: stage} }

func newTestView(t *testing.T, flow protocol.Flow) *View {
	t.Helper()
	v, err := NewView(split, flow, "")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// slot is the corner of the nth card of a stage when all are of the least width, as
// those with a short name are.
func slot(l layout, stage, n int) point {
	return l.corner(stage, l.pack(make([]want, n+1))[n])
}

// places is how many of those cards a stage has room for.
func places(l layout) int {
	const plenty = 1000
	return len(l.pack(make([]want, plenty)))
}

func testPen(t *testing.T, l layout) pen {
	t.Helper()
	p, err := newPen(l, pixel.Dark)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// written returns what v wrote since the last call.
func written(v *View) string {
	defer v.Screen.Reset()
	return v.Screen.String()
}

func TestAMovedCardSlidesToItsNextStage(t *testing.T) {
	v := newTestView(t, testFlow(card("a", "new")))
	if v.Moving() {
		t.Error("a card moves at the start, want it in its place")
	}
	from, to := slot(v.pen.layout, 0, 0), slot(v.pen.layout, 1, 0)
	now := time.Now()
	if err := v.Set(testFlow(card("a", "review")), "", now); err != nil {
		t.Fatal(err)
	}
	step(t, v, now.Add(moveTime/2))
	if at := v.cards[in("review", "a")].at; at.y <= from.y || at.y >= to.y || !v.Moving() {
		t.Errorf("half way the card is at %v, want it between %v and %v", at, from, to)
	}
	step(t, v, now.Add(moveTime))
	if at := v.cards[in("review", "a")].at; at != to || v.Moving() {
		t.Errorf(
			"at the end the card is at %v and moving is %v, want %v at rest",
			at,
			v.Moving(),
			to,
		)
	}
}

func TestTheSameFlowDrawsNothing(t *testing.T) {
	flow := testFlow(card("a", "new"), card("b", "review"))
	v := newTestView(t, flow)
	written(v)
	if err := v.Set(flow, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := written(v); got != "" || v.Moving() {
		t.Errorf("the same flow wrote %q", got)
	}
}

func TestAClickActionAloneDrawsNothing(t *testing.T) {
	c := card("a", "new")
	c.Click = &protocol.Action{Emit: "one"}
	v := newTestView(t, testFlow(c))
	written(v)
	c.Click = &protocol.Action{Emit: "two"}
	if err := v.Set(testFlow(c), "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := written(v); got != "" {
		t.Errorf("another click action wrote %q", got)
	}
	if got, _ := v.CardAt(cellIn(v, slot(v.pen.layout, 0, 0))); got.Click == nil ||
		got.Click.Emit != "two" {
		t.Errorf("the card has the click action %+v, want the new one", got.Click)
	}
}

// cellIn returns the cell in the middle of a card whose corner is at.
func cellIn(v *View, at point) (column, row int) {
	x, y := at.x+v.pen.minW/2, at.y+v.pen.cardH/2
	return int(x / split.Cell.W), int(y / split.Cell.H)
}

func TestCardAtFindsTheCardOfACell(t *testing.T) {
	v := newTestView(t, testFlow(card("a", "new"), card("b", "new"), card("c", "review")))
	for id, at := range map[string]point{
		"a": slot(v.pen.layout, 0, 0), "b": slot(v.pen.layout, 0, 1), "c": slot(v.pen.layout, 1, 0),
	} {
		if got, ok := v.CardAt(cellIn(v, at)); !ok || got.ID != id {
			t.Errorf("the place of card %q has card %q", id, got.ID)
		}
	}
	if got, ok := v.CardAt(cellIn(v, slot(v.pen.layout, 2, 0))); ok {
		t.Errorf("an empty stage has card %q, want none", got.ID)
	}
}

func TestCardAtFollowsAMovedCard(t *testing.T) {
	v := newTestView(t, testFlow(card("a", "new")))
	now := time.Now()
	if err := v.Set(testFlow(card("a", "review")), "", now); err != nil {
		t.Fatal(err)
	}
	step(t, v, now.Add(moveTime))
	if _, ok := v.CardAt(cellIn(v, slot(v.pen.layout, 0, 0))); ok {
		t.Error("the card is still found where it was")
	}
	if got, _ := v.CardAt(cellIn(v, slot(v.pen.layout, 1, 0))); got.ID != "a" {
		t.Errorf("the new place has card %q, want a", got.ID)
	}
}

func TestACardThatIsGoneFadesOut(t *testing.T) {
	v := newTestView(t, testFlow(card("a", "new"), card("b", "new")))
	image := v.cards[in("new", "a")].image
	written(v)
	now := time.Now()
	if err := v.Set(testFlow(card("b", "new")), "", now); err != nil {
		t.Fatal(err)
	}
	step(t, v, now.Add(fadeTime/2))
	if s := v.cards[in("new", "a")]; s == nil || s.fade.now <= 0 || s.fade.now >= 1 {
		t.Fatalf("half way the card is %+v, want it faded in part", s)
	}
	step(t, v, now.Add(moveTime))
	if got := written(v); !strings.Contains(got, fmt.Sprintf("a=d,d=I,i=%d,", image)) {
		t.Errorf("the card's image %d was not removed: %.200q", image, got)
	}
	if at := v.cards[in("new", "b")].at; at != slot(v.pen.layout, 0, 0) || v.Moving() {
		t.Errorf("the next card is at %v, want it at rest in the first place", at)
	}
}

func TestACardInTwoStages(t *testing.T) {
	v := newTestView(t, testFlow(card("a", "new"), card("a", "review")))
	stays, moves := v.cards[in("review", "a")].image, v.cards[in("new", "a")].image
	now := time.Now()
	// It is done in the first stage, and comes in the last.
	if err := v.Set(testFlow(card("a", "review"), card("a", "done")), "", now); err != nil {
		t.Fatal(err)
	}
	if got := v.cards[in("done", "a")]; len(v.cards) != 2 || got == nil || got.image != moves ||
		!got.moving {
		t.Fatalf("the cards are %+v, want the first on its way to the last stage", v.cards)
	}
	step(t, v, now.Add(moveTime))
	if got := v.cards[in("review", "a")]; got.image != stays || got.at != slot(v.pen.layout, 1, 0) {
		t.Errorf("the card that stays is %+v, want it where it was", got)
	}
	// One more stage fades in, and nothing moves there.
	now = now.Add(2 * moveTime)
	again := testFlow(card("a", "new"), card("a", "review"), card("a", "done"))
	if err := v.Set(again, "", now); err != nil {
		t.Fatal(err)
	}
	if got := v.cards[in("new", "a")]; got.moving || got.fade.now != 0 {
		t.Errorf("the new card is %+v, want it to fade in", got)
	}
	step(t, v, now.Add(moveTime))
	if got := v.cards[in("new", "a")]; got.fade.now != 1 || v.Moving() {
		t.Errorf("the new card is %+v, want it in full and at rest", got)
	}
}

func TestTheNoteOfAStage(t *testing.T) {
	flow := testFlow(card("a", "new"))
	flow.Stages[0].Note = "1 PR"
	v := newTestView(t, flow)
	background := fmt.Sprintf("a=t,f=100,i=%d,", backgroundID)
	written(v)
	flow = testFlow(card("a", "new"), card("b", "new"))
	flow.Stages[0].Note = "2 PRs"
	if err := v.Set(flow, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := written(v); v.notes[0].text != "2 PRs" || strings.Contains(got, background) {
		t.Errorf("the note is %q, want the new one and the rest not drawn again", v.notes[0].text)
	}
}

func TestFitNameKeepsTheNumber(t *testing.T) {
	face, err := pixel.Regular(30)
	if err != nil {
		t.Fatal(err)
	}
	const name = "code-search-local#77"
	got := fitName(face, name, pixel.Width(face, name)*0.7)
	if !strings.HasPrefix(got, "code") || !strings.HasSuffix(got, "…#77") {
		t.Errorf("the name is cut to %q, want its number whole", got)
	}
	if got := fitName(face, name, 1000); got != name {
		t.Errorf("a name with room is %q", got)
	}
}

func TestAFullStageCountsTheRest(t *testing.T) {
	l, ok := newLayout(split, testFlow())
	if !ok {
		t.Fatal("no layout")
	}
	room := places(l)
	var cards []protocol.FlowCard
	for i := range room + 3 {
		cards = append(cards, card(fmt.Sprint(i), "new"))
	}
	p := testPen(t, l)
	placed, hidden := p.arrange(testFlow(cards...))
	if len(placed) != room+3 || placed[room-1].hidden || !placed[room].hidden || hidden[0] != 3 {
		t.Errorf("a stage with %d places hides %v of %d cards, want 3", room, hidden, room+3)
	}
	if _, hidden := p.arrange(testFlow(cards[:room]...)); hidden[0] != 0 {
		t.Errorf("a stage that is just full hides %d", hidden[0])
	}
}

func TestAHiddenCardComesOutWhenThereIsRoom(t *testing.T) {
	l, _ := newLayout(split, testFlow())
	room := places(l)
	var cards []protocol.FlowCard
	for i := range room + 1 {
		cards = append(cards, card(fmt.Sprint(i), "new"))
	}
	last := cards[room].ID
	v := newTestView(t, testFlow(cards...))
	if v.cards[in("new", last)] != nil || v.notes[0].text != "+1 more" {
		t.Fatalf(
			"the last card shows, or the note is %q, want it hidden and 1",
			v.notes[0].text,
		)
	}
	now := time.Now()
	moved := append([]protocol.FlowCard{}, cards...)
	moved[0].Stage = "review"
	if err := v.Set(testFlow(moved...), "", now); err != nil {
		t.Fatal(err)
	}
	if s := v.cards[in("new", last)]; s == nil || s.at != slot(l, 0, room-1) ||
		s.fade.now != 0 || !v.Moving() || len(v.notes) != 0 {
		t.Fatalf(
			"the last card is %+v with notes %v, want it faded, in the last place",
			s,
			v.notes,
		)
	}
	step(t, v, now.Add(moveTime))
	if s := v.cards[in("new", last)]; s.at != slot(l, 0, room-1) || s.fade.now != 1 {
		t.Errorf(
			"the last card is at %v, faded to %v, want it in full in the last place",
			s.at,
			s.fade.now,
		)
	}
	// And back: it fades out where it is, and goes off the screen.
	now = now.Add(2 * moveTime)
	if err := v.Set(testFlow(cards...), "", now); err != nil {
		t.Fatal(err)
	}
	if s := v.cards[in("new", last)]; s == nil || !s.leaving || s.moving ||
		v.notes[0].text != "+1 more" {
		t.Fatalf("the last card is %+v, want it on its way out", s)
	}
	step(t, v, now.Add(moveTime))
	if v.cards[in("new", last)] != nil || v.Moving() {
		t.Error("the card that has no room is still on the screen")
	}
}

// Every card is inside the terminal and inside its stage, whatever the size.
func TestLayoutStaysInside(t *testing.T) {
	const stages = 7
	flow := protocol.Flow{Stages: make([]protocol.Stage, stages), Key: make([]protocol.KeyEntry, 1)}
	for _, cell := range []pixel.Cell{{W: 8, H: 16}, {W: 17, H: 36}} {
		for columns := 20; columns < 240; columns += 7 {
			for rows := 5; rows < 90; rows += 3 {
				l, ok := newLayout(Size{Columns: columns, Rows: rows, Cell: cell}, flow)
				if !ok {
					continue
				}
				for stage := range stages {
					if note := l.note(stage); note.y < l.laneTop(stage) ||
						note.y+noteH*l.scale > l.laneTop(stage)+l.laneH {
						t.Fatalf("%dx%d of %v: the note of stage %d is at %v",
							columns, rows, cell, stage, note)
					}
					last := slot(l, stage, places(l)-1)
					bottom := last.y + l.cardH
					if slot(l, stage, 0).y < l.laneTop(stage) ||
						bottom > l.laneTop(stage)+l.laneH ||
						l.laneTop(stages)+keyH*l.scale > l.height+0.001 ||
						last.x+l.minW > l.width {
						t.Fatalf(
							"%dx%d of %v: stage %d ends at %v",
							columns,
							rows,
							cell,
							stage,
							last,
						)
					}
				}
			}
		}
	}
}

func TestNoRoomToDraw(t *testing.T) {
	for name, size := range map[string]Size{
		"no cell size": {Columns: 86, Rows: 42},
		"too narrow":   {Columns: 25, Rows: 42, Cell: split.Cell},
		"too low":      {Columns: 86, Rows: 6, Cell: split.Cell},
	} {
		if _, err := NewView(size, testFlow(), ""); !errors.Is(err, ErrTooSmall) {
			t.Errorf("%s: NewView error = %v, want ErrTooSmall", name, err)
		}
	}
}

func TestText(t *testing.T) {
	failed := card("a", "review")
	failed.Note, failed.Color = "failed", protocol.ColorRed
	got := ansi.Strip(Text(testFlow(failed), "line 2: bad", 40, 8))
	want := strings.Join([]string{
		" PR FLOW  line 2: bad", "", " Opened 0", "", " Waiting on review 1",
		"   a  failed", "", " Merged 0",
	}, "\r\n")
	if got != want {
		t.Errorf("Text drew %q, want %q", got, want)
	}
	full := ansi.Strip(
		Text(testFlow(card("a", "new"), card("b", "new"), card("c", "new"), failed), "", 40, 10),
	)
	if want := " Opened 3  +1 more"; !strings.Contains(full, want) ||
		!strings.Contains(full, " Merged 0") {
		t.Errorf("Text drew %q, want %q and every stage", full, want)
	}
	if rows := strings.Count(Text(testFlow(failed), "", 40, 3), "\r\n") + 1; rows != 3 {
		t.Errorf("Text drew %d rows on a terminal of 3", rows)
	}
}

func step(t *testing.T, v *View, now time.Time) {
	t.Helper()
	if err := v.Step(now); err != nil {
		t.Fatal(err)
	}
}

func TestACardThatComesBackWhileItFades(t *testing.T) {
	l, _ := newLayout(split, testFlow())
	room := places(l)
	var cards []protocol.FlowCard
	for i := range room {
		cards = append(cards, card(fmt.Sprint(i), "new"))
	}
	last := cards[room-1].ID
	v := newTestView(t, testFlow(cards...))
	now := time.Now()
	more := append([]protocol.FlowCard{card("first", "new")}, cards...)
	if err := v.Set(testFlow(more...), "", now); err != nil {
		t.Fatal(err)
	}
	now = now.Add(fadeTime / 2)
	step(t, v, now)
	if s := v.cards[in("new", last)]; s.fade.now <= 0 || s.fade.now >= 1 {
		t.Fatalf("half way the card is faded to %v", s.fade.now)
	}
	if err := v.Set(testFlow(cards...), "", now); err != nil {
		t.Fatal(err)
	}
	step(t, v, now.Add(moveTime))
	if s := v.cards[in("new", last)]; s == nil || s.fade.now != 1 || s.leaving || v.Moving() {
		t.Errorf("the card that came back is %+v, want it in full and at rest", s)
	}
}
