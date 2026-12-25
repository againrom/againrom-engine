package mapload_test

import (
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
)

// The second game reads a record's two health words after the difficulty:
// each replaces its own number, and a maximum alone fills the creature too
// (R2-ENGINE-2153). The first game holds the health at an authored maximum.
func TestAuthoredHealthFollowsTheDifficulty(t *testing.T) {
	second, first := mapload.SecondGameCreatureDifficulty, mapload.FirstGameCreatureDifficulty
	for _, tc := range []struct {
		name          string
		rule          *mapload.CreatureDifficulty
		diff          mapload.Difficulty
		hp            int16
		most          uint16
		wantHP, wantM int32
	}{
		{"neither word", second, mapload.DifficultyEasy, -1, 0, 50, 50},
		{"maximum alone", second, mapload.DifficultyEasy, -1, 150, 150, 150},
		{"both words on easy", second, mapload.DifficultyEasy, 40, 80, 40, 80},
		{"equal words on hard", second, mapload.DifficultyHard, 100, 100, 100, 100},
		{"health above the maximum", second, mapload.DifficultyNormal, 80, 40, 80, 40},
		{"health alone on easy", second, mapload.DifficultyEasy, 40, 0, 40, 50},
		{"first game holds at the maximum", first, mapload.DifficultyNormal, 80, 40, 40, 40},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := &mapload.Table{CreatureDifficulty: tc.rule, Units: defCollection{{},
				{name: "k90", params: defRow(map[int]int32{slotUnitType: 90, slotUnitFace: 0, slotHealthMax: 100})}}}
			m := &alm.Map{Width: 10, Height: 10, Units: []alm.Unit{{Owner: 1, X: 5 << 8, Y: 5 << 8, ClassID: 90,
				CurrentHP: tc.hp, HasCurrentHP: tc.hp != -1, Tail: alm.UnitTail{HealthMax: tc.most}}}}
			w, err := mapload.FromALMWith(m, table, tc.diff)
			if err != nil {
				t.Fatal(err)
			}
			if e := w.Entities()[0]; e.HP != tc.wantHP || e.MaxHP != tc.wantM {
				t.Errorf("health %d/%d, want %d/%d", e.HP, e.MaxHP, tc.wantHP, tc.wantM)
			}
		})
	}
}
