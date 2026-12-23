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
			if foeOwner == 0 {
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

// The charge byte plus the flight term is stored as one byte, so a sum of 256
// or more wraps (AI-1540, R2-ENGINE-2918).
func TestWindUpSumWrapsAsAByte(t *testing.T) {
	for _, second := range []bool{false, true} {
		ticks, term := windUpOf(t, second, 250, 10, asSide)
		if term < 6 {
			t.Fatalf("flight term %d does not wrap a charge of 250", term)
		}
		if want := (250 + int(term)) & 0xff; ticks != want {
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

// A target with no owner adds no flight term (MAGIC-842, R2-ENGINE-2919).
func TestOwnerlessTargetAddsNoFlightTerm(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		ticks, _ := windUpOf(t, second, 5, 10, 0)
		if ticks != 5 {
			t.Errorf("ownerless target: blow %d updates after the load, want the charge byte 5", ticks)
		}
		owned, term := windUpOf(t, second, 5, 10, asSide)
		if owned != 5+int(term) {
			t.Errorf("owned target: blow %d updates after the load, want %d", owned, 5+int(term))
		}
	})
}

// A swing already counting down lands on a body another fighter took to -10
// and pays no award (AI-640, R2-ENGINE-2911).
func TestWindUpLandsOnABodyAnotherFighterFelled(t *testing.T) {
	for _, second := range []bool{false, true} {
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
		if q := w.entities[2]; !q.HasAttackTarget || q.AttackTarget != asFoeA {
			t.Errorf("second=%v: the killer dropped the body before the AI slot", second)
		}
		for k := 0; k < 40; k++ {
			Step(w, nil)
		}
		if w.entities[1].HP >= hp {
			t.Errorf("second=%v: body health %d -> %d, the wound-up swing did not land", second, hp, w.entities[1].HP)
		}
		if w.entities[0].HasAttackTarget || w.entities[2].HasAttackTarget {
			t.Errorf("second=%v: an attacker keeps the body past the AI slot", second)
		}
	}
}
