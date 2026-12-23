package sim

import (
	"encoding/binary"
	"testing"
)

// TestAnOrderRunsOnAsTheOriginalsRecordSays covers four small rules of an
// order in progress: a paid cast that does nothing recovers (MAGIC-540), a
// strike counts its passes in the order's record (AI-1512), Roam leaves a
// running order alone (AI-1624), and a loaded pursuit counts the file's static
// list, not its near one (SAV-1590).
func TestAnOrderRunsOnAsTheOriginalsRecordSays(t *testing.T) {
	for _, second := range []bool{false, true} {
		for _, lost := range []string{"off the map", "a downed target finished off", "a target of Drain Life killed"} {
			w := turningPaymentWorld(t, second)
			heading := w.headingBetween(w.entities[0], w.entities[1])
			w.entities[0].Facing, w.entities[0].DesiredFacing = heading, heading
			w.entities[1].DyingTime = 20
			switch lost {
			case "a downed target finished off":
				w.entities[1].HP = -5
				w.clearFelled(1)
				w.entities[1].Dwell = 0
			case "a target of Drain Life killed":
				for k := range w.spells {
					if w.spells[k].ID == 1 {
						w.spells[k].Arm = 11
					}
				}
			}
			Step(w, []Command{Cast(1, 2, 1)})
			k, ok := w.bookCastIndex(1)
			if !ok || !w.bookCasts[k].Paid {
				t.Fatalf("second %v, %s: the fixture needs a paid cast, holds %+v", second, lost, w.bookCasts)
			}
			left := int(w.bookCasts[k].Remaining)
			if lost == "off the map" {
				w.entities[1].OffMap = true
			} else {
				w.entities[1].HP = -30
				w.clearFelled(1)
			}
			mana, steps := w.entities[0].Mana, 0
			for held := true; held && steps < 60; steps++ {
				Step(w, nil)
				_, held = w.bookCastIndex(1)
			}
			if steps != left || w.entities[0].CastWait == 0 || w.entities[0].Mana > mana {
				t.Errorf("second %v, %s: the paid cast ends after %d steps of %d, wait %d, mana %d of %d", second, lost, steps, left, w.entities[0].CastWait, w.entities[0].Mana, mana)
			}
		}

		// A creature's recovery outlives the teardown of its target.
		w := turningPaymentWorld(t, second)
		w.entities[1].HP, w.entities[1].Decay, w.entities[1].Dwell = -30, DecayBones, 0
		w.bookCasts = []bookCast{{Caster: 1, Target: 2, Spell: 1, Phase: bookRelaxing, Remaining: 5, Complete: true, Retained: true}}
		if w.clearInvalidTargetReferences(2); w.entities[0].CastWait != 5 {
			t.Errorf("second %v: a lost target leaves %d steps of the recovery, want 5", second, w.entities[0].CastWait)
		}

		// An automatic cast short of mana ends without a stand order.
		w = turningPaymentWorld(t, second)
		g := w.savedGroupFor(1)
		g.AI[0x20] = orderStandGround
		if !w.beginBookCast(0, castAim{target: 2}, 1, false) {
			t.Fatal("the automatic cast was refused")
		}
		w.entities[0].Mana, w.entities[0].ManaRegenPeriod = 1, 0
		for k := 0; k < 60 && len(w.bookCasts) != 0; k++ {
			w.advanceTurns()
			w.stepBookCasts(nil, nil)
		}
		if g := w.savedGroupFor(1); len(w.bookCasts) != 0 || g.AI[0x20] != orderStandGround {
			t.Errorf("second %v: the short automatic cast leaves %+v and Group order %d", second, w.bookCasts, g.AI[0x20])
		}
	}

	w := lcBuild(t, 3, false, 0)
	i := indexOfEntity(w.entities, lcArcherID)
	first := w.savedOrder(lcArcherID).Raw[0x15]
	for n := byte(1); n <= 3; n++ {
		w = retreatRoundTrip1089(t, w)
		Step(w, nil)
		if w.entities[i].AttackPhase == AttackReady {
			t.Fatal("the fixture's strike ended")
		}
		if got := w.savedOrder(lcArcherID).Raw[0x15]; got != first+n {
			t.Errorf("a strike's record counts %d passes, want %d", got, first+n)
		}
	}

	w = lcBuild(t, 3, false, 0)
	w.entities[i].clearAttack()
	w.entities[i].HasTarget, w.entities[i].TargetX, w.entities[i].TargetY = true, 14, 20
	w.syncSavedDestination(i)
	w.cmdGroupRoam(lcGroup)
	if e := w.entities[i]; !e.HasTarget || e.TargetX != 14 || e.TargetY != 20 {
		t.Errorf("Roam left the running walk at (%d,%d) %t", e.TargetX, e.TargetY, e.HasTarget)
	}
	// The Group's next pass finds no foe and sends the member on (AI-MOVE-023).
	w.runInstant(relationInstant(3, 2, 2))
	regDecide(t, w, 3, lcGroup, []int{i})
	if e := w.entities[i]; !e.HasTarget || e.TargetX != 14 || e.TargetY != 20 {
		t.Errorf("the pass after Roam left the walk at (%d,%d) %t", e.TargetX, e.TargetY, e.HasTarget)
	}
	// A loaded strike of a member outlives both and lands.
	w = lcBuild(t, 3, false, 0)
	w.cmdGroupRoam(lcGroup)
	regDecide(t, w, 3, lcGroup, []int{i})
	lcRequireRetained(t, w, lcArcherID, lcVictimID)
	lcBlowFirst(t, w, lcArcherID, lcVictimID)

	for _, static := range [][]uint16{nil, {packedCell(1, 10), packedCell(2, 10), packedCell(3, 10)}} {
		w = pursuitLine(t, 14)
		at := cbAt(t, w, 1)
		near := []uint16{packedCell(at.X+1, at.Y), packedCell(at.X+2, at.Y)}
		if static != nil {
			static = []uint16{near[0], near[1], packedCell(at.X+3, at.Y)}
		}
		o := w.ensureSavedOrder(indexOfEntity(w.entities, 1))
		o.Raw[8], o.Raw[9] = 5, 0
		var motions []SavedActorMotion
		for _, e := range w.entities {
			here := packedCell(e.X, e.Y)
			m := SavedActorMotion{Entity: e.ID, Position: SavedActorPosition{Cell: here, PackedCell: here, FineX: 128, FineY: 128}, Mover: constructorHead.Record()}
			if e.ID == 1 {
				binary.LittleEndian.PutUint32(m.Mover[0x7c:], 0x5002)
				binary.LittleEndian.PutUint16(m.Mover[0x8a:], 3)
				binary.LittleEndian.PutUint16(m.Mover[0x76:], packedCell(at.X+3, at.Y))
				binary.LittleEndian.PutUint16(m.Mover[0x8c:], packedCell(14, at.Y))
				m.Mover[0x09] = 1
				m.StaticRoute, m.DynamicRoute = static, near
			}
			motions = append(motions, m)
		}
		if err := w.ImportOriginalActorMotions(motions, []SavedActorCell{}, nil); err != nil {
			t.Fatal(err)
		}
		w.ImportOriginalPursuits(map[EntityID]EntityID{1: 2})
		e := cbAt(t, w, 1)
		if got := len(w.Route(1)); got != len(static) || !e.HasTarget || e.TargetX != at.X+3 || !e.Pursuit.Held {
			t.Errorf("static list of %d: the pursuit counts %d and walks to (%d,%d)", len(static), got, e.TargetX, e.TargetY)
		}
		retreatRoundTrip1089(t, w)
	}
}
