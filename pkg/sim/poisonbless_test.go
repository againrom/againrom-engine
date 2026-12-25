package sim

import "testing"

// In deathmatch and teamplay a blessed mage's Poison Cloud takes four times the
// health, the factor multiplied before the cut to a whole number
// (R2-ENGINE-4264).
func TestSessionBlessReachesPoisonCloud(t *testing.T) {
	bless := secondRow(SpellRule{ID: 20, SpellDuration: 10})
	poison := secondRow(SpellRule{ID: 6, School: 2, Area: true, Distribution: 3, SpellDuration: 5,
		EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -2, EffectDuration: 8})
	for _, tc := range []struct {
		name    string
		mode    GameType
		blessed bool
		power   int32
		want    int32
	}{
		{"teamplay", GameTeamplay, true, 45, -16},
		{"deathmatch between steps", GameDeathmatch, true, 30, -13},
		{"cooperative", GameCooperative, true, 45, -4},
		{"unblessed", GameTeamplay, false, 45, -4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, v := spEnt(1, 2, 2), spEnt(2, 3, 2)
			a.Humanoid = true
			w := spSecondWorld(t, 1, []SpellRule{poison, bless}, a, v)
			w.SetBuildRules(BuildRules{SessionMap: true, GameType: tc.mode, SessionBless: true})
			if tc.blessed && !w.ordinaryEffect(0, 0, bless, 30) {
				t.Fatal("Bless did not attach")
			}
			if !w.ordinaryAreaEffect(0, 1, poison, tc.power) {
				t.Fatal("Poison Cloud did not land")
			}
			for _, e := range w.ActiveEffects() {
				if e.Target == w.entities[1].ID {
					if e.Magnitude != tc.want {
						t.Errorf("magnitude %d, want %d", e.Magnitude, tc.want)
					}
					return
				}
			}
			t.Fatal("no effect on the target")
		})
	}
}
