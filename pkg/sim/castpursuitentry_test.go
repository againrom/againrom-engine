package sim

import (
	"encoding/binary"
	"testing"
)

// castApproachArmed is caster id's armed approach, if it holds one.
func castApproachArmed(w *World, id EntityID) (bookCast, bool) {
	k, ok := w.bookCastIndex(id)
	if !ok || w.bookCasts[k].Phase != bookApproach {
		return bookCast{}, false
	}
	return w.bookCasts[k], true
}

// A creature's cast at a unit out of reach enters the pursuit for its target:
// the search holds the target, re-aims at the cell the target walked to, and
// the creature never loads a strike before the cast starts in reach
// (MAGIC-538).
func TestACreatureCastAtAMovingUnitPursuesItsTargetAndCastsWithoutStriking(t *testing.T) {
	short := hlArrow()
	short.MaxRange = 3
	book, known := creatureShortBook()
	w := creatureWorld(t, []SpellRule{short}, creatureCertain, known, book)
	vi := indexOfEntity(w.entities, 2)
	w.entities[vi].X = 12
	w.entities[indexOfEntity(w.entities, 1)].ScanRange = 20
	engRun(w, 1)
	c, armed := castApproachArmed(w, 1)
	if !armed || c.AtCell || c.Target != 2 {
		t.Fatalf("the cast at a unit out of reach armed no approach: %+v", w.bookCasts)
	}
	Step(w, []Command{MoveTo(2, CellPoint{X: 12, Y: 9})})
	first := creatureEntity(w).Pursuit
	reaimed, started := false, false
	for tick := 0; tick < 400 && !started; tick++ {
		Step(w, nil)
		e := creatureEntity(w)
		if e.AttackPhase != AttackReady {
			t.Fatalf("tick %d: the creature loaded a strike during its cast approach", tick)
		}
		if _, armed := castApproachArmed(w, 1); armed {
			if !e.Pursuit.Held || e.Pursuit.Victim != 2 {
				t.Fatalf("tick %d: the approach's search is %+v, want one held for the target", tick, e.Pursuit)
			}
			reaimed = reaimed || e.Pursuit.AimX != first.AimX || e.Pursuit.AimY != first.AimY
		}
		if k, ok := w.bookCastIndex(1); ok && w.bookCasts[k].Phase == bookCharging {
			started = true
		}
	}
	if !started {
		t.Fatal("the creature never started its cast")
	}
	if !reaimed {
		t.Error("the pursuit never re-aimed at the cell the target walked to")
	}
	if d := creatureEntity(w).chebyshevToEntity(w.entities[vi]); d > 3 {
		t.Errorf("the cast started %d cells from its target, past the reach 3", d)
	}
}

// cellApproachWorld holds a creature at (5,5) whose area spell of reach 3
// aims at its victim's cell (13,5) and has armed its approach.
func cellApproachWorld(t *testing.T) *World {
	t.Helper()
	rules := creatureAimRules()
	rules[1].MaxRange = 3
	book, known := creatureBookOf(map[uint32]uint8{2: 3})
	w := creatureWorld(t, rules, creatureCertainSlot(2), known, book)
	w.entities[indexOfEntity(w.entities, 2)].X = 13
	w.entities[indexOfEntity(w.entities, 1)].ScanRange = 20
	engRun(w, 1)
	return w
}

// A creature's cast at a cell out of reach walks to the cell, not to the
// victim it was drawn for, and keeps its attack order on the victim; SAVE
// stores mover +0x6c = 1 and leaves the walk its own counters (MAGIC-538).
func TestACreatureCastAtACellWalksToTheCellNotTheVictim(t *testing.T) {
	w := cellApproachWorld(t)
	c, armed := castApproachArmed(w, 1)
	if !armed || !c.AtCell {
		t.Fatalf("the cast at a cell out of reach armed no approach: %+v", w.bookCasts)
	}
	Step(w, []Command{MoveTo(2, CellPoint{X: 17, Y: 14})})
	e := creatureEntity(w)
	var m [MoverLen]byte
	w.ProjectPursuit(e, &m, func(EntityID) uint32 { return 0 }, func(uint32) bool { return false })
	if m[0x6c] != 1 {
		t.Errorf("SAVE of a cell approach stores +0x6c = %d, want 1", m[0x6c])
	}
	if w.pursuitWalkOf(e).searched {
		t.Error("a walk to the cell counts as the held search's walk")
	}
	startX := e.X
	for range scriptCycle - 2 {
		Step(w, nil)
		e := creatureEntity(w)
		if _, armed := castApproachArmed(w, 1); !armed {
			break
		}
		if !e.HasAttackTarget || e.AttackTarget != 2 {
			t.Fatal("the cell approach dropped the attack order on the victim")
		}
		if !e.HasTarget || e.TargetX != c.X || e.TargetY != c.Y {
			t.Fatalf("the creature walks to (%d,%d), want the cast's cell (%d,%d)", e.TargetX, e.TargetY, c.X, c.Y)
		}
		if e.Y > c.Y+1 {
			t.Fatalf("the creature turned toward the victim: at (%d,%d), cell (%d,%d)", e.X, e.Y, c.X, c.Y)
		}
	}
	if x := creatureEntity(w).X; x <= startX {
		t.Fatalf("the creature did not walk toward the cell: x %d from %d", x, startX)
	}
}

// SAVE of a cast approach at a unit writes the search for the target in the
// mover; the identity map gives it back on LOAD (SAV-1465, MAGIC-538).
func TestACastPursuitEntryProjectsItsSearch(t *testing.T) {
	w := approachWorld(t)
	armApproach(t, w, Cast(1, 2, 1))
	for range 20 {
		Step(w, nil)
	}
	e := spAt(t, w, 1)
	if _, armed := castApproachArmed(w, 1); !armed || !e.Pursuit.Held || e.Pursuit.Victim != 2 {
		t.Fatalf("the player's cast at a unit holds search %+v", e.Pursuit)
	}
	var m [MoverLen]byte
	w.ProjectPursuit(e, &m, func(id EntityID) uint32 { return 0x5000 + uint32(id) }, func(uint32) bool { return true })
	p := e.Pursuit
	aim, end := packedCell(p.AimX, p.AimY), packedCell(p.EndX, p.EndY)
	if binary.LittleEndian.Uint32(m[0x7c:]) != 0x5002 || binary.LittleEndian.Uint16(m[0x8a:]) != p.Count ||
		binary.LittleEndian.Uint16(m[0x74:]) != aim || binary.LittleEndian.Uint16(m[0x76:]) != end || m[0x09] != p.Passes || m[0x6c] != 0 {
		t.Fatalf("mover % x for search %+v", m[0x6c:0x90], p)
	}
}

// A creature's cell approach reloads from the byte form and continues as the
// uninterrupted world does.
func TestACreatureCellApproachRoundTrips(t *testing.T) {
	w := cellApproachWorld(t)
	Step(w, nil)
	if _, armed := castApproachArmed(w, 1); !armed {
		t.Fatal("no cell approach to reload")
	}
	back := worldRoundTripForTest(t, w)
	for tick := range 200 {
		Step(w, nil)
		Step(back, nil)
		if w.Hash() != back.Hash() {
			t.Fatalf("the reloaded world diverged at tick %d", tick)
		}
	}
}
