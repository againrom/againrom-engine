package sim

import "testing"

// Bless multiplies the release amount before truncation (R2-ENGINE-4264).
func TestSessionBlessReachesPoisonCloud(t *testing.T) {
	bless := secondRow(SpellRule{ID: 20, SpellDuration: 10})
	poison := secondRow(SpellRule{ID: 6, School: 2, Area: true, Distribution: 3, Delivery: 1, AreaDuration: 5,
		EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -2, EffectDuration: 8})
	for _, tc := range []struct {
		name    string
		mode    GameType
		blessed bool
		late    bool
		power   int32
		want    int32
	}{
		{"teamplay", GameTeamplay, true, false, 45, -16},
		{"deathmatch between steps", GameDeathmatch, true, false, 30, -13},
		{"cooperative", GameCooperative, true, false, 45, -4},
		{"unblessed", GameTeamplay, false, false, 45, -4},
		{"blessed after the release", GameTeamplay, false, true, 45, -4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, v := spEnt(1, 2, 2), spEnt(2, 3, 2)
			a.Humanoid = true
			w := spSecondWorld(t, 1, []SpellRule{poison, bless}, a, v)
			w.SetBuildRules(BuildRules{SessionMap: true, GameType: tc.mode, SessionBless: true})
			if tc.blessed && !w.ordinaryEffect(0, 0, bless, 30) {
				t.Fatal("Bless did not attach")
			}
			if !w.layArea(areaAim{}, poison, uint16(tc.power), a.ID, true, a.X, a.Y, v.X, v.Y, nil) {
				t.Fatal("Poison Cloud did not release")
			}
			pending := w.NativeSpellDeliverySaveStates()
			if len(pending) != 1 || int32(int16(pending[0].Area.Payload.E40)) != tc.want {
				t.Fatalf("queued cloud = %+v, want %d", pending, tc.want)
			}
			if tc.blessed && !w.removeAttachedSpell(a.ID, bless.ID) {
				t.Fatal("Bless did not end")
			}
			w.stepWorldSpellEffects(nil)
			if tc.late && !w.ordinaryEffect(0, 0, bless, 30) {
				t.Fatal("late Bless did not attach")
			}
			standing, err := w.NativeAreaSaveStates()
			if err != nil || len(standing) != 1 || standing[0].Payload != pending[0].Area.Payload {
				t.Fatalf("standing cloud = %+v, %v", standing, err)
			}
			w.pulseAreaCloud(w.effects[0], poison)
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
