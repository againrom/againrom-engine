package mapload_test

import (
	"testing"

	"againrom/pkg/mapload"
)

// A creature row of attack kind 1 puts its minimum and spread bytes in the
// second blow pair and leaves the primary pair empty (HERO-DMG2-029,
// R2-ENGINE-2920).
func TestKindOneRowFillsTheSecondPair(t *testing.T) {
	for _, rule := range []*mapload.CreatureDifficulty{mapload.FirstGameCreatureDifficulty, mapload.SecondGameCreatureDifficulty} {
		tbl := combatTable("k1", combatRow(armSecondPair, true))
		tbl.CreatureDifficulty = rule
		e := loadOne(t, tbl, mapload.DifficultyNormal)
		if e.SecondBase != uint8(srcDamageMin) || e.SecondSpread != uint8(srcDamageMax-srcDamageMin) || e.DamageBase != 0 || e.DamageSpread != 0 {
			t.Errorf("second pair (%d, %d), primary (%d, %d), want (%d, %d) and (0, 0)",
				e.SecondBase, e.SecondSpread, e.DamageBase, e.DamageSpread, srcDamageMin, srcDamageMax-srcDamageMin)
		}
	}
}
