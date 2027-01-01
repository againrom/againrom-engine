package sim

import (
	"reflect"
	"testing"
)

// The last step of a standing unit comes back whole from its row, straight,
// diagonal and one without a rate; a unit that walks on has none, and a row
// that names no living actor or no direction does not fit.
func TestAStandingUnitTakesHisLastStepBack(t *testing.T) {
	made := func() *World {
		return cellPlaneSlotWorld(t, []Entity{{ID: 1, X: 9, Y: 9, HP: 10, MaxHP: 10, Domain: DomainGround}}, nil)
	}
	at := cell{x: 9, y: 9}
	for name, step := range map[string]func(*Entity){
		"none":     func(*Entity) {},
		"straight": func(e *Entity) { e.retainStride(cell{x: 8, y: 9}, at, 32); e.TransitTotal = 8 },
		"diagonal": func(e *Entity) {
			e.retainStride(cell{x: 10, y: 10}, at, 20)
			e.TransitTotal = uint16(transitOf(20, true))
		},
		"without a rate": func(e *Entity) { e.TransitTotal = 9 },
	} {
		w := made()
		want := &w.entities[0]
		step(want)
		if err := movementFault(*want); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		row, ok := want.LastStep()
		if ok != (name != "none") || (row.Total != 0) != (name == "without a rate") {
			t.Errorf("%s: the row is %+v, %v", name, row, ok)
		}
		if !ok {
			continue
		}
		loaded := made()
		if err := loaded.restoreMissionStep(MissionStep{Entity: 1, LastStep: row}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := loaded.entities[0]; got.Stride != want.Stride || got.TransitTotal != want.TransitTotal {
			t.Errorf("%s: the step is %+v of %d, want %+v of %d", name, got.Stride, got.TransitTotal, want.Stride, want.TransitTotal)
		}
		if want.Stride.Present {
			want.HasTarget, want.TargetX, want.TargetY = true, 12, 9
			if _, ok := want.LastStep(); ok {
				t.Errorf("%s: a unit that walks on has a last step", name)
			}
		}
	}
	for _, row := range []MissionStep{{Entity: 2, LastStep: LastStep{Rate: 32}}, {Entity: 1, LastStep: LastStep{Direction: directions, Rate: 32}}} {
		if w := made(); w.restoreMissionStep(row) == nil || !reflect.DeepEqual(w.entities, made().entities) {
			t.Errorf("the row %+v is taken", row)
		}
	}
}

// A LOAD whose rows state no lowest free number keeps those of its actors and
// bodies from the next actor.
func TestTheNumbersOfStandingUnitsAreKept(t *testing.T) {
	w := cellPlaneSlotWorld(t, []Entity{{ID: 1, X: 9, Y: 9, HP: 10, MaxHP: 10, Domain: DomainGround},
		{ID: 7, X: 5, Y: 5, HP: 10, MaxHP: 10, Domain: DomainGround}}, nil)
	w.entityIDFloor = 0
	w.reserveStandingIDs()
	if w.entityIDFloor != 8 {
		t.Errorf("the lowest free number is %d, want 8", w.entityIDFloor)
	}
	w.originalDead = append(w.originalDead, originalDeadRecord{OriginalDeadActor: OriginalDeadActor{ID: 11}})
	if w.reserveStandingIDs(); w.entityIDFloor != 12 {
		t.Errorf("with a body the lowest free number is %d, want 12", w.entityIDFloor)
	}
}

// A unit made in play is one again after a LOAD that bound him to his record:
// his binding and his Group have no number in the file. The groups another
// World holds stay.
func TestAUnitMadeInPlayIsOneAfterLoad(t *testing.T) {
	made := func(class uint8) *World {
		w := cellPlaneSlotWorld(t, []Entity{{ID: 1, X: 9, Y: 9, HP: 10, MaxHP: 10, Domain: DomainGround}}, nil)
		w.entities[0].SourceBinding = SourceBinding{Class: class, Identity: 7, ArchiveIndex: 3}
		w.savedGroups = &savedGroupState{Groups: []SavedGroup{{Members: []SavedGroupMember{{Archive: 3, Entity: 1, Bound: true}, {Archive: 4, Entity: 2, Bound: true}}}}}
		return w
	}
	for class := uint8(1); class <= 2; class++ {
		w := made(class)
		groups := w.savedGroups
		if err := w.restoreMissionWords(MissionWords{Actor: 1, Generated: true}); err != nil {
			t.Fatal(err)
		}
		if got, want := w.entities[0].SourceBinding, (SourceBinding{Class: class + 3, Identity: 7}); got != want || !got.Generated() {
			t.Errorf("the binding is %+v, want %+v", got, want)
		}
		if m := w.savedGroups.Groups[0].Members; m[0].Archive != 0 || m[1].Archive != 4 || groups.Groups[0].Members[0].Archive != 3 {
			t.Errorf("the members are %+v, and %+v in the other World", m, groups.Groups[0].Members)
		}
	}
	if w := made(3); w.restoreMissionWords(MissionWords{Actor: 1, Generated: true}) == nil {
		t.Error("a unit of a class nobody is made with is taken")
	}
}
