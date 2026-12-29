package picture

import (
	"testing"

	"github.com/mad01/box/internal/pixel"
)

func TestLightTextReadsWell(t *testing.T) {
	const enough = 4.5
	if len(light.hues) != len(dark.hues) {
		t.Errorf("light has %d hues, want %d", len(light.hues), len(dark.hues))
	}
	for color, hex := range light.hues {
		for place, ground := range map[string]string{
			"a panel": light.panel, "the cursor's row": light.row,
		} {
			if got := pixel.Contrast(hex, ground); got < enough {
				t.Errorf("%s has a contrast of %.1f on %s, want %.1f", color, got, place, enough)
			}
		}
	}
}
