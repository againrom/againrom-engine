package sim

import (
	"math"
	"testing"
)

// A negative maximum health divides the award with no guard: the sum is at
// most 1 for a non-negative experience value (R2-ENGINE-2913).
func TestAwardOfANegativeMaximumIsTheUnguardedQuotient(t *testing.T) {
	for _, xpValue := range []int32{0, 1, 7, 100, 999} {
		for _, maxHP := range []int32{-1, -2, -10, -100, -1000} {
			for removed := int64(1); removed <= 300; removed += 7 {
				got := xpRaw(xpValue, removed, maxHP)
				want := int64(math.Trunc(float64(xpValue)*0.5*float64(removed)/float64(maxHP) + 1))
				if got != want || got > 1 {
					t.Fatalf("xpValue %d removed %d maxHP %d: raw %d, want %d (at most 1)", xpValue, removed, maxHP, got, want)
				}
			}
		}
	}
}

// The second game's blow lands on a target whose maximum is below zero; the
// first game's refuses it.
func TestBlowLandsOnANegativeMaximumInTheSecondGameOnly(t *testing.T) {
	for _, second := range []bool{false, true} {
		fighter := asFighter(asHero, SelfSlot, 30, 40)
		foe := asFoe(asFoeA, 31, 40)
		foe.HP, foe.MaxHP = 50, -100
		w, err := NewStockedSpelledWorld(1, Bounds{Width: 64, Height: 64}, ModeCanonical, Terrain{}, []Entity{fighter, foe}, scriptFor(t, second), engRel(t, [3]uint32{asSide, SelfSlot, 1}, [3]uint32{SelfSlot, asSide, 1}), nil, nil, nil)
		if err != nil {
			t.Skipf("second=%v: a negative maximum is refused at construction: %v", second, err)
		}
		w.entities[0].AttackCharge = 1
		cmds := []Command{Attack(asHero, asFoeA)}
		for k := 0; k < 40; k++ {
			Step(w, cmds)
			cmds = nil
		}
		if hit := w.entities[1].HP != 50; hit != second {
			t.Errorf("second=%v: blow landed %v (health %d)", second, hit, w.entities[1].HP)
		}
	}
}

// The second blow pair lands with no hit test and is cut by the water word
// (R2-ENGINE-2920, a creature row of attack kind 1).
func TestSecondBlowPairLandsWithoutAHitTestAndIsCutByWater(t *testing.T) {
	fighter := asFighter(asHero, SelfSlot, 30, 40)
	fighter.DamageBase, fighter.DamageSpread, fighter.AlwaysHits = 0, 0, false
	fighter.SecondBase, fighter.ToHit = 20, 0
	foe := asFoe(asFoeA, 31, 40)
	foe.Defence = 30000
	foe.Protection[1] = 50
	w := asWorld(t, true, fighter, foe)
	w.entities[0].AttackCharge = 1
	cmds := []Command{Attack(asHero, asFoeA)}
	for k := 0; k < 12 && w.entities[1].HP == 1000; k++ {
		Step(w, cmds)
		cmds = nil
	}
	if got := 1000 - w.entities[1].HP; got != 10 {
		t.Errorf("the first blow took %d, want 10 (20 cut by half)", got)
	}
}

func scriptFor(t *testing.T, second bool) *Script {
	if second {
		return secondGameScript(t, nil, nil, nil)
	}
	return nil
}

// The second game's unit strike refuses a Human or Humanoid attacker that is
// no mage and holds no type-5 weapon against a flyer; a mage and the first
// game strike it (R2-ENGINE-1605, R2-ENGINE-3747).
func TestSecondGameMeleeHumanDoesNotStrikeAFlyer(t *testing.T) {
	for _, tc := range []struct {
		name   string
		second bool
		mage   bool
		want   bool
	}{{"second game melee", true, false, false}, {"second game mage", true, true, true}, {"first game melee", false, false, true}} {
		fighter := asFighter(asHero, SelfSlot, 30, 40)
		fighter.Humanoid = true
		// the engagement law lets only an air mover reach an air target
		fighter.Domain = DomainAir
		if tc.mage {
			fighter.MaxMana, fighter.Mana = 10, 10
		}
		foe := asFoe(asFoeA, 31, 40)
		foe.Domain = DomainAir
		w := asWorld(t, tc.second, fighter, foe)
		w.entities[0].AttackCharge = 1
		cmds := []Command{Attack(asHero, asFoeA)}
		for k := 0; k < 40; k++ {
			Step(w, cmds)
			cmds = nil
		}
		if hit := w.entities[1].HP != 1000; hit != tc.want {
			t.Errorf("%s: blow landed %v (health %d)", tc.name, hit, w.entities[1].HP)
		}
	}
}
