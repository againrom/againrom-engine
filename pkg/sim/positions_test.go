package sim

import (
	"slices"
	"testing"
)

func TestPositionMovesKeepWeightMagicAndLoot(t *testing.T) {
	a, b := PlainItem(0x071f), PlainItem(0x0210)
	a.WeightPresent, a.Weight, a.Effects = true, 6, []ItemEffect{{Kind: 27, Operand: 3}}
	b.WeightPresent, b.Weight = true, 4
	w := mustStockedWorld(t, 1, []Entity{{ID: 1, X: 1, Y: 1, HP: 20, MaxHP: 20}}, []Stock{{ID: 1, ItemInstances: []ItemInstance{a, b}}})
	plain, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if !w.SetPositions(1, nil) {
		t.Fatal("empty list refused")
	}
	if raw, err := w.MarshalBinary(); err != nil || string(raw) != string(plain) {
		t.Fatal("empty list changed the form")
	}
	w.SetPositionRule(func(_ EntityID, it ItemInstance) (string, int) {
		if it.Code == a.Code {
			return "gambeson", 15
		}
		return "cloak", 16
	})
	Step(w, []Command{Equip(1, 0, 15).ForItem(a)})
	Step(w, []Command{Equip(1, 0, 16).ForItem(b)})
	if pack, _ := w.Carried(1); len(pack) != 0 || len(w.Positions(1)) != 2 {
		t.Fatalf("pack %v positions %v", pack, w.Positions(1))
	}
	if weight, _ := w.WornWeight(1); weight != 10 || w.wornSkillBonus(0, 1) != 3 {
		t.Fatalf("weight %d skill %d", weight, w.wornSkillBonus(0, 1))
	}
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var other World
	if err := other.UnmarshalBinary(raw); err != nil || other.Hash() != w.Hash() || !SamePositions(w.Positions(1), other.Positions(1)) {
		t.Fatalf("restore: %v", err)
	}
	Step(w, []Command{Unequip(1, 15).ForItem(a)})
	if pack, _ := w.Carried(1); len(pack) != 1 || pack[0] != a.Code || w.wornSkillBonus(0, 1) != 0 {
		t.Fatal("take off")
	}
	if !w.TradeCarried(1, []int{0}, nil, 0) {
		t.Fatal("sale")
	}
	if !other.dropTerminalLoot(0) || len(other.Positions(1)) != 0 {
		t.Fatal("death")
	}
	if bags := other.Sacks(); len(bags) != 1 || len(bags[0].Items) != 2 {
		t.Fatalf("loot %v", bags)
	}
}

func TestPositionReturnsSharedObjectAfterReload(t *testing.T) {
	w := sharedItemWorld(t)
	for i := range 2 {
		if w.unequip(i, 1); !w.equipment[i][0].Empty() {
			t.Fatal("take off the shared item")
		}
	}
	occurrences := func() (n int) {
		for i := range w.carried {
			for _, st := range w.carried[i] {
				if st.ObjectID == 20 {
					n++
				}
			}
		}
		return n
	}
	if occurrences() != 3 {
		t.Fatalf("%d occurrences in the packs", occurrences())
	}
	for _, at := range []struct {
		i, slot int
		key     string
	}{{0, 16, "cloak"}, {1, 16, "cloak"}, {1, 15, "gambeson"}} {
		w.SetPositionRule(func(EntityID, ItemInstance) (string, int) { return at.key, at.slot })
		w.equip(at.i, slices.IndexFunc(w.carried[at.i], func(st ItemStack) bool { return st.ObjectID == 20 }), at.slot, 0)
		if w.WornAt(w.entities[at.i].ID, at.slot).Empty() {
			t.Fatalf("put on %s", at.key)
		}
	}
	w = roundTripSharedItems(t, w)
	if occurrences() != 0 || len(w.PositionReservations()) != 3 || len(w.Actions().Reservations.Items) != 0 {
		t.Fatal("lost an occurrence")
	}
	for _, at := range []struct{ i, slot int }{{0, 16}, {1, 15}, {1, 16}} {
		w.unequip(at.i, at.slot)
	}
	w = roundTripSharedItems(t, w)
	if occurrences() != 3 || len(w.savedObjects.Locations(20)) != 3 {
		t.Fatal("taking off split the shared item")
	}
}
