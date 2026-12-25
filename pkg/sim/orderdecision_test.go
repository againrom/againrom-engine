package sim

import "testing"

func TestIdleTargetRankUsesDistanceTurnAndLaterTie(t *testing.T) {
	t.Parallel()
	// R2-ENGINE-501, R2-ENGINE-1018, R2-ENGINE-1043.
	for _, tc := range []struct {
		name string
		a, b Entity
		want EntityID
	}{
		{"nearest before preference", asFoe(asFoeA, 31, 40), asFoe(asFoeB, 32, 40), asFoeA},
		{"least turn", asFoe(asFoeA, 30, 39), asFoe(asFoeB, 31, 40), asFoeB},
		{"later full tie", asFoe(asFoeA, 31, 39), asFoe(asFoeB, 31, 41), asFoeB},
	} {
		t.Run(tc.name, func(t *testing.T) {
			self := asFighter(asHero, SelfSlot, 30, 40)
			self.Reach, self.Facing = 4, 64
			if tc.name == "nearest before preference" {
				tc.b.Domain = DomainGhost
			}
			w := asWorld(t, true, self, tc.a, tc.b)
			w.acquireStanding(0)
			if e := w.entities[0]; !e.HasAttackTarget || e.AttackTarget != tc.want || !e.AcquirePursuit {
				t.Fatalf("idle target=%v/%d acquisition=%v, want %d", e.HasAttackTarget, e.AttackTarget, e.AcquirePursuit, tc.want)
			}
		})
	}
}

func TestStandGroundScoreUsesTurnAndUnconditionalPreference(t *testing.T) {
	t.Parallel()
	// R2-ENGINE-1111: scorer and assignment retain the first full tie.
	self := asFighter(asHero, asSide, 30, 40)
	self.Facing, self.Mind = 64, 0
	w := asWorld(t, true, self, asFighter(asFoeA, SelfSlot, 30, 39), asFighter(asFoeB, SelfSlot, 31, 40))
	if got := w.candidateCost(0, 1, orderStandGround); got != 320 {
		t.Fatalf("north score=%d, want 256+64", got)
	}
	if got := w.chooseTarget(0, []int{1, 2}, orderStandGround, targetGroupScore); got != 2 {
		t.Fatalf("group selected index %d, want east index 2", got)
	}
	w.entities[1].Domain = DomainAir
	w.entities[0].Reach, w.entities[1].Reach = 4, 4
	if got := w.candidateCost(0, 1, orderStandGround); got != 160 {
		t.Fatalf("ranged flier score=%d, want (256+64)/2", got)
	}
}

func TestGroupScoresUseTheSelectedBookRange(t *testing.T) {
	for _, second := range []bool{false, true} {
		w, caster, _ := armedMageAttackWorld(t, second, staffFireArrow(), 1)
		m, c := &w.entities[0], &w.entities[1]
		m.Book.State = BookPresent
		*m.Book.Slot(1) = BookSpell{Range: 4, ManaCost: 9}
		m.Mana = 9
		check := func(name string, inRange bool) {
			t.Helper()
			if second {
				want := uint8(1)
				if inRange {
					want = 4
				}
				if got, ok := w.CommandRange(caster); !ok || got != want {
					t.Errorf("%s command range %d/%t, want %d", name, got, ok, want)
				}
			}
			c.X = m.X - 4
			at := w.candidateCost(0, 1, orderGuard)
			if got := w.chooseTarget(0, []int{1}, orderStandGround, targetGroupScore); (got == 1) != inRange {
				t.Errorf("%s second=%t at four cells chose %d, want in range %t", name, second, got, inRange)
			}
			c.X--
			if got := w.candidateCost(0, 1, orderStandGround); got != scoreSeed {
				t.Errorf("%s second=%t accepted a target five cells away", name, second)
			}
			if got := w.candidateCost(0, 1, orderGuard); got <= at || got == scoreSeed {
				t.Errorf("%s second=%t guard costs at four and five cells = %d, %d", name, second, at, got)
			}
		}
		check("payable", true)
		c.X = m.X - 4
		armed := w.candidateCost(0, 1, orderGuard)
		m.Mana--
		if got := w.candidateCost(0, 1, orderGuard); got <= armed {
			t.Errorf("second=%t guard cost with mana %d, without %d", second, armed, got)
		}
		check("short of mana", false)
		m.Mana++
		w.applyCommands([]Command{Autocast(caster, 0)}, nil)
		check("cleared", false)
		w.applyCommands([]Command{Autocast(caster, 2)}, nil)
		check("unknown spell", false)
		w.applyCommands([]Command{Autocast(caster, 1)}, nil)
		check("reselected", true)
		c.X = m.X - 4
		w.applyCommands([]Command{Autocast(caster, 0)}, nil)
		plain := w.candidateCost(0, 1, orderGuard)
		w.applyCommands([]Command{Autocast(caster, 1)}, nil)
		m.Book.Slot(1).Range = 0
		if got := w.candidateCost(0, 1, orderGuard); got != plain {
			t.Errorf("second=%t guard cost with a range 0 spell %d, without %d", second, got, plain)
		}
		m.NativeClass = NativeClass{Present: true, Fighter: true}
		check("fighter", false)
		if second {
			m.NativeClass = NativeClass{Present: true}
			m.KnownSpells |= 1 << 24
			*m.Book.Slot(24) = BookSpell{Range: 4, ManaCost: 9, Defensive: 1}
			heal := hlHeal()
			heal.ID = 24
			w.spells = append(w.spells, secondRow(heal))
			w.applyCommands([]Command{Autocast(caster, 24)}, nil)
			check("payable support spell", false)
		}
	}
}

func TestSavedIdlePreparationKeepsMemberOrder(t *testing.T) {
	t.Parallel()
	// R2-ENGINE-1043, R2-ENGINE-1105: activity is not member order.
	self := asFighter(asHero, SelfSlot, 30, 40)
	self.Facing = 64
	w := asWorld(t, true, self, asFoe(asFoeA, 31, 40))
	w.acquireInPlace(0)
	o := w.savedOrder(asHero)
	w.savedAcquire(0, o)
	if o.State != uint32(actorStateAcquire) || o.Raw[8] != 6 {
		t.Fatalf("member order=%d activity=%d, want 12/6", o.State, o.Raw[8])
	}
}

func TestAttackAdmissionUsesLiveEdgeDistanceBeforeApplication(t *testing.T) {
	t.Parallel()
	// The admission reads the edge gap in both games (AI-1539,
	// R2-ENGINE-1106); the blow reads its own distance.
	for _, second := range []bool{false, true} {
		self := asFighter(asHero, SelfSlot, 30, 40)
		self.Reach, self.AttackCharge, self.Facing = 2, 8, 0
		w := asWorld(t, second, self, asFoe(asFoeA, 33, 40))
		w.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{{
			Entity: asFoeA, Current: true, Position: SavedActorPosition{FineX: 64, FineY: 128},
		}}}
		if !w.closedOn(0, 1) {
			t.Fatalf("second=%v: no admission at live distance 2", second)
		}
		if inReach(w.entities[0], w.entities[1]) {
			t.Fatal("application reused admission distance")
		}
		w.orderAcquire(0, asFoeA)
		w.advanceAttack(0, nil)
		// The first game turns on arrival.
		if second && w.entities[0].AttackPhase != AttackReady {
			t.Fatal("strike started before facing admission")
		}
		w.entities[0].clearTurn()
		w.entities[0].Facing = 64
		w.advanceAttack(0, nil)
		if got := w.entities[0].AttackPhase; got != AttackCharging {
			t.Fatalf("second=%v phase=%d after facing admission", second, got)
		}
	}
}

func TestIdleTargetFallsBackAfterLivingCandidatesMissReach(t *testing.T) {
	t.Parallel()
	// R2-ENGINE-501: fallback is also tried after a live-list miss.
	self := asFighter(asHero, SelfSlot, 30, 40)
	dead := asFoe(asFoeA, 31, 40)
	dead.HP = -1
	w := asWorld(t, true, self, dead, asFoe(asFoeB, 36, 40))
	w.acquireStanding(0)
	if e := w.entities[0]; !e.HasAttackTarget || e.AttackTarget != asFoeA {
		t.Fatalf("fallback target=%v/%d, want %d", e.HasAttackTarget, e.AttackTarget, asFoeA)
	}
}

func TestPlayerMageExceptionOnlySuppressesAcquisition(t *testing.T) {
	t.Parallel()
	// R2-ENGINE-1106: the activity-6 exception does not forbid order 3.
	self := asFighter(asHero, SelfSlot, 30, 40)
	self.MaxMana, self.Facing = 100, 64
	w := asWorld(t, true, self, asFoe(asFoeA, 31, 40))
	w.acquireInPlace(0)
	w.savedAcquire(0, w.savedOrder(asHero))
	if e := w.entities[0]; !e.PursuitIdle || w.savedOrder(asHero).Raw[8] != 0 {
		t.Fatal("short-range player mage did not idle its acquisition")
	}
	Step(w, []Command{Attack(asHero, asFoeA)})
	if e := w.entities[0]; e.AcquirePursuit || e.PursuitIdle || !e.HasAttackTarget {
		t.Fatal("explicit attack inherited the acquisition exception")
	}
}

func TestEmptyWalkStopAndArrivalKeepDifferentLatches(t *testing.T) {
	t.Parallel()
	// R2-ENGINE-1108, R2-ENGINE-1076: empty route and arrival are distinct.
	for _, arrival := range []bool{false, true} {
		w := asWorld(t, true, asFighter(asHero, SelfSlot, 30, 40))
		w.entities[0].ActorState = 1
		w.syncSavedActorCommand(0)
		if arrival {
			w.stopWalkOrder(0, true)
		} else {
			w.answerRefusedWalk(0, searchStatic)
		}
		o := w.savedOrder(asHero)
		if e := w.entities[0]; e.ActorState != actorStateAcquire || o.State != 12 || o.Raw[8] != 0 || e.PostX != 30 || e.PostY != 40 {
			t.Fatalf("arrival=%v did not stop at its own cell: entity=%+v order=%+v", arrival, e, o)
		}
		if (o.Raw[0x50] == 1) != arrival {
			t.Fatalf("arrival=%v latch=%d", arrival, o.Raw[0x50])
		}
	}
}

func TestFirstGameOrderCellsKeepTheirBytes(t *testing.T) {
	t.Parallel()
	for primary, want := range map[uint8]uint64{4: 10618960234711935931, 7: 1376947730087446646, 255: 5967641741710033886} {
		w := primaryCellScene(t, false, primary)
		for range 20 {
			Step(w, nil)
		}
		if got := w.Hash(); got != want {
			t.Errorf("first-game imported primary %d hash=%d, want recorded %d", primary, got, want)
		}
	}
	for _, kind := range []string{"body veto", "body flier", "body reserve", "saved acquisition", "joined score", "cover preference", "idle escort", "computer support", "empty guard", "empty pursuit", "empty none", "repick range"} {
		t.Run(kind, func(t *testing.T) {
			w := orderFallbackScene(t, false, kind)
			want := map[string]uint64{
				"body veto": 15397484249506675764, "body flier": 4416493681163229033,
				"body reserve": 8589216350908398221, "saved acquisition": 4690191419422003392,
				"joined score": 2466885173240405292, "cover preference": 17800806010114098980,
				"idle escort": 10976591929690215762, "computer support": 3300132926250067801,
				"empty guard": 1785259225689113130, "empty pursuit": 6461501840292258618,
				"empty none": 638221089918188247, "repick range": 11205969691013666006,
			}[kind]
			if got := w.Hash(); got != want {
				t.Fatalf("first-game %s hash=%d, want recorded %d", kind, got, want)
			}
		})
	}
	for _, kind := range []string{"idle", "score", "admission", "empty walk"} {
		t.Run(kind, func(t *testing.T) {
			self := asFighter(asHero, SelfSlot, 30, 40)
			self.Reach, self.Facing = 4, 64
			w := asWorld(t, false, self, asFoe(asFoeA, 30, 39), asFoe(asFoeB, 31, 40))
			switch kind {
			case "idle":
				w.acquireStanding(0)
			case "score":
				if got := w.candidateCost(0, 1, orderStandGround); got != 640 {
					t.Fatalf("first-game score=%d, want 640", got)
				}
			case "admission":
				w.orderAcquire(0, asFoeB)
				w.advanceAttack(0, nil)
			case "empty walk":
				w.walkToCell(0, 45, 40, false)
				w.entities[0].ActorState = 1
				w.syncSavedActorCommand(0)
				w.answerRefusedWalk(0, searchStatic)
			}
			want := map[string]uint64{
				"idle":       4427114896383784574,
				"score":      11290850387035851046,
				"admission":  9220155792411799958,
				"empty walk": 6594271924719970494,
			}[kind]
			if got := w.Hash(); got != want {
				t.Fatalf("first-game %s hash=%d, want recorded %d", kind, got, want)
			}
		})
	}
}
