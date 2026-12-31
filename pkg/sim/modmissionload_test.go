package sim

import (
	"slices"
	"testing"
)

func TestRemoveLoadedItem(t *testing.T) {
	w := sharedItemSackWorld(t)
	take := func(p LoadedPlace) {
		t.Helper()
		if !w.RemoveLoadedItem(p) {
			t.Fatalf("cannot remove %+v", p)
		}
		if err := w.validateSavedObjects(); err != nil {
			t.Fatal(err)
		}
	}
	var p LoadedPlace
	p.Owner = SavedObjectOwner{Kind: SavedOwnerActorWorn, Entity: 7, Slot: 1}
	take(p)
	p.Owner = SavedObjectOwner{Kind: SavedOwnerActorPack, Entity: 8}
	p.Index = 1
	take(p)
	if !w.equipment[0][0].Empty() || len(w.carried[1]) != 1 || len(w.savedObjects.Locations(20)) != 1 {
		t.Fatal("pack or worn aliases")
	}
	p.Owner = SavedObjectOwner{Kind: SavedOwnerSack, Object: 40}
	p.X, p.Y, p.Index, p.Count = 3, 3, 3, 3
	take(p)
	p.Index = 0
	take(p)
	if len(w.sacks) != 0 || len(w.savedObjects.Locations(10)) != 3 {
		t.Fatal("empty sack or surviving roots")
	}
	roundTripSharedItems(t, w)
	w = mustWorld(t, 42, Bounds{8, 8}, []Entity{{ID: 7, HP: 10}})
	w.currentTerminalActors = []CurrentTerminalActor{{ID: 9, HP: -601, Stage: 4}}
	b := DeadBody{ID: 9, Carried: []ItemStack{StackItem(PlainItem(3), 2)}}
	b.Worn[0] = PlainItem(4)
	if err := w.RestoreDeadBodies([]DeadBody{b}); err != nil {
		t.Fatal(err)
	}
	p = LoadedPlace{Body: true}
	p.Owner.Entity, p.Owner.Slot = 9, 1
	if !w.RemoveLoadedItem(p) || !w.deadBodies[0].Worn[0].Empty() {
		t.Fatal("body hand")
	}
	p.Owner.Slot = 0
	if !w.RemoveLoadedItem(p) || len(w.deadBodies) != 0 {
		t.Fatal("body pack")
	}
}

func TestLoadedSpellsGoAndComeBack(t *testing.T) {
	w := cheatWorld(t)
	if !w.CheatSpell(1, 1) || !w.CheatSpell(1, 28) {
		t.Fatal("the mage learns no spell")
	}
	w.entities[0].AutoSpells = AutoSpellsOf(28)
	body := BodyEntity(w.entities[0])
	body.ID = 9
	w.storeDeadBody(DeadBody{ID: 9, Body: &body})
	w.entities[0].PendingOrder = PendingOrder{Kind: PendingActorCast, Spell: 28}
	cast := w.entities[0].PendingOrder.IsCastRow()
	had := w.entities[0].Book
	got := w.TakeLoadedSpells(1 << 28)
	if want := []LoadedSpells{{Entity: 1, Known: 1 << 28, Auto: AutoSpellsOf(28)}, {Entity: 9, Known: 1 << 28, Auto: AutoSpellsOf(28)}}; !slices.Equal(got, want) {
		t.Fatalf("took %+v, want %+v", got, want)
	}
	if e := w.entities[0]; !cast || e.KnownSpells != 1<<1 || !e.AutoSpells.Empty() || e.PendingOrder.IsCastRow() || e.Book.Validate(e.KnownSpells) != nil {
		t.Fatalf("after the take %+v", e)
	}
	if b := w.deadBodies[0].Body; b.KnownSpells != 1<<1 || !b.AutoSpells.Empty() || b.Book.Validate(b.KnownSpells) != nil {
		t.Fatalf("the kept body after the take %+v", b)
	}
	if again := w.TakeLoadedSpells(1 << 28); len(again) != 0 {
		t.Fatalf("a second take took %+v", again)
	}
	if !w.ReturnLoadedSpell(1, 28, true, true) || w.ReturnLoadedSpell(1, 2, true, false) || w.ReturnLoadedSpell(99, 28, true, false) {
		t.Fatal("the spell came back to the wrong place")
	}
	if e := w.entities[0]; e.KnownSpells != 1<<1|1<<28 || !e.AutoSpells.Has(28) || e.Book != had {
		t.Fatalf("after the return %+v", e)
	}
	if !w.ReturnLoadedSpell(9, 28, true, true) {
		t.Fatal("the kept body takes no spell back")
	}
	if b := w.deadBodies[0].Body; b.KnownSpells != 1<<1|1<<28 || !b.AutoSpells.Has(28) || b.Book != had {
		t.Fatalf("the kept body after the return %+v", b)
	}
}
