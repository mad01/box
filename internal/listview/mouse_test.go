package listview

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestClickPutsTheCursorOnTheCard(t *testing.T) {
	m := pictureModel(t, 28)
	for _, tt := range []struct {
		name string
		y    int
		want string
	}{
		{"the header", 0, "a"},
		{"the second card", 6, "b"},
		{"the space below the third", 11, "c"},
		{"below the last", 20, "c"},
		{"the first card", 2, "a"},
	} {
		m.Update(tea.MouseClickMsg{X: 40, Y: tt.y, Button: tea.MouseLeft})
		if got := m.store.VisibleCard(m.store.Cursor()).ID; got != tt.want {
			t.Errorf("after a click on %s the cursor is on %s, want %s", tt.name, got, tt.want)
		}
	}
	m.Update(tea.MouseClickMsg{X: 40, Y: 6, Button: tea.MouseRight})
	if got := m.store.Cursor(); got != 0 {
		t.Errorf("a right click moved the cursor to %d", got)
	}
}

func TestClickAfterScrolling(t *testing.T) {
	m := pictureModel(t, 9)
	for range 3 {
		m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	}
	if got := m.store.Cursor(); got != 3 {
		t.Fatalf("three steps of the wheel put the cursor on %d, want 3", got)
	}
	first := m.Pictures()[0]
	m.Update(tea.MouseClickMsg{X: 1, Y: 2, Button: tea.MouseLeft})
	if got := m.store.VisibleCard(m.store.Cursor()).ID; got != first.ID {
		t.Errorf("a click on the first picture, %s, put the cursor on %s", first.ID, got)
	}
}

func TestTextListLeavesTheMouse(t *testing.T) {
	m := pictureModel(t, 28)
	if m.View().MouseMode == tea.MouseModeNone {
		t.Error("a list of pictures does not ask for the mouse")
	}
	m.SetPen(nil)
	if m.View().MouseMode != tea.MouseModeNone {
		t.Error("a list of text asks for the mouse")
	}
}
