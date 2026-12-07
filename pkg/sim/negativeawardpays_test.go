package sim

import "testing"

// A negative blow award lowers the skill where the profile pays it.
func TestNegativeAwardLowersTheSkillWhereTheProfilePaysIt(t *testing.T) {
	for _, tc := range []struct {
		name string
		pays bool
		want int32
	}{
		{"paid", true, 1000 - 222},
		{"not paid", false, 1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, v := xpAttacker(2), xpTarget(3)
			v.MaxHP = -5
			a.SkillXP[3] = 1000
			w := cbWorld(t, 1, a, v)
			w.game.skillAward.paysNegative = tc.pays
			ai, ti := indexOfEntity(w.entities, a.ID), indexOfEntity(w.entities, v.ID)
			w.payExperience(ai, ti, 100, true)
			if got := w.entities[ai].SkillXP[3]; got != tc.want {
				t.Fatalf("skill experience %d, want %d", got, tc.want)
			}
		})
	}
}

func TestSecondGameProfilePaysANegativeAward(t *testing.T) {
	if !newGameProfile(ScriptROM2).skillAward.paysNegative || newGameProfile(ScriptROM1).skillAward.paysNegative {
		t.Fatal("only the second game's award pays a negative amount")
	}
}
