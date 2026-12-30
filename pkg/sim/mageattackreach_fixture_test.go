package sim

import "testing"

// armedMageAttackWorld is the owner's armed attack-spell mage at (15,8), a
// one-cell caster holding no weapon spell, and a hostile victim anchored at
// (7,8) whose body is size cells wide, eight cells away and in sight.
func armedMageAttackWorld(t *testing.T, second bool, arrow SpellRule, size uint8) (w *World, caster, victim EntityID) {
	t.Helper()
	c := wpnCaster(1, 15, 8, 0, 30, 2, 0) // no weapon spell: the armed attack spell is the cast
	c.Reach, c.Speed, c.TokenSize = 1, 40, 1
	c.Owner, c.AutoSpells = SelfSlot, AutoSpellsOf(arrow.ID)
	c.KnownSpells = 1 << arrow.ID
	c.Mind, c.MaxMana, c.Mana = 30, 500, 500
	c.ScanRange = 12
	v := spEnt(2, 7, 8)
	v.Owner, v.TokenSize = 2, size
	v.HP, v.MaxHP = 5000, 5000
	rel := engRel(t, [3]uint32{SelfSlot, 2, relationHostile})
	w = spellPowerGameWorld(t, second, 5, []SpellRule{arrow}, rel, nil, c, v)
	return w, c.ID, v.ID
}
