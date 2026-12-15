package sim

import (
	"testing"
)

// strikeFixture is a second-game mission start: the hero (slot self), one
// whole guard member (entity 2) of slot 3's Group 1 and a second foe.
func strikeFixture(t *testing.T) *World {
	t.Helper()
	ents := []Entity{engFighterOne(leashHero, SelfSlot, 5, 5)}
	m := engFighterOne(2, leashSlot, 20, 20)
	m.Group, m.ScanRange, m.HP, m.MaxHP, m.Speed = 1, leashSight, 400, 400, leashSpeed
	other := engFighterOne(3, leashSlot, 30, 30)
	other.Group = 2
	ents = append(ents, m, other)
	rel := engRel(t, [3]uint32{leashSlot, SelfSlot, 1}, [3]uint32{SelfSlot, leashSlot, 2})
	w, err := NewRelatedWorld(1, engBounds, ModeCanonical, Terrain{}, ents, secondGameScript(t, nil, nil, nil), rel)
	if err != nil {
		t.Fatal(err)
	}
	if !playsSecondGame(w) {
		t.Fatal("fixture is not the second game")
	}
	h := leashAt(w, leashHero)
	h.HP, h.MaxHP = 4000, 4000
	return w
}

// strikeLeashed leads the member beyond its leash, so the hero's blow finds
// it holding no target.
func strikeLeashed(t *testing.T, w *World, standoff int32) {
	t.Helper()
	leashRun(w, 1)
	for range 3 {
		m := leashAt(w, 2)
		leashMove(t, w, leashHero, m.X+3, m.Y)
		leashRun(w, 1)
	}
	// A member on its route end keeps chasing a hero set beyond sight until the
	// group decides, so the fixture ends the chase the way the decision does.
	w.releaseAttack(indexOfEntity(w.entities, 2))
	m := leashAt(w, 2)
	leashMove(t, w, leashHero, min(m.X+standoff, engBounds.Width-1), m.Y)
	leashRun(w, 1)
}

// Inside the stamp's window the join pass leaves the member alone and the
// member walks to the blow's cell; when the window ends it takes the
// striker (R2-ENGINE-844 cases 1 and 2 precede the target case).
func TestSecondGameStrikeWindowHoldsTheMemberFromAJoinedFoe(t *testing.T) {
	for _, fighting := range []bool{false, true} {
		name := "striker stands on its blow cell"
		if fighting {
			name = "striker keeps attacking"
		}
		t.Run(name, func(t *testing.T) {
			w := strikeFixture(t)
			leashRun(w, 1)
			m := leashAt(w, 2)
			leashMove(t, w, leashHero, m.X+1, m.Y)
			m.MaxHP, m.HP = 4000, 3000
			leashAt(w, leashHero).DamageBase = 1
			o := w.savedOrder(2)
			stamp := w.groupClock()
			o.Strike.Stamped, o.Strike.Stamp = true, stamp
			w.flipOnBlow(indexOfEntity(w.entities, leashHero), indexOfEntity(w.entities, 2), blowDirect)
			w.engageDrew = nil
			if !w.strikeWindow(indexOfEntity(w.entities, 2), o) || !w.joinsFight(indexOfEntity(w.entities, 2)) {
				t.Fatal("fixture: member is not free to join inside the window")
			}
			w.joinSavedEngagedGroups()
			if v, held := engVictim(w, 2); held {
				t.Fatalf("join pass inside the window: victim %d, want none", v)
			}
			for n := 1; ; n++ {
				prev := o.Strike.Away
				if fighting {
					Step(w, []Command{Attack(leashHero, 2)})
				}
				leashRun(w, 1)
				v, held := engVictim(w, 2)
				// A blow landing on the group pass's own update is read by
				// the next pass: the member walks to the cell it held before.
				away := o.Strike.Away
				if o.Strike.Clock+1 >= w.fineClock() {
					away = prev
				}
				if w.groupClock()-stamp < 30 {
					x, y := keyCell(away)
					_, onMap := w.cellIndex(x, y)
					if held || (onMap || m.HasTarget) && !walksTo(w, cell{x, y}) {
						t.Fatalf("group pass %d inside the window: victim %d/%v; want walk to %04x, got %d,%d at %d,%d active=%v", n, v, held, away, m.TargetX, m.TargetY, m.X, m.Y, m.HasTarget)
					}
					continue
				}
				if !held || v != leashHero {
					m := leashAt(w, 2)
					t.Fatalf("group pass %d after the window: victim %d/%v at (%d,%d); want striker", n, v, held, m.X, m.Y)
				}
				break
			}
		})
	}
}

// A stamp just before the block counter's low word wraps ends its window at
// the wrap (R2-ENGINE-3103).
func TestSecondGameStrikeWindowEndsAtTheCounterWrap(t *testing.T) {
	w := strikeFixture(t)
	m := leashAt(w, 2)
	m.MaxHP, m.HP = 4000, 4000
	o := w.savedOrder(2)
	i := indexOfEntity(w.entities, 2)
	w.tick, w.fullTick = uint64(0xfffc)*scriptCycle, 0xfffc
	o.Strike.Stamped, o.Strike.Stamp = true, w.groupClock()
	if !w.strikeWindow(i, o) {
		t.Fatal("window closed at the stamp")
	}
	w.tick, w.fullTick = uint64(0xfffc+9)*scriptCycle, 0xfffc+9
	if w.strikeWindow(i, o) {
		t.Fatal("window open 9 blocks after the stamp across the wrap, want closed at the wrap")
	}
	w.tick, w.fullTick = uint64(0xfffc+3)*scriptCycle, 0xfffc+3
	if !w.strikeWindow(i, o) {
		t.Fatal("window closed 3 blocks after the stamp, before the wrap")
	}
}
