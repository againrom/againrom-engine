package mapload_test

import (
	"testing"

	"againrom/pkg/mapload"
)

// A second-game creature placement's authored current health follows the Easy
// factor with the maximum and is held at it; zero and negative stay verbatim,
// and the first game leaves it verbatim (DIV-4698).
func TestAuthoredHealthFollowsEasy(t *testing.T) {
	for _, tc := range []struct {
		name      string
		hp, maxHP int32
		diff      mapload.Difficulty
		want      int32
	}{
		{"easy halved", 15, 7, mapload.DifficultyEasy, 7},
		{"easy held at maximum", 26, 13, mapload.DifficultyEasy, 13},
		{"easy below maximum", 10, 7, mapload.DifficultyEasy, 5},
		{"zero stays", 0, 7, mapload.DifficultyEasy, 0},
		{"negative stays", -10, 7, mapload.DifficultyEasy, -10},
		{"normal unchanged", 15, 15, mapload.DifficultyNormal, 15},
		{"hard unchanged", 26, 39, mapload.DifficultyHard, 26},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := mapload.SecondGameCreatureDifficulty.AuthoredHealth(tc.hp, tc.maxHP, tc.diff); got != tc.want {
				t.Errorf("second game AuthoredHealth(%d, %d, %d) = %d, want %d",
					tc.hp, tc.maxHP, tc.diff, got, tc.want)
			}
		})
	}
	if got := mapload.FirstGameCreatureDifficulty.AuthoredHealth(15, 7, mapload.DifficultyEasy); got != 15 {
		t.Errorf("first game AuthoredHealth(15, 7, Easy) = %d, want 15", got)
	}
}
