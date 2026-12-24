package sim

import (
	"encoding/binary"
	"fmt"
	"testing"
)

// castKindWorld holds a creature at (2,4) on a 20x10 map whose one spell of
// reach 3 aims at its victim at (12,4), or at the victim's cell. walled
// blocks the eight cells round the creature, so every route search from its
// cell comes back empty; second builds the second game's world. owner owns
// the creature.
func castKindWorld(t *testing.T, atCell, walled, second bool, owner uint32) *World {
	t.Helper()
	var script *Script
	if second {
		var err error
		if script, err = NewROM2Script(nil, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	b := Bounds{Width: 20, Height: 10}
	grid := make([]byte, b.Width*b.Height)
	for y := int32(3); walled && y <= 5; y++ {
		for x := int32(1); x <= 3; x++ {
			if x != 2 || y != 4 {
				grid[y*b.Width+x] = blockGround
			}
		}
	}
	short := hlArrow()
	short.MaxRange = 3
	rules, slots := []SpellRule{short}, creatureCertain
	book, known := creatureShortBook()
	if atCell {
		rules = creatureAimRules()
		rules[1].MaxRange = 3
		book, known = creatureBookOf(map[uint32]uint8{2: 3})
		slots = creatureCertainSlot(2)
	}
	creature := engFighter(1, owner, 2, 4)
	creature.Book, creature.KnownSpells, creature.CreatureSpells = book, known, slots
	creature.ScanRange = 20
	victim := engFighter(2, 3, 12, 4)
	victim.HP, victim.MaxHP, victim.DamageBase = 5000, 5000, 0
	rel := engRel(t, [3]uint32{owner, 3, relationHostile}, [3]uint32{3, owner, relationLocked})
	w, err := NewStockedSpelledWorld(1, b, ModeCanonical, Terrain{Block: grid}, []Entity{creature, victim}, script, rel, nil, nil, rules)
	if err != nil {
		t.Fatal(err)
	}
	wakeGroups(w)
	return w
}

// A creature's cast approach holds the cast's pending kind, 8 with its target
// and spell or 9 with its cell, in place of the acquisition it held, and
// walks. A refused route search clears the kind to 0, which ends the cast, and
// the reacquisition finds no victim in reach and idles the pursuit on its
// victim (MAGIC-569, AI-1163, MAGIC-239). In the second game, whose creature
// draw arms no approach here, the player's cast approach holds the same kind
// and a refused route clears it, while the order stands (R2-ENGINE-3687).
func TestACreatureCastApproachHoldsItsKindUntilARefusedRouteClearsIt(t *testing.T) {
	for _, atCell := range []bool{false, true} {
		t.Run(fmt.Sprintf("second game/cell=%v", atCell), func(t *testing.T) {
			cmd := Cast(1, 2, 1)
			if atCell {
				cmd = CastAt(1, 2, CellPoint{X: 12, Y: 4})
			}
			w := castKindWorld(t, atCell, false, true, SelfSlot)
			stepRead(w, []Command{cmd})
			if _, armed := castApproachArmed(w, 1); !armed || w.PendingCastKind(1) != CastOrderKind(atCell) {
				t.Fatalf("the player's approach holds kind %d, want %d: %+v", w.PendingCastKind(1), CastOrderKind(atCell), w.bookCasts)
			}
			w = castKindWorld(t, atCell, true, true, SelfSlot)
			stepRead(w, []Command{cmd})
			if _, armed := castApproachArmed(w, 1); armed || w.PendingCastKind(1) != 0 {
				t.Fatalf("a refused route left kind %d: %+v", w.PendingCastKind(1), w.bookCasts)
			}
			if k, ok := w.bookCastIndex(1); !ok || w.bookCasts[k].Phase != bookRefused {
				t.Fatalf("a refused route ended the player's cast order: %+v", w.bookCasts)
			}
		})
		t.Run(fmt.Sprintf("first game/cell=%v", atCell), func(t *testing.T) {
			w := castKindWorld(t, atCell, false, false, 2)
			c := &w.entities[indexOfEntity(w.entities, 1)]
			c.HasAttackTarget, c.AttackTarget, c.AttackTargetKind, c.AcquirePursuit = true, 2, AttackTargetUnit, true
			engRun(w, 1)
			cast, armed := castApproachArmed(w, 1)
			if !armed || cast.AtCell != atCell || !atCell && (cast.Target != 2 || cast.Spell != 1) || atCell && cast.Spell != 2 {
				t.Fatalf("no armed approach at the victim: %+v", w.bookCasts)
			}
			if e := creatureEntity(w); w.PendingCastKind(1) != CastOrderKind(atCell) || e.AcquirePursuit || e.PursuitIdle {
				t.Fatalf("the approach holds kind %d, acquisition %v, idle %v; want kind %d alone",
					w.PendingCastKind(1), e.AcquirePursuit, e.PursuitIdle, CastOrderKind(atCell))
			}
			for range 2 {
				Step(w, nil)
			}
			if x := creatureEntity(w).X; x <= 2 {
				t.Fatalf("the creature stood at x %d instead of walking its approach", x)
			}

			w = castKindWorld(t, atCell, true, false, 2)
			engRun(w, 1)
			e := creatureEntity(w)
			if _, armed := castApproachArmed(w, 1); armed || w.PendingCastKind(1) != 0 {
				t.Fatalf("a refused route left the approach armed: kind %d, %+v", w.PendingCastKind(1), w.bookCasts)
			}
			if !e.HasAttackTarget || e.AttackTarget != 2 || !e.PursuitIdle || e.X != 2 || e.Y != 4 {
				t.Fatalf("after the refusal: victim %v/%d, idle %v at (%d,%d); want an idle pursuit of 2 at (2,4)",
					e.HasAttackTarget, e.AttackTarget, e.PursuitIdle, e.X, e.Y)
			}
		})
	}
}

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
