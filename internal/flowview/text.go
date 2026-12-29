package flowview

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/mad01/box/internal/protocol"
	"github.com/mad01/box/internal/render"
)

const (
	styleReset = "\x1b[0m"
	styleTitle = "\x1b[1;36m"
	styleStage = "\x1b[1m"
	styleAlert = "\x1b[1;31m"
	styleDim   = "\x1b[2m"
)

// moreText counts the cards a stage has no room for.
func moreText(hidden int) string { return fmt.Sprintf("+%d more", hidden) }

// stageRows is what Text takes for a stage on top of its cards: a blank row and
// its title.
const stageRows = 2

// mostCards returns the most cards each stage may show for all of them to fit in
// rows, given how many each has.
func mostCards(counts []int, rows int) int {
	most := 0
	for {
		used, cut := 0, false
		for _, n := range counts {
			used += min(n, most+1)
			cut = cut || n > most
		}
		if !cut || used > rows {
			return most
		}
		most++
	}
}

// header is the first row: the title, and in red what is wrong.
func header(title, problem string, columns int) string {
	row := styleTitle + title + styleReset
	if problem != "" {
		row += "  " + styleAlert + protocol.Sanitize(problem) + styleReset
	}
	return ansi.Truncate(row, columns, "…") + styleReset
}

// Text draws flow in cells: a row for each stage, and one for each card under
// it, as many as fit. It clears the screen first.
func Text(flow protocol.Flow, problem string, columns, rows int) string {
	lines := []string{" " + header(flow.Title, problem, columns-1)}
	cards, counts := make([][]string, len(flow.Stages)), make([]int, len(flow.Stages))
	for i, stage := range flow.Stages {
		for _, c := range cardsIn(flow, stage.ID) {
			cards[i] = append(cards[i], textCard(c))
			counts[i]++
		}
	}
	most := mostCards(counts, rows-1-stageRows*len(flow.Stages))
	for i, stage := range flow.Stages {
		title := fmt.Sprintf(
			" %s%s%s %s%d",
			styleStage,
			stage.Title,
			styleReset,
			styleDim,
			counts[i],
		)
		if hidden := counts[i] - most; hidden > 0 {
			title += "  " + moreText(hidden)
		}
		lines = append(lines, "", title+styleReset)
		lines = append(lines, cards[i][:min(most, counts[i])]...)
	}
	lines = lines[:min(len(lines), max(rows, 1))]
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, columns, "…") + styleReset
	}
	return "\x1b[2J\x1b[H" + strings.Join(lines, "\r\n")
}

func textCard(c protocol.FlowCard) string {
	line := "   " + c.Name
	if c.Note == "" {
		return line
	}
	return line + "  " + render.Paint(c.Note, c.Color, false)
}
