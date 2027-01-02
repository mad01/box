package flowview

import (
	"strings"
	"testing"
	"time"

	"github.com/mad01/box/internal/protocol"
)

func packLayout() layout {
	return layout{scale: 1, text: 10, minW: 70, maxW: 180, room: 412, rows: 2}
}

func TestPack(t *testing.T) {
	const gap = cardGapX
	for name, test := range map[string]struct {
		wants  []want
		widths []float64
		rows   []int
	}{
		"each as wide as it wants": {
			[]want{{100, 50}, {150, 90}, {120, 60}}, []float64{100, 150, 120}, []int{0, 0, 0},
		},
		"no less than the least": {[]want{{20, 10}}, []float64{70}, []int{0}},
		"no more than the most":  {[]want{{500, 300}}, []float64{180}, []int{0}},
		"the wide ones drop their note first": {
			[]want{{80, 70}, {180, 110}, {180, 110}, {180, 110}, {180, 110}},
			[]float64{80, 110, 110, 110, 110},
			[]int{0, 0, 0, 1, 1},
		},
		"then their name gets shorter": {
			[]want{{180, 175}, {180, 175}, {180, 175}, {180, 175}, {180, 175}, {180, 175}},
			[]float64{125, 125, 125, 125, 125, 125},
			[]int{0, 0, 0, 1, 1, 1},
		},
		"the rest gets no spot": {
			make([]want, 20),
			[]float64{70, 70, 70, 70, 70, 70, 70, 70, 70, 70},
			[]int{0, 0, 0, 0, 0, 1, 1, 1, 1, 1},
		},
		"a stage without box is empty": {nil, nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			spots := packLayout().pack(test.wants)
			if len(spots) != len(test.widths) {
				t.Fatalf("pack placed %d cards %v, want %d", len(spots), spots, len(test.widths))
			}
			for i, s := range spots {
				if s.width != test.widths[i] || s.row != test.rows[i] {
					t.Errorf("card %d is %+v, want width %v in row %d", i, s, test.widths[i], test.rows[i])
				}
				if i > 0 && s.row == spots[i-1].row && s.x != spots[i-1].x+spots[i-1].width+gap {
					t.Errorf("card %d is at %v, want it %d after the one before", i, s.x, gap)
				}
			}
		})
	}
}

func TestTheNoteOfACard(t *testing.T) {
	l, _ := newLayout(split, testFlow())
	p := testPen(t, l)
	c := protocol.FlowCard{Name: "tools#77", Note: "conflicts"}
	if got := p.noteFor(c, p.wants(c).whole); got != c.Note {
		t.Errorf("at the width it wants the note is %q, want it whole", got)
	}
	if got := p.noteFor(c, p.wants(c).name); got != "" {
		t.Errorf("at the width of its name the note is %q, want none", got)
	}
	c.Note = strings.Repeat("a long note ", 9)
	if got := p.noteFor(c, p.maxW); !strings.HasSuffix(got, "…") {
		t.Errorf("at the most width a long note is %q, want it cut", got)
	}
}

func TestACardGetsNarrowerWhenItsStageFills(t *testing.T) {
	long := func(id string) protocol.FlowCard {
		return protocol.FlowCard{ID: id, Stage: "new", Name: "code-search-local#" + id, Note: "writing"}
	}
	v := newTestView(t, testFlow(long("1")))
	wide := v.cards[in("new", "1")].width
	var cards []protocol.FlowCard
	for n := range places(v.pen.layout) {
		cards = append(cards, long(string(rune('1'+n))))
	}
	if err := v.Set(testFlow(cards...), "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := v.cards[in("new", "1")].width; got >= wide {
		t.Errorf("in a full stage the card is %v wide, want less than %v", got, wide)
	}
	if got := v.notes[0].text; got != "" {
		t.Errorf("the note says %q, want every card shown", got)
	}
}
