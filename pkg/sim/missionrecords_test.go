package sim

import (
	"encoding/binary"
	"reflect"
	"slices"
	"testing"
)

// A layer that is taken where no unit stands, and a cell whose block the file
// has otherwise, are rows; the cell of a unit is none. The rows give the planes
// back.
func TestLoosePlanesStateTheCellsARecordLoses(t *testing.T) {
	w := cellPlaneSlotWorld(t, []Entity{{ID: 1, X: 9, Y: 9, HP: 10, MaxHP: 10, Domain: DomainGround}}, nil)
	// Far lies behind the last block, and rim is the border there.
	const unit, loose, other, far, rim = 0x0909, 0x0a0a, 0x0b0b, 0xf611, 0xf612
	w.savedCellPlanes.Dynamic[loose], w.savedCellPlanes.Static[loose] = 0x60, 0x20
	w.savedCellPlanes.Dynamic[far], w.savedCellPlanes.Static[far] = 0x60, 0x20
	w.savedCellPlanes.Dynamic[rim], w.savedCellPlanes.Static[rim] = planeBorder, planeBorder
	file := []SavedActorBlock{{Cell: unit, Dyn: w.savedCellPlanes.Dynamic[unit], Static: w.savedCellPlanes.Static[unit]},
		{Cell: loose, Dyn: 0x60, Static: 0x20}, {Cell: other, Dyn: 0x10}}
	rows := w.LoosePlanes(file)
	want := []SavedActorBlock{{Cell: loose, Dyn: 0x60, Static: 0x20}, {Cell: other, Dyn: w.savedCellPlanes.Dynamic[other], Static: w.savedCellPlanes.Static[other]},
		{Cell: far, Dyn: 0x60, Static: 0x20}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("rows %+v, want %+v", rows, want)
	}
	planes := *w.savedCellPlanes
	w.savedCellPlanes.Dynamic[loose], w.savedCellPlanes.Static[loose], w.savedCellPlanes.Dynamic[other] = 0, 0, 0x10
	w.savedCellPlanes.Dynamic[far], w.savedCellPlanes.Static[far] = 0, 0
	if err := w.restoreLoosePlanes(rows); err != nil {
		t.Fatal(err)
	}
	if *w.savedCellPlanes != planes {
		t.Error("the rows do not give the planes back")
	}
}

// A LOAD built the World of a save's records: its building is one of a save,
// its slots hold record keys and its walls of fire are unmarked. The form of a
// mission begun with cell planes gives back what the start gave. A World whose
// building has a word no form states has no form.
func TestAMissionBegunWithPlanesTakesItsFormBack(t *testing.T) {
	const unit, wall = 0x0909, 0x0505
	w := cellPlaneSlotWorld(t, []Entity{{ID: 1, X: 9, Y: 9, HP: 10, MaxHP: 10, Domain: DomainGround}}, nil)
	w.effects = append(w.effects, cellEffect{Key: wall, Spell: 19, Remaining: 200, Mode: areaModeCloud, Cells: []uint16{wall}})
	own := SavedCellActorSlot{Entity: 1, Bound: true}
	loose := SavedCellActorSlot{Key: 9}
	w.savedCellRecords = []SavedCellRecord{{Cell: unit, Ground: own, Air: loose, HasFootprints: true, FootGround: own}}
	for _, buildings := range []int{0, 1} {
		w.hasSavedStructures, w.savedStructures = buildings != 0, nil
		for range buildings {
			w.savedStructures = append(w.savedStructures, SavedStructure{ID: 1, Class: GeneratedBuilding, SourceKey: 21})
		}
		w.rebuildStructureSlots()
		w.markStandingWalls()
		form := w.NativeForm()
		if want := (&NativeForm{Planes: true, Structures: buildings != 0}); !reflect.DeepEqual(form, want) {
			t.Fatalf("%d buildings: the form is %+v, want %+v", buildings, form, want)
		}
		if c := w.motionCell(unit); c == nil || c.Ground != (SavedActorSlot{Entity: 1, Bound: true}) {
			t.Fatalf("the cell of the unit is %+v", c)
		}

		loaded := *w
		loaded.hasSavedStructures, loaded.savedStructures = true, cloneSavedStructures(w.savedStructures)
		for i := range loaded.savedStructures {
			loaded.savedStructures[i].Class, loaded.savedStructures[i].ArchiveIndex, loaded.savedStructures[i].Pointer6C = SavedPointer, 4, 3
		}
		loaded.rebuildStructureSlots()
		loaded.cellRecords, loaded.savedCellRecords = slices.Clone(w.cellRecords), slices.Clone(w.savedCellRecords)
		c := loaded.motionCell(unit)
		c.Ground.Key = 77
		binary.LittleEndian.PutUint32(c.Payload[4:], 77)
		loaded.savedCellRecords[0].Ground.Key, loaded.savedCellRecords[0].FootGround.Key = 77, 77
		loaded.grid = slices.Clone(w.grid)
		loaded.setWallCells([]uint16{wall}, false)
		if loaded.BegunWithCellPlanes() || loaded.NativeForm() != nil {
			t.Fatal("a World of a save's records has the form of a mission of ours")
		}
		before := slices.Clone(loaded.savedCellRecords)
		next := loaded
		if err := next.RestoreNativeForm(*form, nil); err != nil {
			t.Fatal(err)
		}
		if !next.BegunWithCellPlanes() || next.hasSavedStructures != w.hasSavedStructures || !reflect.DeepEqual(next.savedStructures, w.savedStructures) {
			t.Errorf("%d buildings: the roster is %+v, want %+v", buildings, next.savedStructures, w.savedStructures)
		}
		if !reflect.DeepEqual(next.cellRecords, w.cellRecords) || !reflect.DeepEqual(next.savedCellRecords, w.savedCellRecords) {
			t.Errorf("the slots are %+v and %+v, want %+v and %+v", next.cellRecords, next.savedCellRecords, w.cellRecords, w.savedCellRecords)
		}
		if !slices.Equal(next.grid, w.grid) || next.grid[5*16+5]&blockMagicWall == 0 {
			t.Error("the standing wall is not marked in the grid")
		}
		if !reflect.DeepEqual(loaded.savedCellRecords, before) || loaded.grid[5*16+5]&blockMagicWall != 0 {
			t.Error("the restore changes the World it was given a copy of")
		}
	}
	// In the second game a trigger a script puts on a cell in play stands in the
	// cell's record too, one of the map does not, and a LOAD of the records puts none there.
	const trap = 0x0a0a
	w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
	if issue := w.createSavedCell(trap); issue != "" {
		t.Fatal(issue)
	}
	w.putCellTail(cellTail{Key: unit, Bytes: [cellTailLen]byte{23, 1, 9, 9, 9, 9}})
	w.cellTails = append(w.cellTails, cellTail{Key: trap, Bytes: [cellTailLen]byte{5, 1, 10, 10, 10, 10}})
	loaded := *w
	loaded.cellRecords = slices.Clone(w.cellRecords)
	clear(loaded.motionCell(unit).Payload[0x2c:0x32])
	if cells := w.EventCells(); !slices.Equal(cells, []uint16{unit}) || len(loaded.EventCells()) != 0 {
		t.Errorf("the triggers of play stand on %v, after the LOAD on %v", cells, loaded.EventCells())
	}
	next := loaded
	next.RestoreEventCells(w.EventCells())
	if !reflect.DeepEqual(next.cellRecords, w.cellRecords) || len(loaded.EventCells()) != 0 {
		t.Errorf("the records are %+v, want %+v", next.cellRecords, w.cellRecords)
	}

	w.savedStructures[0].Pointer6C = 3
	if !w.BegunWithCellPlanes() || w.NativeForm() != nil {
		t.Error("a building with a word of its own has a form that loses it")
	}
}

// Words, the item table and the bodies of a mission take what their rows state,
// and a row of no such actor is a fault.
func TestMissionRecordRowsGiveTheWorldItsWords(t *testing.T) {
	w := cellPlaneSlotWorld(t, []Entity{
		{ID: 1, X: 3, Y: 3, HP: 10, MaxHP: 10, Domain: DomainGround, SourceBinding: SourceBinding{Class: 1, TokenRow: 28}},
		{ID: 2, X: 5, Y: 5, HP: 10, MaxHP: 10, Domain: DomainGround},
	}, nil)
	w.entities[0].ActorLoad.Source.Class, w.entities[0].ActorLoad.Source.ManaFloor = 1, 1500
	w.entities[0].SourceBinding.DisplayBacking, w.entities[0].KindWord = 0x10015, 21
	floor, row, template, kind := uint16(0), uint16(24), uint32(21), uint16(0)
	if err := w.restoreMissionWords(MissionWords{Actor: 1, ManaFloor: &floor, TokenRow: &row, Template: &template, KindWord: &kind}); err != nil ||
		w.entities[0].ActorLoad.Source.ManaFloor != 0 || w.entities[0].SourceBinding.TokenRow != 24 ||
		w.entities[0].SourceBinding.DisplayBacking != 21 || w.entities[0].KindWord != 0 {
		t.Errorf("words %d, %d, %#x and %d, %v", w.entities[0].ActorLoad.Source.ManaFloor, w.entities[0].SourceBinding.TokenRow,
			w.entities[0].SourceBinding.DisplayBacking, w.entities[0].KindWord, err)
	}
	if w.restoreMissionWords(MissionWords{Actor: 2, TokenRow: &row}) == nil {
		t.Error("an actor without a record takes the words of one")
	}

	w.entities[0].SpellFX, w.entities[0].SpellFXSpell, w.entities[0].AdmittedBookSpell = 7, 3, 2
	marks := w.MissionMarks()
	w.entities[0].SpellFX, w.entities[0].SpellFXSpell, w.entities[0].AdmittedBookSpell = 0, 0, 0
	if len(marks) != 1 || w.restoreMissionMark(marks[0]) != nil ||
		w.entities[0].SpellFX != 7 || w.entities[0].SpellFXSpell != 3 || w.entities[0].AdmittedBookSpell != 2 {
		t.Errorf("the marks %+v leave the actor with %d ticks of spell %d", marks, w.entities[0].SpellFX, w.entities[0].SpellFXSpell)
	}

	w.itemWeights = []ItemWeight{{Code: 1}, {Code: 2}, {Code: 3}}
	w.restoreItemTable([]uint16{1, 3})
	if codes := w.ItemWeights(); len(codes) != 2 || slices.ContainsFunc(codes, func(i ItemWeight) bool { return i.Code == 2 }) {
		t.Errorf("the item table holds %+v", codes)
	}

	if w.RestoreMissionBodies([]MissionBody{{Entity: 2, Stage: DecayBones}}) == nil {
		t.Error("a living actor takes the state of a body")
	}
	claim := BodyClaim{Entity: 2, Claim: walkClaim{Target: 0x0606, Claim: 0x0505, Arrived: true}, CommandGroup: 15, Class: 1, ClassFixed: true}
	if w.restoreBodyClaim(claim) == nil {
		t.Error("a living actor takes the claim of a body")
	}
	e := &w.entities[1]
	e.HP, e.Decay, e.CorpseDecayed, e.PostX, e.PostY, e.ActorState, e.ScanRange = -20, DecayBones, true, 7, 8, actorStateGuard, 6
	bodies := w.MissionBodies()
	if len(bodies) != 1 || bodies[0].Entity != 2 {
		t.Fatalf("bodies %+v", bodies)
	}
	want := *e
	e.Decay, e.CorpseDecayed, e.PostX, e.PostY, e.ActorState, e.ScanRange = DecayFallen, false, 5, 5, 0, 0
	if err := w.RestoreMissionBodies(bodies); err != nil {
		t.Fatal(err)
	}
	if got := w.entities[1]; got.Decay != want.Decay || !got.CorpseDecayed || got.PostX != 7 || got.PostY != 8 ||
		got.ActorState != want.ActorState || got.ScanRange != 6 || got.Dwell != 0 {
		t.Errorf("body %+v, want %+v", got, want)
	}
	if w.RestoreMissionBodies(append(bodies, bodies...)) == nil {
		t.Error("two rows of one body are taken")
	}
	w.entities[1].TypeID, w.entities[1].Class = PersistLow, PersistLow
	if rows := w.BodyClaims(); len(rows) != 0 {
		t.Errorf("a body that keeps nothing has the rows %+v", rows)
	}
	if err := w.restoreBodyClaim(claim); err != nil {
		t.Fatal(err)
	}
	if rows := w.BodyClaims(); len(rows) != 1 || rows[0] != claim {
		t.Errorf("claims %+v, want %+v", rows, claim)
	}
}
