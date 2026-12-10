package sim

import "testing"

// A mage's spell kill: the resolver writes the damage kind 2, then the point
// or area tail writes the spell id 20 in both games, so the kill trains the
// School of spell 20. A mage's blow hands the resolver its live element kind:
// none trains nothing, a Fire triple trains the School of Spells row 1
// (MAGIC-637, MAGIC-639, R2-ENGINE-3565, R2-ENGINE-3567).
func TestSpellAndBlowKillsTrainTheSchoolTheKillByteNames(t *testing.T) {
	kind, cast, fire := SpellRule{ID: 2, School: 3}, SpellRule{ID: 20, School: 4}, SpellRule{ID: 1, School: 1}
	rose := func(t *testing.T, w *World, name string, slot int) {
		t.Helper()
		before := w.entities[0].SkillXP
		w.processKillCredit(1)
		for s := range before {
			if up := w.entities[0].SkillXP[s] > before[s]; up != (s == slot) {
				t.Errorf("%s: skill %d rose %v", name, s, up)
			}
		}
	}
	eachGame(t, func(t *testing.T, second bool) {
		for _, area := range []bool{false, true} {
			w := spWorld(t, 1, []SpellRule{kind, cast, fire}, killCreditMage(1, 4), killCreditVictim(2, 10))
			setTestGame(w, second)
			w.resolveDamageAttribution(0, 1, 2)
			if area {
				w.areaAttribution(0, 1, cast)
			} else {
				w.pointAttribution(0, 1, cast)
			}
			if got := w.entities[1].KillCreditSpell; got != 20 {
				t.Fatalf("area %v: kill spell %d, want 20", area, got)
			}
			rose(t, w, "spell", 4)
		}
		for _, c := range []struct {
			name    string
			element SecondaryDamage
			spell   int8
			slot    int
		}{
			{"blow, no element", SecondaryDamage{}, 0, -1},
			{"blow, Fire triple", SecondaryDamage{Base: 1, Selector: 0}, 1, 1},
		} {
			mage := killCreditMage(1, 4)
			mage.X, mage.Y, mage.Reach, mage.AlwaysHits, mage.DamageBase = 1, 1, 2, true, 50
			mage.XPSlot, mage.SecondaryDamage = 1, c.element
			victim := killCreditVictim(2, 10)
			victim.X, victim.Y = 2, 1
			w := spWorld(t, 1, []SpellRule{kind, cast, fire}, mage, victim)
			setTestGame(w, second)
			w.resolveBlow(0, 1, nil)
			if !w.entities[1].Dead() || w.entities[1].KillCreditSpell != c.spell {
				t.Fatalf("%s: dead %v, kill spell %d, want %d", c.name, w.entities[1].Dead(), w.entities[1].KillCreditSpell, c.spell)
			}
			rose(t, w, c.name, c.slot)
		}
	})
}
