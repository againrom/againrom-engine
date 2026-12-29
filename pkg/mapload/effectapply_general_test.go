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

// A worn thing with damage=2-5 adds 2 to the damage, not its packed range
// (R2-ENGINE-6000, ITEM-EFFSYM-148).
func TestAWornDamageRangeAddsItsFirstNumber(t *testing.T) {
	_, effects, rejected, err := ParseItemCell("Ring {damage=2-5}", &Table{})
	if err != nil || rejected != 0 || len(effects) != 1 {
		t.Fatalf("effects %+v, %d rejected, %v", effects, rejected, err)
	}
	for _, mode := range []uint8{0, 2} {
		effects[0].Mode = mode
		var items [sim.EquipSlots]sim.ItemInstance
		items[2] = sim.ItemInstance{Effects: effects}
		var loadout data.Loadout
		ApplyItemEffects(nil, &loadout, items, true)
		if got := loadout.Mod; got.DamageBase != 2 || got.DamageSpread != 0 {
			t.Errorf("mode %d adds damage %d with spread %d, want 2 and 0", mode, got.DamageBase, got.DamageSpread)
		}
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
		ApplyItemEffects(nil, &loadout, items, true)
		if got := loadout.Mod.Protection[0]; got != tc.want {
			t.Fatalf("%s: protection %d, want %d", tc.name, got, tc.want)
		}
	}
}
