package flowview

import (
	"cmp"
	"slices"

	"github.com/mad01/box/internal/protocol"
)

// KeepOrder returns flow with the cards of each stage in the order they came in:
// what is new in a stage goes in front, and the cards that were there before
// keep their order. New ones that come together keep the order of flow.
func KeepOrder(before, flow protocol.Flow) protocol.Flow {
	rank := make(map[place]int, len(before.Cards))
	for i, c := range before.Cards {
		rank[placeOf(c)] = i + 1 // 0 is for what is new
	}
	flow.Cards = slices.Clone(flow.Cards)
	slices.SortStableFunc(flow.Cards, func(a, b protocol.FlowCard) int {
		return cmp.Compare(rank[placeOf(a)], rank[placeOf(b)])
	})
	return flow
}
