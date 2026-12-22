package game

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

func restoredOrderFixture(t *testing.T) (*SnapshotSAVDocument, *Mission) {
	t.Helper()
	body := sim.Entity{ID: 2, X: 5, Y: 5, HP: -57, MaxHP: 40, Decay: sim.DecayFallen, Dwell: 3}
	attacker := sim.Entity{ID: 1, X: 4, Y: 4, HP: 40, MaxHP: 40}
	w, err := sim.NewWorld(1, sim.Bounds{Width: 8, Height: 8}, sim.ModeCanonical, nil, []sim.Entity{attacker, body})
	if err != nil {
		t.Fatal(err)
	}
	order := make([]byte, 148)
	order[9] = 1 // the strike runs (AI-354)
	record := func(identity, target, phase, countdown, credit uint32) sav.DocumentRecordData {
		return sav.DocumentRecordData{Class: "Human",
			Values: []sav.DocumentValueData{{Name: "Identity", Value: identity}, {Name: "Stage", Value: 0},
				{Name: "U5C", Value: target}, {Name: "U6C", Value: countdown}, {Name: "U40", Value: credit}, {Name: "U48", Value: 0}, {Name: "U136", Value: 0}},
			Raw: []sav.DocumentRawData{
				{Name: "U54", Bytes: []byte{3, 0, 0, 0}},
				{Name: "U58", Bytes: binary.LittleEndian.AppendUint32(nil, phase)},
				{Name: "U50", Bytes: []byte{0xc, 0, 0, 0}},
				{Name: "U158", Bytes: order},
			},
		}
	}
	state := &SnapshotSAVDocument{
		Document: &sav.DocumentData{Objects: []sav.DocumentRecordData{record(11, 22, 7, 2, 22), record(22, 0, 0, 0, 0)}},
		Actors:   []SnapshotSAVActor{{EntityID: 1, ObjectIndex: 1}, {EntityID: 2, ObjectIndex: 2}},
	}
	ms := &Mission{World: w}
	if err := importSavedActorActions(ms, state); err != nil {
		t.Fatal(err)
	}
	return state, ms
}

func restoredOrderFields(t *testing.T, state *SnapshotSAVDocument) (target, phase, countdown, credit uint32) {
	t.Helper()
	r := &state.Document.Objects[0]
	raw, err := savedMotionRaw(r, "U58", 4)
	if err != nil {
		t.Fatal(err)
	}
	get := func(name string) uint32 {
		v, err := savedStructureValue(r, name)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	return get("U5C"), binary.LittleEndian.Uint32(raw), get("U6C"), get("U40")
}

// A restored attack on a body below the targetable floor is dropped by the
// World. A save before the World advances keeps the loaded order fields, so the
// order is not left half cleared; once the World advances they follow the
// World, and the active word still names the last victim (UNIT-625).
func TestProjectSavedActorActionsKeepsLoadedOrderOfADroppedTargetUntilTheFirstTick(t *testing.T) {
	state, ms := restoredOrderFixture(t)
	for _, e := range ms.World.Entities() {
		if e.ID == 1 && e.HasAttackTarget {
			t.Fatalf("the World kept an attack on a body: %+v", e)
		}
	}
	if err := projectSavedActorActions(state, ms.World, nil); err != nil {
		t.Fatal(err)
	}
	if target, phase, countdown, credit := restoredOrderFields(t, state); target != 22 || phase != 7 || countdown != 2 || credit != 22 {
		t.Fatalf("loaded order fields were rewritten: target %d phase %d countdown %d credit %d", target, phase, countdown, credit)
	}
	sim.Step(ms.World, nil)
	if err := projectSavedActorActions(state, ms.World, nil); err != nil {
		t.Fatal(err)
	}
	if target, phase, countdown, credit := restoredOrderFields(t, state); target != 22 || phase != 0 || countdown != 0 {
		t.Fatalf("order fields outlived the first tick: target %d phase %d countdown %d credit %d", target, phase, countdown, credit)
	}
}

// A hero saved on a move order carries the key of his last victim in order+0c
// and in the action's target word; LOAD keeps the move and restores no attack
// from that key, while the same record under a pending attack restores it
// (AI-1252, SAV-1638, UNIT-625).
func TestImportSavedActorActionsRestoresNoAttackForAMoveOrder(t *testing.T) {
	for _, c := range []struct {
		name       string
		state, ord uint8
		attack     bool
	}{{"move order", 1, 1, false}, {"engage order", 1, 5, true}} {
		t.Run(c.name, func(t *testing.T) {
			hero := sim.Entity{ID: 1, X: 4, Y: 4, HP: 40, MaxHP: 40}
			goblin := sim.Entity{ID: 2, X: 6, Y: 4, HP: 40, MaxHP: 40}
			w, err := sim.NewWorld(1, sim.Bounds{Width: 8, Height: 8}, sim.ModeCanonical, nil, []sim.Entity{hero, goblin})
			if err != nil {
				t.Fatal(err)
			}
			order := make([]byte, 148)
			order[8], order[9], order[10], order[11] = c.ord, 3, 7, 7
			binary.LittleEndian.PutUint32(order[0x0c:], 22)
			record := func(identity, target uint32) sav.DocumentRecordData {
				return sav.DocumentRecordData{Class: "Human",
					Values: []sav.DocumentValueData{{Name: "Identity", Value: identity}, {Name: "Stage", Value: 0},
						{Name: "U5C", Value: target}, {Name: "U6C", Value: 0}, {Name: "U40", Value: 0}, {Name: "U48", Value: 0}, {Name: "U136", Value: 0}},
					Raw: []sav.DocumentRawData{
						{Name: "U54", Bytes: []byte{1, 0, 0, 0}},
						{Name: "U58", Bytes: []byte{0, 0, 0, 0}},
						{Name: "U50", Bytes: []byte{c.state, 0, 0, 0}},
						{Name: "U158", Bytes: order},
					},
				}
			}
			state := &SnapshotSAVDocument{
				Document: &sav.DocumentData{Objects: []sav.DocumentRecordData{record(11, 22), record(22, 0)}},
				Actors:   []SnapshotSAVActor{{EntityID: 1, ObjectIndex: 1}, {EntityID: 2, ObjectIndex: 2}},
			}
			if err := importSavedActorActions(&Mission{World: w}, state); err != nil {
				t.Fatal(err)
			}
			for _, e := range w.Entities() {
				if e.ID == 1 && e.HasAttackTarget != c.attack {
					t.Fatalf("%s: the hero holds an attack on actor %d: %v, want %v", c.name, e.AttackTarget, e.HasAttackTarget, c.attack)
				}
			}
			// The registry import puts the saved move in force at once, before
			// the first group tick.
			saved := sim.SavedActorOrder{Entity: 1, State: 1}
			copy(saved.Raw[:], order)
			if err := w.ImportOriginalGroups(nil, []sim.SavedActorOrder{saved}); err != nil {
				t.Fatal(err)
			}
			for _, e := range w.Entities() {
				if moving := e.ID == 1 && e.HasTarget && e.TargetX == 7 && e.TargetY == 7; e.ID == 1 && moving != !c.attack {
					t.Fatalf("%s: the hero walks to (%d,%d)/%v, want a walk to (7,7): %v", c.name, e.TargetX, e.TargetY, e.HasTarget, !c.attack)
				}
			}
		})
	}
}
