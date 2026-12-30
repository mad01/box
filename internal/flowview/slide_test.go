package flowview

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/mad01/box/internal/protocol"
)

// A card that comes into a stage pushes the ones that are there or on their way
// there. Those keep their speed, so a busy flow still moves.
func TestACardArrivesWhileOthersPushIt(t *testing.T) {
	const (
		pushes = 5
		gap    = moveTime / 4
	)
	v := newTestView(t, testFlow(card("a", "new")))
	from, to := slot(v.pen.layout, 0, 0), slot(v.pen.layout, 1, 0)
	now := time.Now()
	cards := []protocol.FlowCard{card("a", "review")}
	set(t, v, cards, now)
	for n := range pushes {
		now = now.Add(gap)
		step(t, v, now)
		cards = append([]protocol.FlowCard{card(fmt.Sprint(n), "review")}, cards...)
		set(t, v, cards, now)
	}
	at := v.cards[in("review", "a")].at
	if part := (at.y - from.y) / (to.y - from.y); part < 0.75 {
		t.Errorf("after %v the card is %.0f%% of its way down, want most of it",
			pushes*gap, 100*part)
	}
	step(t, v, now.Add(moveTime))
	want := slot(v.pen.layout, 1, pushes)
	if at := v.cards[in("review", "a")].at; at != want || v.Moving() {
		t.Errorf("at the end the card is at %v, want %v at rest", at, want)
	}
}

func TestANewTargetDoesNotStopASlide(t *testing.T) {
	const tick = moveTime / 100
	start := time.Now()
	half := start.Add(moveTime / 2)
	first := slide{to: point{x: 100, y: 200}, start: start}
	before, _ := first.at(half.Add(-tick))
	at, _ := first.at(half)
	second := first.turn(point{x: 300, y: 200}, half)
	if got, _ := second.at(half); got != at {
		t.Errorf("the turn moved the card from %v to %v", at, got)
	}
	after, _ := second.at(half.Add(tick))
	was, is := at.y-before.y, after.y-at.y
	if math.Abs(is-was) > 0.1*was {
		t.Errorf("the card made %.2f in the tick before the turn and %.2f after it, want about the same",
			was, is)
	}
}

func TestASlideStaysBetweenItsEnds(t *testing.T) {
	const ticks = 100
	start := time.Now()
	s := slide{to: point{x: 100, y: 200}, start: start}
	last := point{}
	for n := range ticks + 1 {
		at, _ := s.at(start.Add(moveTime * time.Duration(n) / ticks))
		if at.x < last.x || at.y < last.y || at.x > s.to.x || at.y > s.to.y {
			t.Fatalf("at tick %d the card is at %v after %v, want it on its way to %v",
				n, at, last, s.to)
		}
		last = at
	}
	if last != s.to {
		t.Errorf("the slide ends at %v, want %v", last, s.to)
	}
}

func set(t *testing.T, v *View, cards []protocol.FlowCard, now time.Time) {
	t.Helper()
	if err := v.Set(testFlow(cards...), "", now); err != nil {
		t.Fatal(err)
	}
}
