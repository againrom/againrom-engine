package sim

import (
	"fmt"
	"testing"
)

// The distance at which a player's mage opens fire on a still hostile, 0 for
// never. A payable attacking spell selected in the book gives its range, with
// a staff or without, in both games; Shield leaves the staff's range
// (DIV-7080, R2-ENGINE-2692, R2-ENGINE-2876, AI-GUARD-007).
func TestASelectedSpellSetsTheDistanceAMageFightsFrom(t *testing.T) {
	orders := []struct {
		name string
		gap  int32
		give Command
	}{
		{"swarm", 14, GroupSwarmTo(1, CellPoint{X: 30, Y: 9}, 1)},
		{"attack", 14, Attack(1, 2)},
		{"guard", 6, GroupStance(1, OrderGuard, 1)},
		{"stand ground", 6, GroupStance(1, OrderStandGround, 1)},
	}
	runBothSpellGames(t, func(t *testing.T, second bool) {
		shield := acbShield()
		if second {
			shield.ID = 27
		}
		for _, order := range orders {
			for _, tc := range []struct {
				name  string
				staff bool
				spell uint16
				mana  int32
				want  int32
			}{
				{"no staff, Fire Arrow", false, 1, 500, min(order.gap, 7)},
				{"no staff, Fire Arrow, no mana", false, 1, 0, 0},
				{"staff, Fire Arrow", true, 1, 500, min(order.gap, 7)},
				{"staff, Shield", true, shield.ID, 500, 5},
			} {
				if tc.spell == shield.ID && order.gap == 6 {
					continue
				}
				t.Run(fmt.Sprintf("%s/%s", order.name, tc.name), func(t *testing.T) {
					mage := effectMage(1, 5, 9, 1<<1|1<<shield.ID)
					mage.HP, mage.MaxHP, mage.Speed, mage.AttackCharge, mage.AttackRelax = 5000, 5000, 21, 8, 12
					mage.MaxMana, mage.Mana, mage.ScanRange, mage.Reach, mage.AutoSpells = 500, tc.mana, 10, 1, AutoSpellsOf(tc.spell)
					if tc.staff {
						mage.Reach, mage.WeaponSpell, mage.WeaponSpellLevel = 5, 1, 30
					}
					foe := engFighter(2, 2, 5+order.gap, 9)
					foe.HP, foe.MaxHP, foe.Speed, foe.ScanRange = 5000, 5000, 0, 1
					rel := engRel(t, [3]uint32{SelfSlot, 2, relationHostile}, [3]uint32{2, SelfSlot, relationHostile})
					w := spellPowerGameWorld(t, second, 1, []SpellRule{hlArrow(), shield}, rel, nil, mage, foe)
					wakeGroups(w)
					got, cmds := int32(0), []Command{order.give}
					for tick := 0; tick < 400 && got == 0; tick++ {
						w.entities[0].Mana = tc.mana
						for _, ev := range StepObserved(w, cmds) {
							if ev.Caster == 1 && ev.Target == 2 {
								got = w.entities[1].X - w.entities[0].X
							}
						}
						cmds = nil
					}
					if got != tc.want {
						t.Fatalf("opens fire at distance %d, want %d", got, tc.want)
					}
				})
			}
		}
	})
}
