package sim

import (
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
	claim := BodyClaim{Entity: 2, Claim: walkClaim{Target: 0x0606, Claim: 0x0505, Arrived: true}}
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
	if err := w.restoreBodyClaim(claim); err != nil {
		t.Fatal(err)
	}
	if rows := w.BodyClaims(); len(rows) != 1 || rows[0] != claim {
		t.Errorf("claims %+v, want %+v", rows, claim)
	}
}
