package mapload

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

// A placement's defence and absorption are the row's whole numbers
// (DIV-7018); the hard difficulty adds 50 to the defence alone
// (R2-ENGINE-2917).
func TestSecondGamePlacementStatsAreRowNumbers(t *testing.T) {
	row := data.UnitDef{Defence: 0x10005, Absorption: 40000, ToHit: 7}
	got, err := SecondGameCreatureDifficulty.Adjust(row, DifficultyNormal)
	if err != nil {
		t.Fatal(err)
	}
	if got.Defence != 0x10005 || got.Absorption != 40000 {
		t.Errorf("normal: defence %d absorption %d, want 65541 and 40000", got.Defence, got.Absorption)
	}
	row.Defence = 32760
	got, _ = SecondGameCreatureDifficulty.Adjust(row, DifficultyHard)
	if got.Defence != 32810 || got.Absorption != 40000 || got.ToHit != 57 {
		t.Errorf("hard: defence %d absorption %d toHit %d, want 32810, 40000 and 57", got.Defence, got.Absorption, got.ToHit)
	}
	first, _ := FirstGameCreatureDifficulty.Adjust(data.UnitDef{Defence: 40000}, DifficultyNormal)
	if first.Defence != 40000 {
		t.Errorf("first game: defence %d, want the row's 40000", first.Defence)
	}
}

// No map record byte replaces the second game's defence or absorption.
func TestSecondGameMapTailDefenceAndAbsorptionAreNotRead(t *testing.T) {
	u := alm.Unit{Tail: alm.UnitTail{Defence: 9, Absorption: 8}}
	d := sim.ActorDefinition{Defence: 1, Absorption: 2}
	if got := withTailWords(d, u, ArmServerID, SecondGameCreatureDifficulty); got.Defence != 1 || got.Absorption != 2 {
		t.Errorf("second game: defence %d absorption %d, want the row's 1 and 2", got.Defence, got.Absorption)
	}
	if got := withTailWords(d, u, ArmServerID, FirstGameCreatureDifficulty); got.Defence != 9 || got.Absorption != 8 {
		t.Errorf("first game: defence %d absorption %d, want the record's 9 and 8", got.Defence, got.Absorption)
	}
}
