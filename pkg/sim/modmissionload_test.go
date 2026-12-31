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

// What leaves a loaded mission falls to nobody, nothing points at it any more,
// and the World saves and loads as it stands.
func TestWhatNoModBringsLeavesTheLoadedWorld(t *testing.T) {
	t.Run("unit", func(t *testing.T) {
		w := cheatWorld(t)
		w.entities[0].PendingOrder = PendingOrder{Kind: PendingActorCast, Spell: 1, Target: 2}
		w.entities[0].HeldOrder = HeldOrder{Kind: HeldOrderBody, Target: 2}
		script := w.script
		w.script = &Script{checks: []ScriptCheck{{HasItem: true, Item: 0x0e02}}}
		if !w.ScriptChecksItem(PlainItem(0x0e02)) || w.ScriptChecksItem(PlainItem(0x0e01)) || w.ScriptChecksItem(ItemInstance{}) {
			t.Fatal("the script asks for another thing")
		}
		w.script = script
		taken := w.TakeLoadedUnits([]EntityID{2, 99})
		if len(taken) != 1 || taken[0].ID != 2 || taken[0].Owner != 2 || taken[0].Body.HP != 40 {
			t.Fatalf("took %+v", taken)
		}
		e := w.entities[0]
		if len(w.entities) != 1 || len(w.deadBodies)+len(w.originalDead)+len(w.currentTerminalActors) != 0 || len(w.sacks) != 2 {
			t.Fatal("the unit is still there, or fell")
		}
		if e.PendingOrder != (PendingOrder{}) || e.HeldOrder != (HeldOrder{}) {
			t.Fatalf("the other unit still aims at it: %+v", e)
		}
		w = cheatCold(t, w)
		id, ok := w.ReturnLoadedUnit(taken[0])
		if back, found := w.Entity(id); !ok || !found || id != 2 || back.X != 8 || back.Y != 8 || back.HP != 40 || back.Owner != 2 {
			t.Fatalf("came back %v as %d: %+v", ok, id, back)
		}
		cheatCold(t, w)
	})
	for _, number := range []uint16{0, 5} {
		w := cheatCold(t, cheatWorld(t))
		id, err := w.CheatSummon(Entity{Owner: SelfSlot, HP: 40, MaxHP: 80, Reach: 1}, nil, [EquipSlots]ItemInstance{}, 3, 1)
		if err != nil {
			t.Fatal(err)
		}
		both := []int{indexOfEntity(w.entities, 1), indexOfEntity(w.entities, id)}
		w.entities[both[1]].MapUnitID = number
		if !w.newSavedCommandGroup(both, rowCommandIssue, groupValues{order: orderMove, commanded: cell{x: 9, y: 1}}, true, w.uniqueSavedPlayerSlot(SelfSlot), false) {
			t.Fatal("no Group of the hero and his unit")
		}
		taken := w.TakeLoadedUnits([]EntityID{id})
		w = cheatCold(t, w)
		held := *w.savedGroupFor(1)
		if len(taken) != 1 || taken[0].Selector != held.Selector || len(held.Members) != 1 {
			t.Fatalf("took %+v and left %+v", taken, held)
		}
		back, ok := w.ReturnLoadedUnit(taken[0])
		e, _ := w.Entity(back)
		hero, his := w.savedGroupFor(1), w.savedGroupFor(back)
		if !ok || back != id || e.Owner != SelfSlot || his == nil || his.ID == hero.ID {
			t.Fatalf("came back %v as %d: %+v in %+v", ok, back, e, his)
		}
		if hero.AI != held.AI || len(hero.Members) != 1 {
			t.Fatalf("the order of the hero is %+v, was %+v", hero, held)
		}
		cheatCold(t, w)
	}
	t.Run("Group of a loaded file", func(t *testing.T) {
		w := cheatWorld(t)
		player := SavedGroupReference{Key: 0x12345, Archive: 7, Class: 1, Owner: SelfSlot}
		other := SavedGroupReference{Key: 0x23456, Archive: 9, Class: 1, Owner: 2}
		if err := w.ImportSavedGroups([]SavedGroup{{ID: 1, Selector: 5, Owner: player, Members: []SavedGroupMember{{Entity: 1, Bound: true}}},
			{ID: 2, Selector: 6, Owner: other, Members: []SavedGroupMember{{Entity: 2, Bound: true}}}}, nil); err != nil {
			t.Fatal(err)
		}
		if err := w.ImportSavedGroupPlayers([]SavedGroupPlayer{{ID: 1, Slot: SelfSlot}, {ID: 2, Slot: 2}},
			[]SavedGroupContainer{{GroupID: 1, PlayerID: 1}, {GroupID: 2, PlayerID: 2}}); err != nil {
			t.Fatal(err)
		}
		taken := w.TakeLoadedUnits([]EntityID{2})
		if len(taken) != 1 {
			t.Fatalf("took %+v", taken)
		}
		id, ok := w.ReturnLoadedUnit(taken[0])
		if g := w.savedGroupFor(id); !ok || g == nil || g.ID != 2 || g.ContainerID != 2 || g.Authored || g.Owner != other {
			t.Fatalf("came back %v in %+v", ok, g)
		}
		// One a script made, whose cell the hero stands on now.
		mine := taken[0]
		mine.ID, mine.Owner, mine.Selector = 3, SelfSlot, 5
		body := *mine.Body
		body.ID, body.Owner, body.MapUnitID, body.X, body.Y = 3, SelfSlot, 0, 1, 1
		mine.Body = &body
		id, ok = w.ReturnLoadedUnit(mine)
		if g := w.savedGroupFor(id); !ok || g == nil || g.ID == 1 || g.ContainerID != 1 || !g.Authored || g.Owner != (SavedGroupReference{Class: 1, Owner: SelfSlot}) {
			t.Fatalf("the unit of the script came back %v in %+v", ok, g)
		}
		cheatCold(t, w)
	})
	t.Run("building", func(t *testing.T) {
		w := structureAreaWorld(t, nil, Entity{ID: 1, X: 10, Y: 10, HP: 5, MaxHP: 5})
		houses := []Structure{{ID: 7, Col: 10, Row: 10, Width: 1, Height: 1, Attach: 1, Blocking: 1, Field42: 60, MaxHealth: 80},
			{ID: 9, Col: 12, Row: 11, Width: 1, Height: 1, Attach: 1, Blocking: 1, Field42: 70, MaxHealth: 90}}
		sources := currentStructureSources(houses)
		cells := []SavedStructureCell{{Cell: 0x0a0a, ID: 7, HasStructure: true}, {Cell: 0x0b0c, ID: 9, HasStructure: true}}
		if err := w.ImportOriginalStructures(houses, sources, cells, slices.Clone(w.grid)); err != nil {
			t.Fatal(err)
		}
		taken := w.TakeLoadedStructures([]StructureID{7, 99})
		if len(taken) != 1 || taken[0].Structure != houses[0] || len(w.Structures()) != 1 {
			t.Fatalf("took %+v", taken)
		}
		w = cheatCold(t, w)
		if _, ok := w.ReturnLoadedStructure(taken[0], 900); ok || len(w.Structures()) != 1 {
			t.Fatal("the building came back onto a unit")
		}
		w.entities[0].X = 3
		if id, ok := w.ReturnLoadedStructure(taken[0], 900); !ok || id != 7 || !slices.Equal(w.Structures(), houses) {
			t.Fatalf("came back %v as %d: %+v", ok, id, w.Structures())
		}
		if _, now, _ := w.SavedStructures(); !slices.Equal(now, cells) {
			t.Fatalf("its cells are %+v, want %+v", now, cells)
		}
		if _, ok := w.ReturnLoadedStructure(taken[0], 904); ok {
			t.Fatal("the building came back twice")
		}
		cheatCold(t, w)
	})
	t.Run("spell", func(t *testing.T) {
		w := cheatWorld(t)
		own := w.LendLoadedSpells(1 << 29)
		if _, ok := w.findSpell(29); !ok || len(own) != 2 {
			t.Fatal("no row is lent")
		}
		w.effects = []cellEffect{{Key: 0x0404, Spell: 29, Remaining: 9}, {Key: 0x0505, Spell: 28, Remaining: 9}}
		w.casts = []scriptCast{{Spell: 29}}
		w.EndLoadedSpells(1<<29, own)
		if len(w.effects) != 1 || w.effects[0].Spell != 28 || len(w.casts) != 0 {
			t.Fatalf("areas %+v, casts %+v", w.effects, w.casts)
		}
		if _, ok := w.findSpell(29); ok || w.entities[1].HP != 40 {
			t.Fatal("the lent row stays, or the spell struck")
		}
		cheatCold(t, w)
	})
}
