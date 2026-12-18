package mapload_test

import (
	"againrom/pkg/mapload"
	"testing"

	"againrom/pkg/mod"
)

func TestModSpellDamageFollowsTheFormulaAtEachSkillSum(t *testing.T) {
	sums := []int32{30, 60, 100}
	d := mod.SpellData{Rows: []mod.SpellRow{{Target: "Fire Ball", DamageMin: spellInt(6), DamageMax: spellInt(12)}}}
	for name, c := range map[string]struct {
		target string
		d      mod.SpellData
		want   [][2]int64
	}{
		"game columns 4-8 at power 0, 30, 70":       {"Fire Arrow", d, [][2]int64{{4, 8}, {8, 16}, {13, 26}}},
		"mod columns 6-12":                          {"Fire Ball", d, [][2]int64{{6, 12}, {12, 24}, {20, 40}}},
		"a damage_factor table replaces the 1+P/30": {"Fire Arrow", mod.SpellData{Rows: []mod.SpellRow{{Target: "Fire Arrow", DamageFactor: formulaTable(60)}}}, [][2]int64{{8, 16}, {8, 16}, {8, 16}}},
	} {
		got, ok := mapload.ModSpellDamage(withSpells(c.d), c.d, c.target, sums)
		if !ok || len(got) != len(c.want) {
			t.Fatalf("%s: %v %v", name, got, ok)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: sum %d is %v, want %v", name, sums[i], got[i], c.want[i])
			}
		}
	}
	if _, ok := mapload.ModSpellDamage(withSpells(d), d, "Row Four", sums); ok {
		t.Error("a spell with no damage pair got a damage line")
	}
}
