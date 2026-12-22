package sim

import "testing"

// A non-Defensive point spell runs the blow hook with its caster after the
// child, also when the child does no damage: the victim remembers the caster's
// cell and both relations turn hostile. A Defensive point spell skips the hook
// (MAGIC-643, AI-650, R2-ENGINE-1578).
func TestPointSpellWithoutDamageRunsTheBlowHook(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		curse := SpellRule{ID: 27, SpellDuration: 1}
		bless := SpellRule{ID: 23, SpellDuration: 1, Defensive: true}
		if second {
			curse, bless = secondRow(SpellRule{ID: 28, SpellDuration: 1}), secondRow(SpellRule{ID: 20, SpellDuration: 1, Defensive: true})
		}
		land := func(rule SpellRule) *World {
			caster, victim := spEnt(1, 3, 3), spEnt(2, 4, 3)
			caster.Owner, caster.TypeID = 1, HumanTypeID
			victim.Owner, victim.TypeID = 2, 10
			w := spWorld(t, 9, []SpellRule{bless, curse}, caster, victim)
			w.relations = engRel(t, [3]uint32{1, 1, 2}, [3]uint32{2, 2, 2})
			setTestGame(w, second)
			if !w.ordinaryEffect(0, 1, rule, 20) || w.entities[1].HP != 100 {
				t.Fatalf("spell %d did not land without damage: health %d", rule.ID, w.entities[1].HP)
			}
			return w
		}
		w := land(curse)
		if n := w.attackNoticeAt(1); n.Cell != 0x0303 {
			t.Errorf("remembered cell %#x after Curse, want the caster's 0x0303", n.Cell)
		}
		if !w.relations.Hostile(1, 2) || !w.relations.Hostile(2, 1) {
			t.Errorf("relations after Curse %#x %#x, want both hostile", w.relations.Byte(1, 2), w.relations.Byte(2, 1))
		}
		if !w.entities[1].HasKillCredit || w.entities[1].KillCreditSource != 1 {
			t.Errorf("Curse wrote no credit: %+v", w.entities[1])
		}
		w = land(bless)
		if n := w.attackNoticeAt(1); n.Cell != 0 || w.relations.Hostile(1, 2) || w.relations.Hostile(2, 1) {
			t.Errorf("Bless ran the hook: cell %#x, relations %#x %#x", n.Cell, w.relations.Byte(1, 2), w.relations.Byte(2, 1))
		}
	})
}
