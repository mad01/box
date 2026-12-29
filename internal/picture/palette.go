package picture

import (
	"github.com/mad01/box/internal/pixel"
	"github.com/mad01/box/internal/protocol"
)

// palette is the colors of pictures. An image has no share in the terminal's
// theme, so there is one for each scheme.
type palette struct {
	scheme pixel.Scheme
	// A card, and the one under the cursor.
	fill, fillCursor, edge string
	// A panel, its row under the cursor, and the line between two rows.
	panel, row, divider string
	cursor, mark        string
	onBadge             string // text on a full badge
	hues                map[protocol.Color]string
}

var dark = palette{
	scheme: pixel.Dark,
	fill:   "#363949", fillCursor: "#4b5170", edge: "#6b7394",
	panel: "#313443", row: "#4a4f6c", divider: "#444860",
	cursor: "#8be9fd", mark: "#50fa7b", onBadge: "#21222c",
	hues: map[protocol.Color]string{
		protocol.ColorDefault: "#f8f8f2",
		protocol.ColorRed:     "#ff5555",
		protocol.ColorGreen:   "#50fa7b",
		protocol.ColorYellow:  "#f1c26b",
		protocol.ColorBlue:    "#82aaff",
		protocol.ColorMagenta: "#ff79c6",
		protocol.ColorCyan:    "#8be9fd",
		protocol.ColorWhite:   "#ffffff",
		protocol.ColorDim:     "#a3a9c2",
	},
}

var light = palette{
	scheme: pixel.Light,
	fill:   "#ebe4d3", fillCursor: "#dbd1b9", edge: "#a79f8c",
	panel: "#ebe4d3", row: "#dbd1b9", divider: "#d5ccb8",
	cursor: "#185c65", mark: "#2f6627", onBadge: "#ffffff",
	hues: map[protocol.Color]string{
		protocol.ColorDefault: "#2b2a27",
		protocol.ColorRed:     "#a8211a",
		protocol.ColorGreen:   "#2f6627",
		protocol.ColorYellow:  "#7a4f00",
		protocol.ColorBlue:    "#2955a3",
		protocol.ColorMagenta: "#952c72",
		protocol.ColorCyan:    "#185c65",
		protocol.ColorWhite:   "#000000",
		protocol.ColorDim:     "#5e594d",
	},
}

func paletteOf(s pixel.Scheme) palette {
	if s == pixel.Light {
		return light
	}
	return dark
}

// edgeOf returns the color of an edge a card or a page asks for. The producer
// does not know the scheme, so a light one gets it darker.
func (p palette) edgeOf(c protocol.HexColor) string {
	if p.scheme == pixel.Light {
		return pixel.Darken(string(c), p.panel)
	}
	return string(c)
}
