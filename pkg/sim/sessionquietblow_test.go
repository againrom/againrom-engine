package sim

import "testing"

// R2-ENGINE-4426: the quiet build skips the blow hook only in a session, computer on player.
func TestQuietSessionBlowSkipsTheHookForAComputerAttackerOnAPlayer(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		rules     BuildRules
		computer  bool
		wantNoted bool
	}{
		{"no rules", BuildRules{}, true, true},
		{"quiet build outside a session", BuildRules{QuietSessionBlows: true}, true, true},
		{"session without a quiet build", BuildRules{SessionMap: true}, true, true},
		{"quiet build in a session", BuildRules{SessionMap: true, QuietSessionBlows: true}, true, false},
		{"player strikes a computer unit", BuildRules{SessionMap: true, QuietSessionBlows: true}, false, true},
	} {
		attacker, victim := uint32(asSide), uint32(SelfSlot)
		if !tc.computer {
			attacker, victim = SelfSlot, asSide
		}
		a := asFighter(asHero, attacker, 30, 40)
		a.TypeID = HumanTypeID
		w := asWorld(t, true, a, asFighter(asFoeA, victim, 31, 40))
		w.SetBuildRules(tc.rules)
		w.resolveBlow(0, 1, nil)
		if got := w.attackNoticeAt(1).Cell != 0; got != tc.wantNoted {
			t.Errorf("%s: attacker cell remembered %v, want %v", tc.name, got, tc.wantNoted)
		}
	}
}
