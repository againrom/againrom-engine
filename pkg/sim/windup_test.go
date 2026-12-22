package sim

import "testing"

// windUpOf runs an Attack order from a ranged fighter at distance and returns
// the updates between the swing start and the first blow, and the flight term
// of that swing.
func windUpOf(t *testing.T, second bool, charge int32, distance int32, foeOwner uint32) (ticks int, term int64) {
	t.Helper()
	fighter := asFighter(asHero, SelfSlot, 20, 40)
	fighter.Reach = uint8(distance)
	foe := asFoe(asFoeA, 20+distance, 40)
	foe.Owner = foeOwner
	w := asWorld(t, second, fighter, foe)
	w.entities[0].AttackCharge = charge
	cmds := []Command{Attack(asHero, asFoeA)}
	load := 0
	for k := 1; k <= 600; k++ {
		Step(w, cmds)
		cmds = nil
		if load == 0 && w.entities[0].AttackPhase == AttackCharging {
			load = k
			term = w.rangedExtra(w.entities[0], w.entities[1])
			if w.game.blow.ownerlessNoFlight && foeOwner == 0 {
				term = 0
			}
		}
		if w.entities[1].HP != 1000 {
			return k - load, term
		}
	}
	t.Fatalf("second=%v: no blow in 600 updates (load %d)", second, load)
	return 0, 0
}

// The second game stores the charge byte plus the flight term as one byte, so
// a sum of 256 or more wraps; the first game counts the whole sum.
func TestWindUpSumWrapsAsAByteInTheSecondGame(t *testing.T) {
	for _, second := range []bool{false, true} {
		ticks, term := windUpOf(t, second, 250, 10, asSide)
		if term < 6 {
			t.Fatalf("flight term %d does not wrap a charge of 250", term)
		}
		want := 250 + int(term)
		if second {
			want &= 0xff
		}
		if ticks != want {
			t.Errorf("second=%v: blow %d updates after the load, want %d", second, ticks, want)
		}
	}
}

// A sum of exactly 256 stores 0 and waits the full 256 steps.
func TestWindUpSumOfExactly256WaitsTwoHundredFiftySixSteps(t *testing.T) {
	_, term := windUpOf(t, true, 1, 10, asSide)
	ticks, _ := windUpOf(t, true, int32(256-term), 10, asSide)
	if ticks != 256 {
		t.Errorf("charge %d plus term %d: blow after %d updates, want 256", 256-term, term, ticks)
	}
}

// A target with no owner adds no flight term in the second game.
func TestOwnerlessTargetAddsNoFlightTermInTheSecondGame(t *testing.T) {
	ticks, _ := windUpOf(t, true, 5, 10, 0)
	if ticks != 5 {
		t.Errorf("ownerless target: blow %d updates after the load, want the charge byte 5", ticks)
	}
	owned, term := windUpOf(t, true, 5, 10, asSide)
	if owned != 5+int(term) {
		t.Errorf("owned target: blow %d updates after the load, want %d", owned, 5+int(term))
	}
}

// A swing already counting down lands on a body another fighter took to -10
// and pays no award; the second game only.
func TestWindUpLandsOnABodyAnotherFighterFelledInTheSecondGame(t *testing.T) {
	for _, second := range []bool{true} {
		slow := asFighter(asHero, SelfSlot, 30, 40)
		slow.AttackCharge = 20
		quick := asFighter(asFoeB, SelfSlot, 32, 40)
		quick.AttackCharge, quick.DamageBase = 1, 20
		foe := asFoe(asFoeA, 31, 40)
		foe.HP, foe.MaxHP = 5, 5
		w := asWorld(t, second, slow, foe, quick)
		Step(w, []Command{Attack(asHero, asFoeA)})
		for k := 0; k < 3; k++ {
			Step(w, nil)
		}
		Step(w, []Command{Attack(asFoeB, asFoeA)})
		felled := -1
		for k := 0; k < 60 && felled < 0; k++ {
			Step(w, nil)
			if !w.entities[1].OrdinaryTargetable() {
				felled = k
			}
		}
		if felled < 0 {
			t.Fatalf("second=%v: the foe was never taken to -10 (hp %d)", second, w.entities[1].HP)
		}
		hp := w.entities[1].HP
		if w.entities[0].AttackPhase != AttackCharging {
			t.Fatalf("second=%v: the wound-up swing was dropped at the crossing", second)
		}
		for k := 0; k < 40; k++ {
			Step(w, nil)
		}
		if w.entities[1].HP >= hp {
			t.Errorf("second=%v: body health %d -> %d, the wound-up swing did not land", second, hp, w.entities[1].HP)
		}
		if w.entities[0].HasAttackTarget {
			t.Errorf("second=%v: the swing keeps its order after landing", second)
		}
	}
}
