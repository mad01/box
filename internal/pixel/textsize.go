package pixel

import (
	"fmt"
	"strconv"
)

// TextSize is the size of text in images, in percent of the size the text of the
// terminal has. The zero value is 100 percent.
type TextSize int

const (
	minTextSize = 50
	maxTextSize = 150
	// lineHeight is how much higher a cell is than its text in most terminals,
	// which do not tell the size of their font.
	lineHeight = 1.2
)

// ClampTextSize returns percent as a TextSize, or the nearest one there is. Zero
// stays the usual size.
func ClampTextSize(percent int) TextSize {
	if percent == 0 {
		return 0
	}
	return TextSize(min(max(percent, minTextSize), maxTextSize))
}

// In returns the size of the text in pixels, on a terminal with cells like cell.
func (t TextSize) In(cell Cell) float64 {
	return cell.H / lineHeight * float64(t.percent()) / 100
}

func (t TextSize) percent() int {
	if t == 0 {
		return 100
	}
	return int(t)
}

// String, Set and Type make it a flag's value.
func (t *TextSize) String() string { return strconv.Itoa(t.percent()) }

func (t *TextSize) Set(s string) error {
	n, err := strconv.Atoi(s)
	if err != nil || n < minTextSize || n > maxTextSize {
		return fmt.Errorf("want a percentage from %d to %d", minTextSize, maxTextSize)
	}
	*t = TextSize(n)
	return nil
}

func (t *TextSize) Type() string { return "int" }
