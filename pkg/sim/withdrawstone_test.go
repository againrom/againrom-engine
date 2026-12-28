package sim

import "testing"

// Under Stone Curse the second game still takes the flee and the back-off
// test and stores the walk, which the movement gate holds until the curse
// ends (R2-ENGINE-2872, R2-ENGINE-2969); the first game's petrified unit
// takes no withdrawal decision (DIV-350).
func TestStoneCurseDoesNotExemptTheSecondGamesFleeTest(t *testing.T) {
	for _, tc := range []struct {
		name   string
		second bool
		wimpy  bool
		want   bool
	}{
		{"first game flee", false, true, false},
		{"second game flee", true, true, true},
		{"second game back-off", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			self := withdrawalFighter(1, 2, 20, 20, 8)
			if tc.wimpy {
				self.Wimpy = 8
			} else {
				self.Withdraw = 8
			}
			hostile := withdrawalFighter(2, 3, 21, 20, 100)
			w := engWorld(t, engRel(t, [3]uint32{2, 3, 1}), self, hostile)
			curse := uint16(20)
			if tc.second {
				w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
				w.spells = []SpellRule{secondCurse()}
				curse = 18
			}
			// The curse outlives the hold assertion and then expires on its
			// own timer.
			w.attached = []ActiveEffect{{Target: 1, Spell: curse, Kind: EffectAbsorption, Mode: EffectDuration, Remaining: 24}}
			regWithdrawalPass(w, nil)
			if got := fled(w); got != tc.want {
				t.Fatalf("petrified unit stored a flee walk = %t, want %t", got, tc.want)
			}
			if tc.want {
				x, y := w.entities[0].X, w.entities[0].Y
				engRun(w, 2)
				if e := w.entities[0]; e.X != x || e.Y != y {
					t.Fatalf("petrified unit walked to (%d,%d)", e.X, e.Y)
				}
			}
			for w.stoneCursed(0) {
				Step(w, nil)
			}
			if tc.second {
				for i := 0; i < scriptCycle && w.entities[0].X > 17; i++ {
					Step(w, nil)
				}
				e := w.entities[0]
				if e.X != 17 || e.Y != 20 {
					t.Fatalf("after the curse the unit stands at (%d,%d), want the far side (17,20)", e.X, e.Y)
				}
			} else {
				regWithdrawalPass(w, nil)
				if !fled(w) {
					t.Fatalf("after the curse the next withdrawal pass stored no flee walk")
				}
			}
		})
	}
}
