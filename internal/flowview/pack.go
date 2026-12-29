package flowview

// want is the width a card needs to show all that is on it, and to show its name
// alone.
type want struct{ whole, name float64 }

// spot is where a card goes among the cards of its stage.
type spot struct {
	x     float64 // from the left of the stage's cards
	row   int
	width float64
}

// packStep is how much narrower the widest cards of a full stage get at a time,
// times the size of their text.
const packStep = 0.5

// pack places the cards of a stage in rows. While they do not all fit, the widest
// ones get narrower, down to minW. The ones that have no room even then get no spot.
func (l layout) pack(wants []want) []spot {
	for most := l.maxW; ; most = max(most-packStep*l.text, l.minW) {
		spots := l.fill(wants, most)
		if len(spots) == len(wants) || most <= l.minW {
			return spots
		}
	}
}

// widthOf returns the width of a card that may be no wider than most.
func (l layout) widthOf(card want, most float64) float64 {
	width := card.whole
	if width > most && most < l.maxW {
		width = card.name // it shows no note
	}
	return min(max(width, l.minW), most)
}

// fill places cards no wider than most in rows, until there is no row left.
func (l layout) fill(wants []want, most float64) []spot {
	spots := make([]spot, 0, len(wants))
	x, row := 0.0, 0
	for _, card := range wants {
		width := l.widthOf(card, most)
		if x > 0 && x+width > l.room {
			x, row = 0, row+1
		}
		if row >= l.rows {
			break
		}
		spots = append(spots, spot{x: x, row: row, width: width})
		x += width + cardGapX*l.scale
	}
	return spots
}
