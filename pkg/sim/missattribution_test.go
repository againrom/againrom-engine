package sim

import "testing"

// A miss or an absorbed blow also reaches the credit store. An ownerless
// attacker clears the source alone (AI-641, R2-ENGINE-4830).
func TestEverySwingWritesTheLastAttacker(t *testing.T) {
	for _, tc := range []struct {
		name       string
		second     bool
		absorption int32
		roll       int32 // scripted draw; 0 is the lowest roll, a miss
		owner      uint32
		actorType  int32
	}{
		{"miss", false, 0, 0, 2, HumanTypeID},
		{"absorbed", false, 200, 199, 2, HumanTypeID},
		{"miss, second game", true, 0, 0, 2, HumanTypeID},
		{"absorbed, second game", true, 200, 199, 2, HumanTypeID},
		{"ownerless miss, second game", true, 0, 0, 0, HumanTypeID},
		{"ownerless absorbed, second game", true, 200, 199, 0, HumanTypeID},
		{"missing definition, second game", true, 0, 0, 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := cbEnt(1, 5, 5)
			a.Owner, a.TypeID, a.DamageBase, a.Reach = tc.owner, tc.actorType, 3, 1
			v := cbEnt(2, 5, 6)
			v.Owner, v.TypeID, v.Defence, v.Absorption = 3, 10, 100, tc.absorption
			v.KillCreditSource, v.HasKillCredit, v.KillCreditSpell = 3, true, 7
			w := cbWorld(t, 1, a, v, cbEnt(3, 10, 10))
			if tc.second {
				w.game = newGameProfile(ScriptROM2)
			}
			w.rng.scripted = &scriptedDraws{answers: map[int32][]int32{hitRollSpan: {tc.roll}}}
			w.resolveBlow(0, 1, nil)
			got := cbAt(t, w, 2)
			if tc.owner == 0 || tc.actorType == 0 {
				want := EntityID(0)
				if tc.actorType == 0 {
					want = 3
				}
				if got.HP != 100 || got.HasKillCredit != (want != 0) || got.KillCreditSource != want || got.KillCreditSpell != 7 {
					t.Fatalf("HP %d credit %v/%d spell %d, want 100, source %d and spell 7", got.HP, got.HasKillCredit, got.KillCreditSource, got.KillCreditSpell, want)
				}
				if w.attackNoticeAt(1).Cell != 0 || w.Relations().Hostile(tc.owner, 3) || w.Relations().Hostile(3, tc.owner) {
					t.Fatal("the swing ran the hit hook without both owners and an attacker definition")
				}
				return
			}
			if !w.Relations().Hostile(2, 3) || !w.Relations().Hostile(3, 2) {
				t.Fatal("an owned swing did not turn both players hostile")
			}
			if got.HP != 100 || !got.HasKillCredit || got.KillCreditSource != 1 {
				t.Fatalf("HP %d credit %v from %d, want a swing with no damage that records attacker 1", got.HP, got.HasKillCredit, got.KillCreditSource)
			}
		})
	}
}
