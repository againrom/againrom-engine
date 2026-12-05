package mapload

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

func TestWornGeneralBonusLeavesTheTrainedInverse(t *testing.T) {
	var items [sim.EquipSlots]sim.ItemInstance
	items[11] = sim.ItemInstance{Effects: []sim.ItemEffect{{Kind: 26, Operand: 7}, {Kind: 29, Operand: 10}}}
	bonus := EquippedSkillBonus(items, true)
	if bonus[0] != 7 || bonus[3] != 10 {
		t.Fatalf("worn bonus %v, want General 7 and slot 3 10", bonus)
	}
	effective := [data.SkillSlots]int32{20, 0, 0, 50}
	got := TrainedSkills(effective, bonus)
	if got[0] != 20 || got[3] != 40 {
		t.Fatalf("trained %v, want General 20 and slot 3 40", got)
	}
}
