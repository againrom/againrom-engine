package game

import (
	"testing"

	"againrom/pkg/sim"
)

// TestMapShopSellsTheCellTheUnitLeft checks that a World pack of two cells of
// one potion at different prices loses the cell the page did not keep, and
// that find takes the unit of the price it asks for first.
func TestMapShopSellsTheCellTheUnitLeft(t *testing.T) {
	potion := func(price int32) sim.ItemInstance {
		return sim.ItemInstance{Code: 0x0e46, Kind: 3, Price: price}
	}
	stacks := []sim.ItemStack{sim.StackItem(potion(100), 1), sim.StackItem(potion(200), 1)}
	for left := range 2 {
		held := []sim.ItemInstance{potion(stacks[left].Price).Clone()}
		sold, bought := shopDealDiff(stacks, held, nil, &chapterVisits, nil, sim.ItemInstance.Clone)
		if len(sold) != 1 || sold[0] != 1-left || len(bought) != 0 {
			t.Fatalf("holding cell %d: sold %v, bought %v", left, sold, bought)
		}
	}
	p := worldPack{units: []sim.ItemInstance{potion(100), potion(200)}, gone: make([]bool, 2)}
	if k := p.find(potion(200), func(int) bool { return true }); k != 1 {
		t.Fatalf("find of the price 200 cell returned %d", k)
	}
}
