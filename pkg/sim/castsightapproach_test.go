package sim

import (
	"fmt"
	"testing"
)

// castSightApproachWorld holds a player's mage of sight 6 at (2,8), bare or
// with the Fire Arrow of range 7 chosen for automatic casting, and an enemy at
// (14,8) that none of his side sees, on flat ground or on a climb.
func castSightApproachWorld(t *testing.T, second, chosen, climb bool) *World {
	t.Helper()
	arrow := staffFireArrow()
	mage := wpnCaster(1, 2, 8, 0, 30, 2, 0)
	mage.Owner, mage.Speed, mage.TokenSize, mage.ScanRange = SelfSlot, 40, 1, 6
	mage.Mind, mage.MaxMana, mage.Mana, mage.KnownSpells = 30, 500, 500, 1<<arrow.ID
	if chosen {
		mage.AutoSpells = AutoSpellsOf(arrow.ID)
	}
	enemy := spEnt(2, 14, 8)
	enemy.Owner, enemy.TokenSize, enemy.HP, enemy.MaxHP = 2, 1, 5000, 5000
	w := spellPowerGameWorld(t, second, 5, []SpellRule{arrow},
		engRel(t, [3]uint32{SelfSlot, 2, relationHostile}), nil, mage, enemy)
	if climb {
		for i := range w.height {
			w.height[i] = byte(i % int(w.bounds.Width) * 6)
		}
	}
	return w
}

// TestAMageCastsAtTheTargetHisPlayerNamedFromTheSpellsRange: a cast ordered by
// hand, and an attack order of a mage with the spell chosen, walk to the
// spell's range and cast there with no second order, though the mage sees one
// cell less than the spell reaches (R2-ENGINE-1136, MAGIC-340, DIV-7279).
func TestAMageCastsAtTheTargetHisPlayerNamedFromTheSpellsRange(t *testing.T) {
	t.Parallel()
	for _, second := range []bool{false, true} {
		for _, chosen := range []bool{false, true} {
			for _, climb := range []bool{false, true} {
				t.Run(fmt.Sprintf("second %v chosen %v climb %v", second, chosen, climb), func(t *testing.T) {
					w := castSightApproachWorld(t, second, chosen, climb)
					order := Cast(1, 2, SpellID(staffFireArrow().ID))
					if chosen {
						order = Attack(1, 2)
					}
					Step(w, []Command{order})
					for range 300 {
						if spAt(t, w, 2).HP < 5000 {
							break
						}
						Step(w, nil)
					}
					mage, enemy := spAt(t, w, 1), spAt(t, w, 2)
					if w.actorSeesEntity(0, 1) {
						t.Fatal("fixture: the mage sees his target")
					}
					if got := edgeDistance(&mage, &enemy); enemy.HP >= 5000 || got != 7 {
						t.Fatalf("the mage stands at distance %d and the enemy holds %d health; want a cast from 7", got, enemy.HP)
					}
				})
			}
		}
	}
}

// TestAMageWalksOnToHisOwnPickUntilHisSideSeesIt: at the spell's range the
// approach to a victim the mage picked himself stops only where the automatic
// cast may go, so he does not stand before a target he cannot choose (DIV-7279).
func TestAMageWalksOnToHisOwnPickUntilHisSideSeesIt(t *testing.T) {
	t.Parallel()
	for _, second := range []bool{false, true} {
		w := castSightApproachWorld(t, second, true, false)
		w.entities[0].HasAttackTarget, w.entities[0].AttackTarget = true, 2
		w.entities[0].ActorState = actorStateGuard
		for _, tc := range []struct {
			x    int32
			want bool
		}{{6, false}, {7, false}, {8, true}} {
			w.entities[0].X = tc.x
			if got := w.closedOn(0, 1); got != tc.want {
				t.Errorf("second %v: %d cells from his own pick the approach ends %v, want %v", second, 14-tc.x, got, tc.want)
			}
		}
	}
}
