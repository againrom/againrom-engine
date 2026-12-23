package sim

import (
	"testing"

	"againrom/pkg/shopstock"
)

// A weapon with a chance casts its spell on that share of the blows that
// wound, for a fighter and for a mage in both games: the mage strikes with it.
// A chance of 100, like none, is the operand the game's own weapons hold, so
// the fighter's every blow casts and nothing new is drawn.
func TestAWeaponCastsItsSpellByItsChance(t *testing.T) {
	if shopstock.WithCastChance(1, 100) != 1 || shopstock.CastMarked(1) {
		t.Fatal("a chance of 100 marks the operand")
	}
	for _, c := range []struct {
		name         string
		second, mage bool
		chance       int
		low, high    int
	}{
		{"fighter, 30 of 100", false, false, 30, 21, 39}, {"mage, 30 of 100", false, true, 30, 21, 39},
		{"second game fighter, 30 of 100", true, false, 30, 21, 39}, {"second game mage, 30 of 100", true, true, 30, 21, 39},
		{"fighter, none", false, false, 0, 100, 100},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := wpnCaster(1, 0, 0, 1, 30, 1, 0)
			if !c.mage {
				e.MaxMana, e.Mana = 0, 0
			}
			e.DamageBase, e.AlwaysHits, e.WeaponSpellSource = 40, true, WeaponSpellItem
			victim := spEnt(2, 1, 0)
			victim.HP, victim.MaxHP = 1<<24, 1<<24
			w := spWorld(t, 1, []SpellRule{wpnRule(6, 6, 5)}, e, victim)
			setTestGame(w, c.second)
			w.equipment[0][slotWeapon] = ItemInstance{Code: 0x0101,
				Effects:         []ItemEffect{{Kind: shopstock.CastKind, Operand: shopstock.PackCast(shopstock.WithCastChance(1, c.chance), 30)}},
				SourceEquipment: SourceEquipment{Spell: SourceItemSpell{Present: true, ID: 1, Range: 5}}}
			Step(w, []Command{cbOrder(1, 2)})
			blows, casts := 0, 0
			for hp := int32(1 << 24); blows < 1000; {
				for _, ev := range StepObserved(w, nil) {
					if ev.Weapon && !ev.Rider {
						t.Fatal("the cast is observed as a staff's release, not with the blow")
					}
				}
				now := spAt(t, w, 2).HP
				if now != hp {
					blows++
				}
				if hp-now > 40 {
					casts++
				}
				if hp = now; w.Tick() > 20000 {
					t.Fatalf("%d blows", blows)
				}
			}
			if casts < c.low*10 || casts > c.high*10 {
				t.Fatalf("%d casts on 1000 blows, want %d to %d in 100", casts, c.low, c.high)
			}
		})
	}
}
