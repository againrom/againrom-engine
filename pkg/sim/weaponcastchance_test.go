package sim

import "testing"

// A weapon with a chance casts its spell on that share of the blows that
// wound, for a fighter and for a mage in both games: the mage strikes with it.
// A chance of 100, like none, is the operand the game's own weapons hold, so
// the fighter's every blow casts and nothing new is drawn.
func TestAWeaponCastsItsSpellByItsChance(t *testing.T) {
	// A cast effect's operand: the spell, the chance from bit 9 and the power.
	cast := func(chance int) ItemEffect { return ItemEffect{Kind: 41, Operand: 1 | uint32(chance)<<9 | 30<<16} }
	if (ItemInstance{Effects: []ItemEffect{cast(0)}}).CastMarked() {
		t.Fatal("a cast that never fails is marked")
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
			// A relax of 0 with a draw of 0 is stored as 0, which lasts 256
			// steps (R2-ENGINE-3040); a relax of 1 keeps the blows close.
			e := wpnCaster(1, 0, 0, 1, 30, 1, 1)
			if !c.mage {
				e.MaxMana, e.Mana = 0, 0
			}
			e.DamageBase, e.AlwaysHits = 40, true
			victim := spEnt(2, 1, 0)
			victim.HP, victim.MaxHP = 1<<24, 1<<24
			w := spWorld(t, 1, []SpellRule{wpnRule(6, 6, 5)}, e, victim)
			setTestGame(w, c.second)
			if c.second {
				w.rom2.Groups = []CurrentROM2GroupActivity{{Owner: w.entities[0].Owner, Group: effectiveGroup(&w.entities[0]), Forced: true}}
			}
			w.entities[0].WeaponSpellSource = WeaponSpellItem
			w.equipment[0][slotWeapon] = ItemInstance{Code: 0x0101,
				Effects:         []ItemEffect{cast(c.chance)},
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
