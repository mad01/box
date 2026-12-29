package listview

import tea "charm.land/bubbletea/v2"

// mouseMode asks for the mouse while the cards are pictures. A list of text
// leaves it to the terminal, which selects text with it.
func (m *Model) mouseMode() tea.MouseMode {
	if m.pen == nil {
		return tea.MouseModeNone
	}
	return tea.MouseModeCellMotion
}

// click puts the cursor on the card at a cell of the screen, if one is there.
func (m *Model) click(mouse tea.Mouse) {
	if mouse.Button != tea.MouseLeft {
		return
	}
	if i, ok := m.cardAt(mouse.X, mouse.Y); ok {
		m.store.MoveCursor(i - m.store.Cursor())
	}
}

// wheel moves the cursor a grid row for each step of the wheel, as a terminal
// that keeps the mouse to itself does with the arrow keys.
func (m *Model) wheel(mouse tea.Mouse) {
	switch mouse.Button {
	case tea.MouseWheelUp:
		m.moveRows(-1)
	case tea.MouseWheelDown:
		m.moveRows(1)
	}
}

// cardAt returns the index of the card at a cell of the screen. The space below
// a card counts as part of it.
func (m *Model) cardAt(x, y int) (i int, ok bool) {
	g := m.grid()
	y -= headerRows + m.margin()
	if m.pen == nil || g.rows() == 0 || x < 0 || y < 0 || y >= m.bodyHeight() {
		return 0, false
	}
	if g.table != nil {
		return m.panelCardAt(g, y)
	}
	for r, row := m.top, 0; r < g.rows() && !m.leftOut(g, r); r++ {
		row += g.style.Rows(g.height(r)) + g.style.Gap()
		if y >= row {
			continue
		}
		first, end := g.bounds(r)
		i = first + x/(g.cellWidth+columnGap)
		return i, i < end
	}
	return 0, false
}
