package sim

import "testing"

// chargeOne is e with a charge of one: a charge byte of zero lasts 256
// updates in both games, so a fixture that waits on a blow names its charge.
func chargeOne(e Entity) Entity {
	e.AttackCharge = 1
	return e
}

// firstBlowAfterLoad runs an adjacent Attack order with the given charge and
// returns the advance that loaded the charge and the advance of the first blow.
func firstBlowAfterLoad(t *testing.T, second bool, charge int32) (load, blow int) {
	t.Helper()
	fighter := asFighter(asHero, SelfSlot, 30, 40)
	w := asWorld(t, second, fighter, asFoe(asFoeA, 31, 40))
	w.entities[0].AttackCharge = charge
	cmds := []Command{Attack(asHero, asFoeA)}
	for k := 1; k <= 400; k++ {
		Step(w, cmds)
		cmds = nil
		if load == 0 && w.entities[0].AttackPhase == AttackCharging {
			load = k
		}
		if w.entities[1].HP != 1000 {
			return load, k
		}
	}
	t.Fatalf("second=%v charge=%d: no blow in 400 advances (load %d)", second, charge, load)
	return 0, 0
}

// The counter is loaded on the swing start and its first decrement comes with
// the next update, so a charge of C lands the first blow C updates after the
// load (AI-982, R2-ENGINE-2193); a charge of 0 wraps to 256 in both games.
func TestFirstBlowLandsChargeUpdatesAfterLoad(t *testing.T) {
	for _, second := range []bool{false, true} {
		for _, charge := range []int32{1, 2, 5} {
			load, blow := firstBlowAfterLoad(t, second, charge)
			if blow-load != int(charge) {
				t.Errorf("second=%v charge=%d: load %d, blow %d, want blow at load+%d", second, charge, load, blow, charge)
			}
		}
	}
}

// After the first blow the period stays charge + relax + U[0,3] + 2 updates
// (HERO-CADENCE-112).
func TestBlowPeriodStaysChargeRelaxJitterAndTwo(t *testing.T) {
	for _, second := range []bool{false, true} {
		fighter := asFighter(asHero, SelfSlot, 30, 40)
		fighter.AttackCharge, fighter.AttackRelax = 3, 4
		foe := asFoe(asFoeA, 31, 40)
		foe.HP, foe.MaxHP = 100000, 100000
		w := asWorld(t, second, fighter, foe)
		cmds := []Command{Attack(asHero, asFoeA)}
		last, hp, blows := 0, w.entities[1].HP, 0
		for k := 1; k <= 200 && blows < 6; k++ {
			Step(w, cmds)
			cmds = nil
			if w.entities[1].HP == hp {
				continue
			}
			hp = w.entities[1].HP
			if blows > 0 {
				if d := k - last; d < 3+4+2 || d > 3+4+3+2 {
					t.Errorf("second=%v: blow %d came %d updates after the last, want 9..12", second, blows+1, d)
				}
			}
			last = k
			blows++
		}
		if blows < 6 {
			t.Errorf("second=%v: only %d blows seen", second, blows)
		}
	}
}

func TestChargeZeroWrapsToTwoHundredFiftySixInBothGames(t *testing.T) {
	for _, second := range []bool{false, true} {
		load, blow := firstBlowAfterLoad(t, second, 0)
		if blow-load != 256 {
			t.Errorf("second=%v charge 0: load %d, blow %d, want blow at load+256", second, load, blow)
		}
	}
}
