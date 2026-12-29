package listview

import (
	"fmt"
	"math"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mad01/box/internal/input"
	"github.com/mad01/box/internal/protocol"
)

// panelCards returns a snapshot with a group for each number, of that many
// cards.
func panelCards(groups ...int) string {
	var cards []string
	for g, n := range groups {
		for i := range n {
			id := fmt.Sprintf("%c%d", 'a'+g, i)
			cards = append(cards, fmt.Sprintf(
				`{"id":%q,"group":"GROUP %c","lines":[%q],"row":[%q,"title of %s","2d"]}`, id, 'A'+g, id, id, id))
		}
	}
	return `{"type":"snapshot","cards":[` + strings.Join(cards, ",") + `]}`
}

func TestPanelsHaveTheirTitleAndCount(t *testing.T) {
	m := modelOf(t, panelCards(3, 1), 28)
	rows := strings.Split(ansi.Strip(m.View().Content), "\n")
	pictures := m.Pictures()
	want := []struct {
		id          string
		top         float64
		first, last bool
	}{{"a0", 3.5, true, false}, {"a1", 5, false, false}, {"a2", 6.5, false, true}, {"b0", 10.5, true, true}}
	if len(pictures) != len(want) {
		t.Fatalf("got %d pictures, want %d", len(pictures), len(want))
	}
	for i, w := range want {
		p := pictures[i]
		if p.ID != w.id || p.Top != w.top || p.First != w.first || p.Last != w.last {
			t.Errorf("picture %d = %s at %v, first %v, last %v; want %+v", i, p.ID, p.Top, p.First, p.Last, w)
		}
		if row := rows[int(math.Ceil(p.Top))]; !strings.Contains(row, "title of "+w.id) {
			t.Errorf("under %s is %q, want its text", w.id, row)
		}
	}
	if strings.TrimRight(rows[2], " ") != "GROUP A 3" || strings.TrimRight(rows[9], " ") != "GROUP B 1" {
		t.Errorf("the titles are %q and %q, want each group with its count", rows[2], rows[9])
	}
}

func TestPanelsStayWholeAndKeepTheCursorOnScreen(t *testing.T) {
	const cards = 12
	for height := 7; height < 30; height++ {
		m := modelOf(t, panelCards(5, 4, 3), height)
		for i := range cards {
			seen := false
			for _, p := range m.Pictures() {
				seen = seen || p.Cursor
				if p.Top+p.Rows > float64(height-1) {
					t.Errorf("height %d: %s ends at %v, over the footer", height, p.ID, p.Top+p.Rows)
				}
			}
			if !seen {
				t.Errorf("height %d: the card %d has the cursor and is not on screen", height, i)
			}
			m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		}
	}
}

func TestAClickOnAPanel(t *testing.T) {
	m := modelOf(t, panelCards(3, 2), 28)
	for _, p := range m.Pictures() {
		m.Update(tea.MouseClickMsg{X: 5, Y: int(math.Ceil(p.Top)), Button: tea.MouseLeft})
		if id, _ := m.CursorID(); id != p.ID {
			t.Errorf("a click on %s puts the cursor on %s", p.ID, id)
		}
	}
	before, _ := m.CursorID()
	m.Update(tea.MouseClickMsg{X: 5, Y: 2, Button: tea.MouseLeft})
	if id, _ := m.CursorID(); id != before {
		t.Errorf("a click on a title moves the cursor to %s", id)
	}
}

func TestAnEmptyListSaysSo(t *testing.T) {
	const plain = `{"type":"snapshot","cards":[{"id":"a","lines":["no row"]}]}`
	tests := []struct {
		name     string
		messages []string
		want     string
	}{
		{"before the first snapshot", []string{`{"type":"header","text":"H"}`}, "waiting for cards"},
		{"an empty snapshot", []string{`{"type":"snapshot","cards":[]}`}, "no cards"},
		{"with its own text", []string{`{"type":"snapshot","cards":[],"empty":"nothing to review"}`}, "nothing to review"},
		{"after panels", []string{panelCards(1), `{"type":"snapshot","cards":[]}`}, "no cards"},
		{"after cards with a gutter", []string{plain, `{"type":"snapshot","cards":[]}`}, "  no cards"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := modelOf(t, tt.messages[0], 12)
			for _, message := range tt.messages[1:] {
				msg, err := protocol.Decode([]byte(message))
				m.Update(input.LineMsg{Line: 2, Message: msg, Err: err})
			}
			rows := strings.Split(ansi.Strip(m.View().Content), "\n")
			if got := strings.TrimRight(rows[headerRows+m.margin()], " "); got != tt.want {
				t.Errorf("the body starts with %q, want %q", got, tt.want)
			}
		})
	}
}
