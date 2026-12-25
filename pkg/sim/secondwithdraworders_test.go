package sim

import "testing"

func TestGroundStepUphillRoundingByGame(t *testing.T) {
	for _, tc := range []struct {
		name          string
		dialect       ScriptDialect
		rate, transit int32
	}{
		{"first game", ScriptROM1, 8, 32},
		{"second game", ScriptROM2, 8, 32},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cost, height := srPlane(1), srPlane(0)
			height[srAt(2, 1)] = 1
			w := srWorld(t, cost, height, []Entity{{ID: 1, Owner: SelfSlot, X: 1, Y: 1, Speed: 1}})
			if tc.dialect == ScriptROM2 {
				w.rom2, w.game = &rom2ScriptState{}, newGameProfile(tc.dialect)
			}
			rate, transit, adjacent, ok := w.StepRate(1, 2, 1)
			if !ok || !adjacent || rate != tc.rate || transit != tc.transit {
				t.Errorf("step rate and transit = %d/%d, adjacent %t, ok %t, want %d/%d", rate, transit, adjacent, ok, tc.rate, tc.transit)
			}
			Step(w, []Command{MoveTo(1, CellPoint{X: 2, Y: 1})})
			if e := w.entities[0]; stepX(e) != 2 || e.Y != 1 || int32(e.TransitTotal) != tc.transit {
				t.Errorf("mover steps to (%d,%d) with transit %d, want (2,1) with transit %d", stepX(e), e.Y, e.TransitTotal, tc.transit)
			}
		})
	}
}

// A guard whose flee cell no route serves picks the hostile in its reach and
// keeps its order (AI-ROUTE-045, AI-929, R2-ENGINE-872); one at the Move
// state 1 stands at its own cell (AI-929, R2-ENGINE-880).
func TestABlockedFleeAnswersByItsOrder(t *testing.T) {
	for name, dialect := range map[string]ScriptDialect{"first": ScriptROM1, "second": ScriptROM2} {
		t.Run(name, func(t *testing.T) {
			intruder := withdrawalFighter(2, SelfSlot, 22, 20, 100)
			w := pocketedArcher(t, dialect, intruder)
			w.entities[0].Wimpy = w.entities[0].HP
			wakeGroups(w)
			state := w.entities[0].ActorState
			regWithdrawalPass(w, nil)
			if e := w.entities[0]; e.HasTarget || !e.HasAttackTarget || e.AttackTarget != intruder.ID || e.ActorState != state {
				t.Errorf("guard: state %#x, move %t, attack %t on %d, want a pick of %d at state %#x", e.ActorState, e.HasTarget, e.HasAttackTarget, e.AttackTarget, intruder.ID, state)
			}

			w = pocketedArcher(t, dialect, intruder)
			w.entities[0].Wimpy = w.entities[0].HP
			wakeGroups(w)
			w.entities[0].ActorState = 1
			w.ensureSavedOrder(0).State = 1
			regWithdrawalPass(w, nil)
			e, order := w.entities[0], w.savedOrder(1)
			if e.HasTarget || e.HasAttackTarget || e.ActorState != 0xc || e.PostX != 20 || e.PostY != 20 {
				t.Errorf("Move: state %#x, post (%d,%d), move %t, attack %t; want order 0xc at (20,20) standing", e.ActorState, e.PostX, e.PostY, e.HasTarget, e.HasAttackTarget)
			}
			if order.State != 0xc || order.Raw[0] != 20 || order.Raw[1] != 20 || order.Raw[8] != 0 {
				t.Errorf("Move: saved order %#x at (%d,%d), prepared byte %d, want 0xc at (20,20) and 0", order.State, order.Raw[0], order.Raw[1], order.Raw[8])
			}
			if worldRoundTripForTest(t, w).Hash() != w.Hash() {
				t.Error("the stopped order changed on reload")
			}
		})
	}
}

func TestRetreatModeThresholdsByGame(t *testing.T) {
	melee := Entity{ID: 1, Owner: SelfSlot, X: 8, Y: 8, HP: 79, MaxHP: 79, Humanoid: true, Reach: 1, Withdraw: 63, Wimpy: 19}
	ranged, mage, flyer, foreign := melee, melee, melee, melee
	ranged.ID, ranged.X, ranged.Reach = 2, 9, 4
	mage.ID, mage.X, mage.Book.State = 3, 10, BookPresent
	flyer.ID, flyer.X, flyer.Reach, flyer.Domain = 4, 11, 4, DomainAir
	foreign.ID, foreign.X, foreign.Owner = 5, 12, SelfSlot+1
	foreign.Humanoid = false
	actors := []Entity{melee, ranged, mage, flyer, foreign}

	for _, tc := range []struct {
		name   string
		second bool
		mode   int32
		want   [4][2]int32
	}{
		{"first game high", false, RetreatModeHigh, [4][2]int32{{23, 0}, {23, 0}, {23, 0}, {23, 0}}},
		{"first game unknown", false, -1, [4][2]int32{{63, 19}, {63, 19}, {63, 19}, {63, 19}}},
		{"second game off", true, RetreatModeOff, [4][2]int32{}},
		{"second game low", true, RetreatModeLow, [4][2]int32{{0, 7}, {15, 7}, {23, 7}, {0, 7}}},
		{"second game high", true, RetreatModeHigh, [4][2]int32{{0, 23}, {47, 23}, {71, 23}, {0, 23}}},
		{"second game unknown", true, -1, [4][2]int32{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var w *World
			if tc.second {
				w = secondWorld(t, 1, engBounds, nil, actors...)
			} else {
				w = engWorld(t, engRel(t), actors...)
			}
			before := w.entities[4]
			Step(w, []Command{SetPlayerParameter(SelfSlot, PlayerParameterRetreat, tc.mode)})
			for i, want := range tc.want {
				e := w.entities[i]
				if got := [2]int32{e.Withdraw, e.Wimpy}; got != want {
					t.Errorf("actor %d thresholds = %v, want %v", e.ID, got, want)
				}
			}
			if e := w.entities[4]; e.Withdraw != before.Withdraw || e.Wimpy != before.Wimpy {
				t.Errorf("another owner's thresholds = %d/%d, want %d/%d", e.Withdraw, e.Wimpy, before.Withdraw, before.Wimpy)
			}
		})
	}
}

func TestAHiredManTakesNoBackOffThreshold(t *testing.T) {
	archer := Entity{ID: 1, Owner: SelfSlot, X: 8, Y: 8, HP: 79, MaxHP: 79, Humanoid: true, Reach: 4}
	mage := archer
	mage.ID, mage.X, mage.Reach, mage.Book.State = 2, 9, 1, BookPresent
	hero := mage
	hero.ID, hero.X = 3, 10
	w := secondWorld(t, 1, engBounds, nil, archer, mage, hero)
	w.SetHiredMembers([]EntityID{1, 2})
	Step(w, []Command{SetPlayerParameter(SelfSlot, PlayerParameterRetreat, RetreatModeHigh)})
	for i, want := range [3][2]int32{{0, 23}, {0, 23}, {71, 23}} {
		if e := w.entities[i]; [2]int32{e.Withdraw, e.Wimpy} != want {
			t.Errorf("actor %d thresholds = %d/%d, want %v", e.ID, e.Withdraw, e.Wimpy, want)
		}
	}
}
