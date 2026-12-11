package sim

import "testing"

// In the first game a non-Defensive point spell runs the blow hook with its
// caster after the child, also when the child does no damage: the victim
// remembers the caster's cell and both relations turn hostile. A Defensive
// point spell skips the hook (MAGIC-643, AI-650). The second game's point tail
// is not read, so it runs no hook of its own.
func TestFirstGamePointSpellWithoutDamageRunsTheBlowHook(t *testing.T) {
	curse := SpellRule{ID: 27, SpellDuration: 1}
	bless := SpellRule{ID: 23, SpellDuration: 1, Defensive: true}
	build := func(second bool) *World {
		caster, victim := spEnt(1, 3, 3), spEnt(2, 4, 3)
		caster.Owner, caster.TypeID = 1, HumanTypeID
		victim.Owner, victim.TypeID = 2, 10
		w := spWorld(t, 9, []SpellRule{curse, bless}, caster, victim)
		w.relations = engRel(t, [3]uint32{1, 1, 2}, [3]uint32{2, 2, 2})
		setTestGame(w, second)
		return w
	}

	w := build(false)
	if !w.ordinaryEffect(0, 1, curse, 20) {
		t.Fatal("Curse did not land")
	}
	if w.entities[1].HP != 100 {
		t.Fatalf("Curse took health: %d", w.entities[1].HP)
	}
	if n := w.attackNoticeAt(1); n.Cell != 0x0303 {
		t.Errorf("remembered cell %#x after Curse, want the caster's 0x0303", n.Cell)
	}
	if !w.relations.Hostile(1, 2) || !w.relations.Hostile(2, 1) {
		t.Errorf("relations after Curse %#x %#x, want both hostile", w.relations.Byte(1, 2), w.relations.Byte(2, 1))
	}

	w = build(false)
	if !w.ordinaryEffect(0, 1, bless, 20) {
		t.Fatal("Bless did not land")
	}
	if n := w.attackNoticeAt(1); n.Cell != 0 || w.relations.Hostile(1, 2) || w.relations.Hostile(2, 1) {
		t.Errorf("Bless ran the hook: cell %#x, relations %#x %#x", n.Cell, w.relations.Byte(1, 2), w.relations.Byte(2, 1))
	}

	w = build(true)
	w.pointAttribution(0, 1, curse)
	if n := w.attackNoticeAt(1); n.Cell != 0 || w.relations.Hostile(2, 1) {
		t.Errorf("second-game point tail ran the hook: cell %#x, relation %#x", n.Cell, w.relations.Byte(2, 1))
	}
	if !w.entities[1].HasKillCredit || w.entities[1].KillCreditSource != 1 {
		t.Errorf("second-game point tail wrote no credit: %+v", w.entities[1])
	}
}
