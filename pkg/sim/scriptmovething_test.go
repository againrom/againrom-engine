package sim

import "testing"

// TestAScriptMovesAModsThing: a script names a mod's thing by a code of its
// own; the move takes the item with the thing's effects, not the plain item
// of its base that lies before it in the bag.
func TestAScriptMovesAModsThing(t *testing.T) {
	const base, face uint16 = 0x0e06, 0x0e7f
	thing := ItemInstance{Code: base, Kind: 4, Price: 100, Effects: []ItemEffect{{Kind: 41, Operand: 1 | 20<<16}}}
	w := itWorld(t, nil, []Stock{{ID: itHero, ItemInstances: []ItemInstance{PlainItem(base), thing}}})
	w.DeclareScriptItems(map[uint16]ItemInstance{face: thing})
	w.moveScriptItem(ScriptInstant{Op: ScriptInstantMoveItem, Unit: itHero, HasUnit: true, Unit2: itSecond, HasUnit2: true, Item: face, HasItem: true})
	if got := itStacks(t, w, itSecond); len(got) != 1 || !w.isScriptItem(got[0].ItemInstance, face) {
		t.Fatalf("the receiver holds %+v, want the mod's thing", got)
	}
	if left := itStacks(t, w, itHero); len(left) != 1 || left[0].Code != base || len(left[0].Effects) != 0 {
		t.Fatalf("the giver keeps %+v, want the plain item", left)
	}
}
