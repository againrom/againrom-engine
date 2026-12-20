package sim

import "testing"

func TestCurrentCorpseLoadClearsRemovedWeaponCache(t *testing.T) {
	w := deadWorld(t)
	w.equipment[0][0] = ItemInstance{Code: 0x1234, Effects: []ItemEffect{{Kind: 41, Operand: 7 | 15<<16}}}
	syncWeaponItem(&w.entities[0], w.equipment[0][0])
	if w.entities[0].WeaponSpellSource != WeaponSpellItem {
		t.Fatal("fixture has no item spell")
	}
	if err := w.ImportOriginalDeadActors([]OriginalDeadActor{deadInput(1, 3, -40)}); err != nil {
		t.Fatal(err)
	}
	if w.entities[0].WeaponSpellSource != WeaponSpellNone || !w.equipment[0][0].Empty() {
		t.Fatal("removed weapon retained its derived spell")
	}
	if _, err := w.MarshalBinary(); err != nil {
		t.Fatal("cold corpse cannot SAVE", err)
	}
}

// A current dead body reads its record's loaded load word; the World keeps the
// computed word the dead join gave the body before SAVE.
func TestCurrentDeadBodyHoldsItsComputedLoad(t *testing.T) {
	w := deadWorld(t)
	d := deadInput(2, 4, -237)
	e := &w.entities[1]
	e.X, e.Y, e.HP = 4, 3, -237
	e.ActorLoad.Present, e.Load = true, 2
	e.HumanMovement = HumanMovement{Present: true, Load: 2, Capacity: 10}
	if err := w.ImportOriginalDeadActors([]OriginalDeadActor{d}, d.ID); err != nil {
		t.Fatal(err)
	}
	if want := w.loadOf(1); e.Load != want || e.HumanMovement.Load != want {
		t.Fatalf("current dead body load %d movement %d, want the computed %d", e.Load, e.HumanMovement.Load, want)
	}
}
