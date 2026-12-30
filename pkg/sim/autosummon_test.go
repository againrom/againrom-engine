package sim

import "testing"

// A player's mage with Summon selected casts it at himself for the unit he is
// to attack, however far it stands, and only while he can pay
// (R2-ENGINE-458, R2-ENGINE-902, R2-ENGINE-1628). Both games.
func TestAMageWithSummonSelectedCastsItForHisTarget(t *testing.T) {
	runBothSpellGames(t, func(t *testing.T, second bool) {
		for _, tc := range []struct {
			name   string
			mana   int32
			attack bool
			want   int
		}{{"no target", 100, false, 0}, {"target", 100, true, 1}, {"no mana", 99, true, 0}} {
			mage := effectMage(1, 5, 9, 1<<25)
			mage.HP, mage.MaxHP, mage.Group, mage.Speed = 5000, 5000, 5, 21
			mage.MaxMana, mage.Mana, mage.ScanRange, mage.Reach, mage.AutoSpells = 200, tc.mana, 10, 1, AutoSpellsOf(25)
			foe := engFighter(2, 2, 19, 9)
			foe.HP, foe.MaxHP, foe.Speed, foe.ScanRange = 5000, 5000, 0, 1
			rel := engRel(t, [3]uint32{SelfSlot, 2, relationHostile}, [3]uint32{2, SelfSlot, relationHostile})
			w := spellPowerGameWorld(t, second, 1, []SpellRule{summonRule()}, rel, nil, mage, foe)
			w.DeclareSpellCreatures(summonCreatures())
			wakeGroups(w)
			var cmds []Command
			if tc.attack {
				cmds = []Command{Attack(1, 2)}
			}
			got := 0
			for range 200 {
				for _, ev := range StepObserved(w, cmds) {
					if ev.Caster == 1 && ev.Spell == 25 && ev.Target == 1 {
						got++
					}
				}
				cmds = nil
				if i := indexOfEntity(w.entities, 1); got == 0 {
					w.entities[i].Mana = tc.mana
				}
			}
			if got != tc.want || len(w.entities) != 2+tc.want {
				t.Errorf("%s: %d casts and %d actors, want %d and %d", tc.name, got, len(w.entities), tc.want, 2+tc.want)
			}
		}
	})
}
