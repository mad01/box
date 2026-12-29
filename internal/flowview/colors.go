package flowview

import (
	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
)

// colors are the ones of a flow, for one scheme.
type colors struct {
	lane, card, text string
	dim              string // what is less important: the note of a stage
	outline          string // keeps cards apart that slide over each other
	// states has the color of a card's dot and note, by the name a producer
	// sends. A name that is missing gets the color of the text.
	states map[protocol.Color]string
}

var dark = colors{
	lane: "#33364a", card: "#4a4f68", text: "#f8f8f2", dim: "#a3a9c2", outline: "#282a36",
	states: map[protocol.Color]string{
		protocol.ColorRed:     "#ff9292",
		protocol.ColorYellow:  "#f1c26b",
		protocol.ColorBlue:    "#a6c3ff",
		protocol.ColorGreen:   "#8fdca2",
		protocol.ColorMagenta: "#d3baff",
		protocol.ColorCyan:    "#8be9fd",
		protocol.ColorDim:     "#c0c5d9",
	},
}

var light = colors{
	lane: "#ebe4d3", card: "#fffdf7", text: "#2b2a27", dim: "#5e594d", outline: "#c9bfa8",
	states: map[protocol.Color]string{
		protocol.ColorRed:     "#a8211a",
		protocol.ColorYellow:  "#8a5600",
		protocol.ColorBlue:    "#2955a3",
		protocol.ColorGreen:   "#2f6627",
		protocol.ColorMagenta: "#6c3fb0",
		protocol.ColorCyan:    "#185c65",
		protocol.ColorDim:     "#6f6858",
	},
}

func colorsOf(s pixel.Scheme) colors {
	if s == pixel.Light {
		return light
	}
	return dark
}

func (c colors) state(name protocol.Color) string {
	if hex, ok := c.states[name]; ok {
		return hex
	}
	return c.text
}
