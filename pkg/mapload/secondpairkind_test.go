package mapload_test

import (
	"testing"

	"againrom/pkg/mapload"
)

// A second-game creature row of attack kind 1 puts its minimum and spread
// bytes in the second blow pair and leaves the primary pair empty; the first
// game refuses the row (R2-ENGINE-2920).
func TestSecondGameKindOneRowFillsTheSecondPair(t *testing.T) {
	tbl := combatTable("k1", combatRow(armSecondPair, true))
	tbl.CreatureDifficulty = mapload.SecondGameCreatureDifficulty
	e := loadOne(t, tbl, mapload.DifficultyNormal)
	if e.SecondBase != uint8(srcDamageMin) || e.SecondSpread != uint8(srcDamageMax-srcDamageMin) || e.DamageBase != 0 || e.DamageSpread != 0 {
		t.Errorf("second pair (%d, %d), primary (%d, %d), want (%d, %d) and (0, 0)",
			e.SecondBase, e.SecondSpread, e.DamageBase, e.DamageSpread, srcDamageMin, srcDamageMax-srcDamageMin)
	}
}
