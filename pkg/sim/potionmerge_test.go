package sim

import "testing"

func TestFlatPackKeepsTheFirstStatedPotionPrice(t *testing.T) {
	held := testPotion(ItemEffect{Kind: 2, Operand: 1})
	unknown, dearer := held.Clone(), held.Clone()
	unknown.Price = 0
	dearer.Price++
	pack := []ItemInstance{unknown, held, unknown}
	for _, second := range []bool{false, true} {
		game := bookFirstGame
		if second {
			game = bookSecondGame
		}
		got := AddToPack(pack, 0, game, dearer)
		cells := PackElements(got, game)
		if len(cells) != 2 || len(cells[0]) != 3 || len(cells[1]) != 1 || cells[1][0].Price != dearer.Price {
			t.Fatalf("game %v: wrong potion cells %+v", game, cells)
		}
		for _, item := range cells[0] {
			if item.Price != held.Price {
				t.Errorf("game %v: price %d, want %d", game, item.Price, held.Price)
			}
		}
		if pack[0].Price != 0 || pack[2].Price != 0 {
			t.Fatal("reading the pack changed its source")
		}
	}
}

// A pack merge joins two potions of one code with equal effects and price, or
// where one states no price, and keeps apart two whose effects or stated
// prices differ, in both games; two scrolls of the second game part by effects
// too. A potion given by code holds its row's effects; one with none joins only
// its like.
func TestPackMergeKeepsPotionsOfOtherEffectsApart(t *testing.T) {
	held := testPotion(ItemEffect{Kind: 2, Operand: 1})
	equal, dearer, unstated := held.Clone(), held.Clone(), held.Clone()
	dearer.Price++
	unstated.Price = 0
	other := testPotion(ItemEffect{Kind: 2, Operand: 2})
	w := &World{}
	w.DeclareScriptItems(map[uint16]ItemInstance{held.Code: held})
	given, bare := w.scriptItem(held.Code), PlainItem(held.Code)
	if !w.isScriptItem(other, held.Code) {
		t.Error("a potion of other effects is not the script's potion")
	}
	for _, rule := range []UnitRule{UnitMerge, UnitMergeScrolls} {
		if !SameUnit(held, equal, rule) {
			t.Errorf("rule %v: two potions of equal effects stay apart", rule)
		}
		if SameUnit(held, dearer, rule) {
			t.Errorf("rule %v: a potion of another price joined", rule)
		}
		got := foldStacks([]ItemStack{StackItem(unstated, 1), StackItem(held, 1), StackItem(dearer, 1)}, rule)
		if len(got) != 2 || got[0].Count != 2 || got[0].Price != held.Price {
			t.Errorf("rule %v: cells %+v, want the unstated one in the first stated price", rule, got)
		}
		if SameUnit(held, other, rule) {
			t.Errorf("rule %v: a potion of other effects joined", rule)
		}
		if !SameUnit(held, given, rule) || SameUnit(held, bare, rule) || !SameUnit(bare, bare, rule) {
			t.Errorf("rule %v: the potion given by code or the bare one joined wrongly", rule)
		}
	}
	scroll, foreign := held.Clone(), other.Clone()
	scroll.Kind, foreign.Kind = 4, 4
	if SameUnit(scroll, foreign, UnitMergeScrolls) || !SameUnit(scroll, scroll, UnitMergeScrolls) {
		t.Error("two scrolls join against their effects")
	}
}
