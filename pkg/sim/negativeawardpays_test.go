package sim

import "testing"

// A negative blow award lowers the skill (MAGIC-ITEMTRAIN-116,
// R2-ENGINE-3035).
func TestNegativeAwardLowersTheSkill(t *testing.T) {
	a, v := xpAttacker(2), xpTarget(3)
	v.MaxHP = -5
	a.SkillXP[3] = 1000
	w := cbWorld(t, 1, a, v)
	ai, ti := indexOfEntity(w.entities, a.ID), indexOfEntity(w.entities, v.ID)
	w.payExperience(ai, ti, 100, true)
	if got := w.entities[ai].SkillXP[3]; got != 1000-222 {
		t.Fatalf("skill experience %d, want %d", got, 1000-222)
	}
}
