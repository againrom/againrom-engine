package sim

import "testing"

// Under Stone Curse the second game still takes the flee test and stores the
// walk, which the movement gate holds until the curse ends; the first game's
// petrified unit takes no withdrawal decision. The back-off test is unread
// under the curse and stays unbuilt (R2-ENGINE-2872).
func TestStoneCurseDoesNotExemptTheSecondGamesFleeTest(t *testing.T) {
	for _, tc := range []struct {
		name   string
		second bool
		wimpy  bool
		want   bool
	}{
		{"first game flee", false, true, false},
		{"second game flee", true, true, true},
		{"second game back-off", true, false, false},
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
			w.attached = []ActiveEffect{{Target: 1, Spell: curse, Kind: EffectAbsorption, Mode: EffectDuration, Remaining: 9000}}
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
		})
	}
}
