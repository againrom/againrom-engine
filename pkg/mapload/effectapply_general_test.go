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

func TestWornProtectionFloorsAtZeroAfterEachAdd(t *testing.T) {
	neg := sim.ItemEffect{Kind: 21, Operand: ^uint32(9)}
	pos := sim.ItemEffect{Kind: 21, Operand: 20}
	for _, tc := range []struct {
		name         string
		first, later sim.ItemEffect
		want         int32
	}{{"negative first", neg, pos, 20}, {"positive first", pos, neg, 10}} {
		var items [sim.EquipSlots]sim.ItemInstance
		items[0] = sim.ItemInstance{Effects: []sim.ItemEffect{tc.first}}
		items[2] = sim.ItemInstance{Effects: []sim.ItemEffect{tc.later}}
		var loadout data.Loadout
		ApplyItemEffects(&loadout, items, true)
		if got := loadout.Mod.Protection[0]; got != tc.want {
			t.Fatalf("%s: protection %d, want %d", tc.name, got, tc.want)
		}
	}
}
