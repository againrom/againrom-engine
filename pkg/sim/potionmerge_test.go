package sim

import (
	"testing"

	"againrom/pkg/rules"
)

// A pack merge joins two potions of one code with equal effects, whatever
// their prices, and keeps apart two whose effects differ, in both games. A
// potion given by code holds its row's effects; one with none joins only its
// like.
func TestPackMergeKeepsPotionsOfOtherEffectsApart(t *testing.T) {
	held := testPotion(ItemEffect{Kind: 2, Operand: 1})
	equal := held.Clone()
	equal.Price++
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
		if CanMergeItemValues(held, other, game) {
			t.Errorf("game %v: a potion of other effects joined", game)
		}
		if !CanMergeItemValues(held, given, game) || CanMergeItemValues(held, bare, game) || !CanMergeItemValues(bare, bare, game) {
			t.Errorf("game %v: the potion given by code or the bare one joined wrongly", game)
		}
	}
}
