package game

import (
	"encoding/binary"
	"fmt"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// castEntryFront holds the player's caster at (10,10) and its ally 15 cells
// off, with a heal at the ally (kind 8) or an area spell at the ally's cell
// (kind 9) ordered out of reach and approached for six ticks.
func castEntryFront(t *testing.T, cell bool) *FrontEnd {
	t.Helper()
	f := castOrderFront(t)
	actors := f.live.world.Entities()
	actors[1].X = 25
	actors[0].Humanoid, actors[0].TypeID, actors[0].Class = true, 50, 50
	f.Table.Humans.(dbCollection)[5].params[16] = 50
	w, err := sim.NewSpelledWorld(1, f.live.world.Bounds(), sim.ModeCanonical, nil, actors, nil, mapload.SpellRules(f.Table))
	if err != nil {
		t.Fatal(err)
	}
	// A live Human holds the item part of its speed modifier its map open
	// stored (DIV-2760); its loadout gives none.
	w.SeedItemSpeed(1, 0)
	f.live.world, f.live.mission.state.World = w, w
	command := sim.Cast(1, 2, 6)
	if cell {
		command = sim.CastAt(1, 3, sim.CellPoint{X: 25, Y: 10})
	}
	sim.Step(w, []sim.Command{command})
	for range 6 {
		sim.Step(w, nil)
	}
	if books := w.Actions().Books; len(books) != 1 || books[0].Phase != sim.BookPhaseApproach {
		t.Fatalf("set-up: no armed approach: %+v", books)
	}
	return f
}

func castEntryActor(t *testing.T, w *sim.World) sim.Entity {
	t.Helper()
	e, ok := w.Entity(1)
	if !ok {
		t.Fatal("no caster")
	}
	return e
}

// castEntryMover is the caster's mover bytes and its target's document
// identity in doc.
func castEntryMover(t *testing.T, doc sav.DocumentData, a *currentActionData) ([]byte, uint32) {
	t.Helper()
	record := castOrderRecord(t, doc, a, 1)
	target := castOrderRecord(t, doc, a, 2)
	key, err := savedStructureValue(&target, "Identity")
	if err != nil {
		t.Fatal(err)
	}
	return savedRecordRawForTest(t, record, "U154"), key
}

// castEntryLockstep steps both worlds until the cast lands, requiring the
// same caster cell and World hash on every tick.
func castEntryLockstep(t *testing.T, live, cold *sim.World, cell bool) {
	t.Helper()
	for tick := 1; tick <= 300; tick++ {
		events := sim.StepObserved(live, nil)
		sim.Step(cold, nil)
		a, b := castEntryActor(t, live), castEntryActor(t, cold)
		if a.X != b.X || a.Y != b.Y || live.Hash() != cold.Hash() {
			t.Fatalf("tick %d: loaded caster at %d,%d, uninterrupted at %d,%d", tick, b.X, b.Y, a.X, a.Y)
		}
		for _, ev := range events {
			if ev.Caster == 1 && ev.AtCell == cell {
				return
			}
		}
	}
	t.Fatal("the approached cast never landed")
}

// SAVE during a cast approach writes the fields the original's approach
// stores: the pursuit search for the target on the actor path, mover +0x6c
// on the point path (MAGIC-538, SAV-1465). LOAD reads them back and the
// approach continues to the same next step.
func TestCastApproachSAVCarriesItsMoverFields(t *testing.T) {
	for _, cell := range []bool{false, true} {
		t.Run(fmt.Sprintf("cell=%v", cell), func(t *testing.T) {
			f := castEntryFront(t, cell)
			w := f.live.world
			want := castEntryActor(t, w)
			raw, doc, actions := saveCurrentEffect(t, f)
			m, key := castEntryMover(t, doc, actions)
			p := want.Pursuit
			if cell {
				if m[0x6c] != 1 {
					t.Fatalf("point path: mover +0x6c = %d, want 1", m[0x6c])
				}
			} else {
				end, aim := uint16(p.EndX)|uint16(p.EndY)<<8, uint16(p.AimX)|uint16(p.AimY)<<8
				if !p.Held || p.Victim != 2 || binary.LittleEndian.Uint32(m[0x7c:]) != key ||
					binary.LittleEndian.Uint16(m[0x8a:]) != p.Count || binary.LittleEndian.Uint16(m[0x8c:]) != aim ||
					binary.LittleEndian.Uint16(m[0x74:]) != aim || binary.LittleEndian.Uint16(m[0x76:]) != end ||
					m[0x09] != p.Passes || m[0x78] != want.Walk.Age || m[0x6c] != 0 {
					t.Fatalf("actor path: mover % x, search %+v, target key %#x", m[0x6c:0x90], p, key)
				}
			}
			cold := openCurrentEffectSave(t, f, raw)
			got := castEntryActor(t, cold.live.world)
			if got.Pursuit != want.Pursuit || got.HasTarget != want.HasTarget || got.TargetX != want.TargetX || got.TargetY != want.TargetY {
				t.Fatalf("loaded search %+v walk %v (%d,%d), want %+v %v (%d,%d)", got.Pursuit, got.HasTarget, got.TargetX, got.TargetY,
					want.Pursuit, want.HasTarget, want.TargetX, want.TargetY)
			}
			castEntryLockstep(t, w, cold.live.world, cell)
		})
	}
}

// A SAV standing for the original's mid-approach: the actor path's mover
// holds a search for the target this build did not write, the point path's
// +0x6c = 1. LOAD adopts the search, the approach goes on and the cast lands;
// a SAVE after LOAD keeps +0x6c (MAGIC-538, SAV-1465).
func TestAnOriginalSAVMidCastApproachLoadsAndContinues(t *testing.T) {
	for _, cell := range []bool{false, true} {
		t.Run(fmt.Sprintf("cell=%v", cell), func(t *testing.T) {
			f := castEntryFront(t, cell)
			_, doc, actions := saveCurrentEffect(t, f)
			m, key := castEntryMover(t, doc, actions)
			caster := castEntryActor(t, f.live.world)
			end := uint16(caster.X+3) | uint16(caster.Y)<<8
			aim := uint16(25) | uint16(10)<<8
			if cell {
				clear(m[0x7c:0x80])
			} else {
				binary.LittleEndian.PutUint32(m[0x7c:], key)
				binary.LittleEndian.PutUint16(m[0x8a:], 7)
				binary.LittleEndian.PutUint16(m[0x8c:], aim)
				binary.LittleEndian.PutUint16(m[0x74:], aim)
				binary.LittleEndian.PutUint16(m[0x76:], end)
				m[0x09], m[0x78] = 2, 0
			}
			patched, err := sav.EncodeDocumentData(doc)
			if err != nil {
				t.Fatal(err)
			}
			cold := openCurrentEffectSave(t, f, patched)
			w := cold.live.world
			if p := castEntryActor(t, w).Pursuit; !cell && (!p.Held || p.Victim != 2 || p.Count != 7 || p.Passes != 2 ||
				p.EndX != caster.X+3 || p.EndY != caster.Y || p.AimX != 25 || p.AimY != 10) {
				t.Fatalf("loaded search %+v, want the mover's", p)
			}
			if cell {
				_, again, againActions := saveCurrentEffect(t, cold)
				if m, _ := castEntryMover(t, again, againActions); m[0x6c] != 1 {
					t.Fatalf("SAVE after LOAD: mover +0x6c = %d, want 1", m[0x6c])
				}
			}
			start := castEntryActor(t, w).X
			for tick := 1; tick <= 300; tick++ {
				for _, ev := range sim.StepObserved(w, nil) {
					if ev.Caster == 1 && ev.AtCell == cell {
						if castEntryActor(t, w).X <= start {
							t.Fatal("the loaded caster cast without walking on")
						}
						return
					}
				}
			}
			t.Fatal("the loaded approach never cast")
		})
	}
}
