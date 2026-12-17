package sim

import "testing"

// A returned Outpost member keeps its built-in weapon on the body at death, as
// the map unit does: the weapon is never part of the death drop.
func TestOutpostReturnedMemberDoesNotDropItsBuiltInWeapon(t *testing.T) {
	w := outpostWorld(t)
	inner := sourceEquipmentWeapon(0x0101, 5, 11, 3, 4, 1)
	inner.SourceEquipment.Definition.Suitable = 0
	for _, id := range []EntityID{2, 3} {
		w.equipment[indexOfEntity(w.entities, id)][slotWeapon] = inner.Clone()
	}
	w.DeclareOutposts(OutpostMap{Runs: true, Entries: []OutpostEntry{{Group: 7, Percent: 2}}})
	dropped := func() int {
		n := 0
		for _, s := range w.Sacks() {
			n += len(s.ItemInstances)
		}
		return n
	}
	kill := func() {
		for _, id := range []EntityID{2, 3} {
			if !w.dropTerminalLoot(indexOfEntity(w.entities, id)) {
				t.Fatalf("death of %d refused", id)
			}
		}
	}
	kill()
	first := dropped()
	if !w.remove([]EntityID{2, 3}) {
		t.Fatal("remove")
	}
	worldPasses(w, 5)
	if indexOfEntity(w.entities, 2) < 0 || indexOfEntity(w.entities, 3) < 0 {
		t.Fatal("group 7 did not come back")
	}
	kill()
	if got := dropped() - first; got != first {
		t.Fatalf("first kill dropped %d items, the kill after the return dropped %d", first, got)
	}
}
