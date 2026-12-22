package sim

import "testing"

// R2-ENGINE-5611: the quiet build skips the hook only in a session, computer
// on player, for a weapon blow and area damage; a point effect is never quiet.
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
		v := asFighter(asFoeA, victim, 31, 40)
		w := asWorld(t, true, a, v)
		w.SetBuildRules(tc.rules)
		w.resolveBlow(0, 1, nil)
		if got := w.attackNoticeAt(1).Cell != 0; got != tc.wantNoted {
			t.Errorf("%s: attacker cell remembered %v, want %v", tc.name, got, tc.wantNoted)
		}
		w = asWorld(t, true, a, v)
		w.SetBuildRules(tc.rules)
		w.answerAreaBlow(0, 1)
		if got := w.attackNoticeAt(1).Cell != 0; got != tc.wantNoted {
			t.Errorf("%s area blow: attacker cell remembered %v, want %v", tc.name, got, tc.wantNoted)
		}
		w = asWorld(t, true, a, v)
		w.SetBuildRules(tc.rules)
		w.flipOnBlow(0, 1, blowDirect)
		if got := w.attackNoticeAt(1).Cell != 0; !got {
			t.Errorf("%s point blow: attacker cell remembered %v, want true", tc.name, got)
		}
	}
}
