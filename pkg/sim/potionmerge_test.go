package sim

import "testing"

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
