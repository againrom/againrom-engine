package sim

import "testing"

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
