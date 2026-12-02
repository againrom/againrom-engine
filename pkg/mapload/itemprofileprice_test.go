package mapload

import (
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// An item a map or a save holds is priced by its own game's rows: a tag-1
// effect, a scroll's effects and a sum below zero (SHOP-163, ITEM-191,
// R2-ENGINE-2335, R2-ENGINE-2336, R2-ENGINE-2337).
func TestRepricedItemFollowsItsGamesPriceRow(t *testing.T) {
	negative := sim.ItemEffect{Kind: 2, Mode: 1, Operand: 0xffba}
	fixed := sim.ItemEffect{Kind: 1, Operand: 30_000_000}
	cast := sim.ItemEffect{Kind: 41, Operand: 1 | 10<<16}
	for _, tc := range []struct {
		name          string
		item          sim.ItemInstance
		first, second int32
	}{
		{"tag 1 armour", sim.ItemInstance{Kind: 1, Code: 0x0301, Effects: []sim.ItemEffect{fixed}}, 50, 30_000_000},
		{"negative sum armour", sim.ItemInstance{Kind: 1, Code: 0x0301, Effects: []sim.ItemEffect{negative}}, 50 - 5833, 50 - 5833},
		{"scroll", sim.ItemInstance{Kind: 4, Code: 0x0e01, Effects: []sim.ItemEffect{cast}}, 2, 777},
		{"scroll of no effect", sim.ItemInstance{Kind: 4, Code: 0x0e01}, 777, 777},
	} {
		for _, g := range []struct {
			game base.Game
			want int32
		}{{base.GameROM1, tc.first}, {base.GameROM2, tc.second}} {
			edition := g.game.Edition()
			table := castPriceTable()
			table.Edition = &edition
			magic := make(itemTestCollection, 42)
			magic[1].params, magic[2].params, magic[41].params = []int32{0}, []int32{1}, []int32{1}
			table.Magic = magic
			table.MagicItems = itemTestCollection{{}, {name: "Scroll", params: []int32{777}}}
			tc.item.Price = -9
			if got := RepriceItemInstance(tc.item, table); got != g.want {
				t.Errorf("%s in %s: price %d, want %d (code %v)", tc.name, g.game, got, g.want, data.ItemCode(tc.item.Code))
			}
		}
	}
}
