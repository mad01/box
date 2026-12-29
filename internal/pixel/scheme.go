package pixel

import (
	"bytes"
	"fmt"
	"image/color"
	"math"
)

// Scheme says whether a terminal has light text on dark or dark on light.
type Scheme int

const (
	// Dark is also what a terminal that does not say gets.
	Dark Scheme = iota
	Light
)

const (
	// WatchScheme asks a terminal for its Scheme, and to say so when it changes.
	WatchScheme = "\x1b[?996n\x1b[?2031h"
	// UnwatchScheme ends that.
	UnwatchScheme = "\x1b[?2031l"
)

// The reports of a terminal's scheme.
var (
	darkReport  = []byte("\x1b[?997;1n")
	lightReport = []byte("\x1b[?997;2n")
)

// SchemeIn returns the last scheme a terminal said it has in input. ok is false
// when it said none.
func SchemeIn(input []byte) (s Scheme, ok bool) {
	dark, light := bytes.LastIndex(input, darkReport), bytes.LastIndex(input, lightReport)
	if light > dark {
		return Light, true
	}
	return Dark, dark >= 0
}

// readable is the least contrast of text, as the Web Content Accessibility
// Guidelines have it.
const readable = 4.5

// Darken returns hex, made darker until it reads well on the light color
// ground. The hue stays.
func Darken(hex, ground string) string {
	c, ok := Hex(hex, math.MaxUint8).(color.NRGBA)
	if !ok {
		return hex
	}
	const step = 0.97
	for by := 1.0; by > 0.01; by *= step {
		part := func(v uint8) uint8 { return uint8(float64(v) * by) }
		darker := fmt.Sprintf("#%02x%02x%02x", part(c.R), part(c.G), part(c.B))
		if Contrast(darker, ground) >= readable {
			return darker
		}
	}
	return "#000000"
}

// Contrast returns how far apart two colors are, from 1 to 21.
func Contrast(a, b string) float64 {
	const flare = 0.05
	x, y := luminance(a)+flare, luminance(b)+flare
	return max(x, y) / min(x, y)
}

func luminance(hex string) float64 {
	c, ok := Hex(hex, math.MaxUint8).(color.NRGBA)
	if !ok {
		return 0
	}
	part := func(v uint8) float64 {
		s := float64(v) / math.MaxUint8
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*part(c.R) + 0.7152*part(c.G) + 0.0722*part(c.B)
}
