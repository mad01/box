package flowview

import (
	"slices"
	"testing"

	"github.com/mad01/box/internal/protocol"
)

func TestKeepOrder(t *testing.T) {
	before := testFlow(card("a", "new"), card("b", "new"), card("c", "new"), card("d", "review"))
	for name, tc := range map[string]struct {
		before      protocol.Flow
		cards       []protocol.FlowCard
		new, review []string
	}{
		"the first flow keeps its own order": {
			cards: []protocol.FlowCard{card("b", "new"), card("a", "new")},
			new:   []string{"b", "a"},
		},
		"a new card goes in front": {
			before: before,
			cards: []protocol.FlowCard{
				card("c", "new"), card("x", "new"), card("b", "new"), card("a", "new"), card("d", "review"),
			},
			new: []string{"x", "a", "b", "c"}, review: []string{"d"},
		},
		"so does one from another stage, and the rest closes up": {
			before: before,
			cards: []protocol.FlowCard{
				card("a", "new"), card("c", "new"), card("d", "review"), card("b", "review"),
			},
			new: []string{"a", "c"}, review: []string{"b", "d"},
		},
		"and one that stays in the stage it was in": {
			before: before,
			cards: []protocol.FlowCard{
				card("a", "new"), card("b", "new"), card("c", "new"), card("d", "review"), card("c", "review"),
			},
			new: []string{"a", "b", "c"}, review: []string{"c", "d"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := KeepOrder(tc.before, testFlow(tc.cards...))
			for stage, want := range map[string][]string{"new": tc.new, "review": tc.review} {
				var ids []string
				for _, c := range cardsIn(got, stage) {
					ids = append(ids, c.ID)
				}
				if !slices.Equal(ids, want) {
					t.Errorf("stage %s has %v, want %v", stage, ids, want)
				}
			}
		})
	}
}
