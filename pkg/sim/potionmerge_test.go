package sim

import (
	"testing"

	"againrom/pkg/rules"
)

// A pack merge joins two potions of one code with equal effects and price, or
// where one states no price, and keeps apart two whose effects or stated
// prices differ, in both games. A potion given by code holds its row's
// effects; one with none joins only its like.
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
	for _, game := range []rules.SpellGame{rules.SpellGameFirst, rules.SpellGameSecond} {
		if !CanMergeItemValues(held, equal, game) {
			t.Errorf("game %v: two potions of equal effects stay apart", game)
		}
		if CanMergeItemValues(held, dearer, game) {
			t.Errorf("game %v: a potion of another price joined", game)
		}
		got := foldStacks([]ItemStack{StackItem(unstated, 1), StackItem(held, 1), StackItem(dearer, 1)}, MergeUnit(game))
		if len(got) != 2 || got[0].Count != 2 || got[0].Price != held.Price {
			t.Errorf("game %v: cells %+v, want the unstated one in the first stated price", game, got)
		}
		if CanMergeItemValues(held, other, game) {
			t.Errorf("game %v: a potion of other effects joined", game)
		}
		if !CanMergeItemValues(held, given, game) || CanMergeItemValues(held, bare, game) || !CanMergeItemValues(bare, bare, game) {
			t.Errorf("game %v: the potion given by code or the bare one joined wrongly", game)
		}
	}
}
