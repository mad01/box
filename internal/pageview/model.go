package pageview

import (
	"fmt"
	"math"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/mad01/box/internal/picture"
	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
	"github.com/mad01/box/internal/render"
)

const (
	// maxColumns keeps a line easy to read on a wide screen.
	maxColumns = 160
	// boxGap is the columns between two boxes side by side.
	boxGap = 1
	// boxSpace is what a picture leaves of its last row, before the next box.
	boxSpace = 0.35
	// boxLead is the space in a picture above its first line and below its last.
	boxLead = 0.5
	// besides is what the border and the padding of a box of text take.
	besides = 4
	// plainEdge is the border of a box of text that has no color for it.
	plainEdge = "#6b7394"
)

// Config is what a page shows and which keys leave it.
type Config struct {
	Parts []Part
	// Keys are the letters that end the page. Pressed then has the one it was.
	Keys string
	// Footer is the last row, which tells the keys. It is dim, unless it has
	// escape sequences of its own.
	Footer string
	// TextSize is the size of the text in the pictures.
	TextSize pixel.TextSize
}

// Model is a page on the screen. Construct with New.
type Model struct {
	cfg     Config
	pen     *picture.Pen // nil while the boxes are text
	cells   render.Cells
	width   int
	height  int
	top     int // the first row on screen
	pressed string
	// The page laid out for the width: its rows of text, and its boxes.
	rows  []string
	boxes []box
}

// box is a Part with a box in its place on the page.
type box struct {
	column, columns int
	row, rows       int
	lines           []protocol.Line
	edge            protocol.HexColor
}

// New returns a page that waits for its first WindowSizeMsg.
func New(cfg Config) *Model { return &Model{cfg: cfg} }

// Pressed returns the key that ended the page, empty for none.
func (m *Model) Pressed() string { return m.pressed }

func (m *Model) Init() tea.Cmd { return nil }

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
	case tea.ModeReportMsg:
		m.cells = m.cells.Report(msg.Mode, msg.Value)
		m.layout()
	case tea.KeyPressMsg:
		return m, m.key(msg)
	}
	return m, nil
}

func (m *Model) key(k tea.KeyPressMsg) tea.Cmd {
	stroke, page := k.Keystroke(), m.bodyHeight()
	if stroke == "ctrl+c" {
		return tea.Interrupt
	}
	if len(k.Text) == 1 && strings.Contains(m.cfg.Keys, k.Text) {
		m.pressed = k.Text
		return tea.Quit
	}
	switch stroke {
	case "j", "down", "enter":
		m.scrollTo(m.top + 1)
	case "k", "up":
		m.scrollTo(m.top - 1)
	case "space", "f", "pgdown":
		m.scrollTo(m.top + page)
	case "b", "pgup":
		m.scrollTo(m.top - page)
	case "u":
		m.scrollTo(m.top - page/2)
	case "g", "home":
		m.scrollTo(0)
	case "G", "shift+g", "end":
		m.scrollTo(len(m.rows))
	}
	return nil
}

func (m *Model) bodyHeight() int { return max(m.height-1, 0) }

func (m *Model) scrollTo(row int) {
	m.top = max(0, min(row, len(m.rows)-m.bodyHeight()))
}

// WantsPictures says that a page is pictures wherever it can be.
func (m *Model) WantsPictures() bool { return true }

// TextSize returns Config.TextSize.
func (m *Model) TextSize() pixel.TextSize { return m.cfg.TextSize }

// SetPen has the boxes laid out for the pictures pen draws, or as text with a
// nil pen.
func (m *Model) SetPen(pen *picture.Pen) {
	m.pen = pen
	m.layout()
}

// Pictures returns the boxes on screen, over the text View draws.
func (m *Model) Pictures() []picture.Picture {
	if m.pen == nil {
		return nil
	}
	var all []picture.Picture
	for i, b := range m.boxes {
		if b.row >= m.top+m.bodyHeight() || b.row+b.rows <= m.top {
			continue
		}
		all = append(all, picture.Picture{
			ID: fmt.Sprint(i), Pen: m.pen, Column: b.column, Top: float64(b.row - m.top),
			To: float64(m.bodyHeight()),
			Look: picture.Look{
				Columns: b.columns, Rows: float64(b.rows) - boxSpace, Lead: boxLead,
				Shape: picture.ShapePage,
				Lines: b.lines, Edge: b.edge,
			},
		})
	}
	return all
}

// layout wraps the parts for the width and puts them below each other, and
// boxes beside each other where their shares allow it.
func (m *Model) layout() {
	m.rows, m.boxes = nil, nil
	width := min(m.width, maxColumns)
	if width <= besides {
		return
	}
	for i := 0; i < len(m.cfg.Parts); {
		part := m.cfg.Parts[i]
		if !part.Box {
			m.text(part, width)
			i++
			continue
		}
		n, sum := 1, part.Share
		for i+n < len(m.cfg.Parts) {
			next := m.cfg.Parts[i+n]
			if !next.Box || sum+next.Share > 1.001 {
				break
			}
			sum += next.Share
			n++
		}
		if m.pen != nil && i > 0 && !m.cfg.Parts[i-1].Box {
			m.rows = append(m.rows, "") // a picture is larger than its text
		}
		m.boxRow(m.cfg.Parts[i:i+n], width)
		i += n
	}
	m.scrollTo(m.top)
}

func (m *Model) text(part Part, width int) {
	for _, l := range part.Lines {
		for _, row := range m.wrapCells(l, width) {
			m.rows = append(m.rows, m.cells.Line(row, protocol.ColorDefault, width))
		}
	}
}

// boxRow puts boxes beside each other, all as high as the highest.
func (m *Model) boxRow(parts []Part, width int) {
	var row []box
	column, share, high := 0, 0.0, 0
	for _, p := range parts {
		share += p.Share
		end := int(math.Round(share * float64(width)))
		b := box{column: column, columns: end - column, row: len(m.rows), edge: p.Edge}
		if end < width {
			b.columns -= boxGap
		}
		b.lines = m.boxLines(p, b.columns)
		column, high = end, max(high, m.boxHeight(b.lines))
		row = append(row, b)
	}
	drawn := make([]string, high)
	for i := range row {
		row[i].rows = high
		for k, cells := range m.boxCells(row[i]) {
			drawn[k] = m.cells.Pad(drawn[k], row[i].column) + cells
		}
	}
	m.rows, m.boxes = append(m.rows, drawn...), append(m.boxes, row...)
}

// boxLines wraps the lines of a part for a box as wide as columns.
func (m *Model) boxLines(p Part, columns int) []protocol.Line {
	var lines []protocol.Line
	for _, l := range p.Lines {
		switch {
		case m.pen != nil:
			lines = append(lines, m.pen.WrapPage(l, columns, hang(l))...)
		case l.Text() == picture.RuleText:
			rule := l[0]
			rule.Text = strings.Repeat(rule.Text, max(columns-besides, 0))
			lines = append(lines, protocol.Line{rule})
		default:
			lines = append(lines, m.wrapCells(l, columns-besides)...)
		}
	}
	return lines
}

// boxHeight returns the rows a box with lines takes, the space or the border
// around them included.
func (m *Model) boxHeight(lines []protocol.Line) int {
	if m.pen == nil {
		return len(lines) + 2
	}
	high := 2*boxLead + boxSpace
	for _, l := range lines {
		high += picture.LineRows(l)
	}
	return int(math.Ceil(high))
}

// boxCells draws a box as text. Under a picture that is its lines alone.
func (m *Model) boxCells(b box) []string {
	inner := max(b.columns-besides, 0)
	lines := make([]string, b.rows)
	n := 0
	for _, l := range b.lines {
		if m.pen != nil && l.Text() == "" {
			continue // less than a row there
		}
		lines[n] = m.cells.Line(l, protocol.ColorDefault, inner)
		if m.pen != nil {
			// A sign wider than its cell would show beside the picture.
			lines[n] = strings.Repeat(" ", besides/2) + lines[n]
		}
		n++
	}
	if m.pen != nil {
		return lines
	}
	color := b.edge
	if color == "" {
		color = plainEdge
	}
	edge := lipgloss.NewStyle().Foreground(lipgloss.Color(string(color)))
	line := strings.Repeat("─", max(b.columns-2, 0))
	out := []string{edge.Render("╭" + line + "╮")}
	for _, l := range lines[:b.rows-2] {
		out = append(out, edge.Render("│")+" "+m.cells.Pad(l, inner)+" "+edge.Render("│"))
	}
	return append(out, edge.Render("╰"+line+"╯"))
}

func (m *Model) wrapCells(l protocol.Line, width int) []protocol.Line {
	rows := picture.Wrap(l, hang(l), picture.Ruler{
		Room: float64(width), Column: 1,
		Width: func(s protocol.Span) float64 { return float64(m.cells.Width(s.Text)) },
	})
	for i, row := range rows {
		rows[i] = m.spaced(row, width)
	}
	return rows
}

// spaced returns l with spaces in place of its tabs, and before the text that
// goes to the right end of width cells.
func (m *Model) spaced(l protocol.Line, width int) protocol.Line {
	var out protocol.Line
	atRight := false
	for i, s := range l {
		used := m.cells.Width(out.Text())
		at := s.Tab
		if s.Right && !atRight {
			at, atRight = width-m.cells.Width(l[i:].Text()), true
		}
		if at > used {
			blank := protocol.Span{Text: strings.Repeat(" ", at-used), Color: protocol.ColorDefault}
			out = append(out, blank)
		}
		out = append(out, s)
	}
	return out
}

func (m *Model) View() tea.View {
	rows := make([]string, m.bodyHeight())
	copy(rows, m.rows[min(m.top, len(m.rows)):])
	more := ""
	if m.top+m.bodyHeight() < len(m.rows) {
		more = "  (more below)"
	}
	footer := m.cfg.Footer + render.Paint(more, protocol.ColorDim, false)
	if !strings.Contains(m.cfg.Footer, "\x1b") {
		footer = render.Paint(m.cfg.Footer+more, protocol.ColorDim, false)
	}
	v := tea.NewView(strings.Join(append(rows, m.cells.Cut(footer, m.width)), "\n"))
	v.AltScreen = true
	return v
}
