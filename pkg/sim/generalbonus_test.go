package sim

import "testing"

func TestAWornGeneralBonusIsNotInTheNativeSkillLevels(t *testing.T) {
	a := skAwarder(1, 2)
	a.Skill[0], a.Skill[3] = 20, 40
	w := cbWorld(t, 1, a, skSource(2, 3))
	i := indexOfEntity(w.entities, a.ID)
	w.equipment[i][11] = ItemInstance{Effects: []ItemEffect{{Kind: 26, Operand: 7}, {Kind: 29, Operand: 10}}}
	bonus := w.nativeSkillBonuses(i)
	if bonus[0] != 0 || bonus[3] != 10 {
		t.Fatalf("worn bonus General %d slot 3 %d, want 0 and 10", bonus[0], bonus[3])
	}
	if got := w.entities[i].TrainedSkills([skillSlots]int32{7, 0, 0, 10})[0]; got != 20 {
		t.Fatalf("trained General %d, want 20", got)
	}
}
