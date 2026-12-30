package sim

import (
	"bytes"
	"testing"
)

func TestClearPathDuringPursuit(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		newLane := func(side int32, base *SavedCellPlanes, others ...Entity) *World {
			t.Helper()
			grid := bytes.Repeat([]byte{blockGround}, 24*24)
			clear(grid[10*24 : (10+side)*24])
			for _, other := range others {
				grid[other.Y*24+other.X] = 0
			}
			a := puFighter(1, 10, 10)
			a.TypeID, a.Owner, a.Group, a.TokenSize, a.ScanRange, a.Reach, a.Speed = 1, 2, 1, uint8(side), 8, 1, 16
			a.Facing, a.AttackCharge, a.AttackRelax, a.GainsXP = DirectionFacing(2), 3, 4, true
			body := cbEnt(2, 10+side, 10)
			body.Owner, body.TypeID, body.DyingTime, body.XPValue = 2, 1, 16, 100
			if base == nil {
				body.HP = 0
			}
			body.HasKillCredit, body.KillCreditSource = true, 3
			foe := cbEnt(3, 11+side, 10)
			foe.Owner, foe.TypeID = SelfSlot, HumanTypeID
			var script *Script
			if second {
				script = secondGameScript(t, nil, nil, nil)
			}
			w, err := NewRelatedWorld(7, Bounds{Width: 24, Height: 24}, ModeCanonical, Terrain{Block: grid, Base: base}, append([]Entity{a, body, foe}, others...), script, acEnemies(t))
			if err != nil {
				t.Fatal(err)
			}
			if base != nil {
				w.entities[1].HP = 0
				w.clearFelled(1)
			}
			if !w.attachAttack(0, 3, AttackTargetUnit, false) {
				t.Fatal("pursuit refused")
			}
			return w
		}
		lane := func(side int32, others ...Entity) *World {
			return newLane(side, nil, others...)
		}
		listen := func(w *World, answer int64) *int {
			calls := 0
			w.SetRules(w.Rules().WithDecision(ruleClearPath, RuleDecision{Calls: 8, Decide: func(e RuleEvent, over bool) int64 {
				calls++
				if over || e.Hero.ID != 1 || e.Enemy.ID != 3 || e.Fallen.ID != 2 || e.Ally != (w.entities[1].Owner == 2) {
					t.Fatalf("wrong offer %+v", e)
				}
				return answer
			}}))
			return &calls
		}
		for _, test := range []struct {
			name string
			slot SavedActorSlot
			want int
		}{
			{"mission placement", SavedActorSlot{}, 1},
			{"another unit", SavedActorSlot{Bound: true, Entity: 3}, 0},
			{"unbound key", SavedActorSlot{Key: 99}, 0},
		} {
			w := newLane(1, &SavedCellPlanes{Costs: [11]byte{255}})
			key, _ := savedPlaneKey(11, 10)
			c := w.motionCell(key)
			if c == nil || !c.Ground.Bound || c.Ground.Entity != 2 || w.savedCellPlanes.Dynamic[key]&0x40 == 0 {
				t.Fatal("mission did not mark the fallen unit's cell")
			}
			if test.want == 0 {
				c.Ground = test.slot
			}
			calls := listen(w, 1)
			Step(w, nil)
			a := &w.entities[0]
			if *calls != test.want || a.clearingPath() != (test.want == 1) || test.want == 1 && a.AttackTarget != 2 {
				t.Fatalf("%s: calls %d, strike %d, target %d", test.name, *calls, a.ClearPath, a.AttackTarget)
			}
		}
		for _, width := range []int32{1, 2} {
			plain, pass := lane(width), lane(width)
			calls := listen(pass, 0)
			Step(plain, nil)
			Step(pass, nil)
			if *calls != 1 || plain.RandomState() != pass.RandomState() || plain.Hash() != pass.Hash() || !bytes.Equal(hlBytes(t, plain), hlBytes(t, pass)) || pass.entities[1].ClearPath != 0 {
				t.Fatalf("width %d: declining changed pursuit or draws, calls %d", width, *calls)
			}
			old := worldRoundTripForTest(t, plain)
			if old.entities[0].ClearPath != 0 {
				t.Fatal("old form acquired a strike")
			}
			w := lane(width)
			calls = listen(w, 1)
			Step(w, nil)
			if a := w.entities[0]; *calls != 1 || !a.clearingAlly() || a.AttackTarget != 2 || a.PendingAttackTarget != 3 || a.HasTarget || w.entities[1].ClearPath != 1 {
				t.Fatalf("width %d: no reservation after near refusal, calls %d", width, *calls)
			}
			cold := worldRoundTripForTest(t, w)
			if cold.Hash() != w.Hash() {
				t.Fatal("lost reservation")
			}
			raw := hlBytes(t, w)
			env, ok := readWrapper(raw, clearPathFormVersion)
			if !ok || len(env.section()) != 10 {
				t.Fatal("expected two clear rows")
			}
			env.section()[4] = clearLimit
			if err := cold.UnmarshalBinary(raw); err == nil || cold.Hash() != w.Hash() {
				t.Fatal("bad tag accepted or changed world")
			}
			cold.entities[1].ClearPath = 0
			broken := worldRoundTripForTest(t, cold)
			if !broken.entities[0].clearingPath() {
				t.Fatal("lost the strike before its turn")
			}
			Step(broken, nil)
			if a := broken.entities[0]; a.clearingPath() || a.AttackTarget != 3 || a.HasPendingAttackTarget || broken.entities[1].HP != 0 {
				t.Fatal("missing count did not end the strike in one step")
			}
			cold.takeOffMap(0)
			Step(cold, nil)
			if cold.entities[0].clearingPath() || cold.entities[0].HasAttackTarget {
				t.Fatal("off-map fighter kept the strike")
			}
			if err := w.HeadlessHeal(2); err != nil {
				t.Fatal(err)
			}
			Step(w, nil)
			if b := w.entities[1]; b.HP != b.MaxHP || b.ClearPath != 0 || w.entities[0].AttackTarget == 2 {
				t.Fatal("struck a raised ally")
			}
		}
		for _, change := range []func(*World){
			func(w *World) { w.entities[1].HP = 10 },
			func(w *World) { w.entities[1].Undying = true },
			func(w *World) { w.entities[1].Owner = 0 },
			func(w *World) { w.SeatHuman(2) },
			func(w *World) { w.entities[0].Reach = 2 },
			func(w *World) { w.entities[0].MaxMana = 5 },
			func(w *World) { w.entities[0].WeaponSpell = 1 },
			func(w *World) { w.entities[0].HasEscortTarget = true },
			func(w *World) { w.entities[0].Retreat.Known = true },
			func(w *World) { w.grid[10*24+12] = blockGround },
			func(w *World) { w.entities[2].X, w.entities[2].Y = 12, 11 },
			func(w *World) { w.cellRecords = []SavedActorCell{{Cell: 10*256 + 12, Ground: SavedActorSlot{Key: 4}}} },
		} {
			w := lane(2)
			change(w)
			calls := listen(w, 1)
			if w.offerClearPath(newRouteScratch(w), 0, 2, cell{11, 10}) || *calls != 0 {
				t.Fatal("offered an ineligible strike")
			}
		}
		rival := puFighter(4, 11, 11)
		rival.Owner, rival.Group, rival.ScanRange, rival.TypeID, rival.Reach = 2, 4, 8, 1, 1
		for _, consent := range []int64{0, 1} {
			bands := lane(1, rival)
			calls := listen(bands, consent)
			if !bands.attachAttack(3, 3, AttackTargetUnit, false) {
				t.Fatal("second band refused")
			}
			s := newRouteScratch(bands)
			head := cell{11, 10}
			if bands.offerClearPath(s, 0, 2, head) != (consent == 1) || bands.offerClearPath(s, 3, 2, head) || *calls != 1 {
				t.Fatal("more than one offer")
			}
			if consent == 0 {
				continue
			}
			if bands.offerClearPath(newRouteScratch(bands), 3, 2, head) {
				t.Fatal("second band took a reserved body")
			}
			other := &bands.entities[3]
			other.AttackTarget, other.PendingAttackTarget, other.HasPendingAttackTarget, other.ClearPath = 2, 3, true, clearFriend
			other.AttackPhase, other.AttackCountdown = AttackCharging, 1
			duplicate := worldRoundTripForTest(t, bands)
			Step(duplicate, nil)
			if !duplicate.entities[0].clearingPath() || duplicate.entities[3].clearingPath() ||
				duplicate.entities[3].AttackTarget != 3 || duplicate.entities[1].HP != 0 {
				t.Fatal("the second fighter displaced the first or struck the body")
			}
			duplicate = worldRoundTripForTest(t, bands)
			if err := duplicate.RestoreActorTraversal([]EntityID{4, 1, 2, 3}); err != nil {
				t.Fatal(err)
			}
			Step(duplicate, nil)
			if duplicate.entities[0].clearingPath() || duplicate.entities[1].HP >= 0 {
				t.Fatal("the charged fighter could not strike when first in turn order")
			}
			bands.entities[0].AttackPhase = AttackBoundaryTwo
			duplicate = worldRoundTripForTest(t, bands)
			Step(duplicate, nil)
			if duplicate.entities[0].clearingPath() || duplicate.entities[3].clearingPath() || duplicate.entities[1].HP != 0 {
				t.Fatal("second fighter struck when the first finished")
			}
			bands.entities[0].AttackPhase = AttackReady
			other.clearAttack()
			bands.attachMoveOrder(0, 9, 10, false)
			if a := bands.entities[0]; a.clearingPath() || a.HasAttackTarget || a.HasPendingAttackTarget {
				t.Fatal("new destination retained a clearing strike")
			}
		}
		w := lane(2)
		w.entities[1].TokenSize = 2
		w.entities[1].Stride = felledStride(cell{12, 10}, cell{12, 9})
		s := newRouteScratch(w)
		if w.clearBlocker(s, 0, cell{11, 10}) != 1 {
			t.Fatal("overlapping squares of one body")
		}
		w = lane(2)
		s = newRouteScratch(w)
		extra := stepClaim{id: 3, side: 1, held: 1, at: [2]cell{{12, 11}}}
		s.addClaim(w, extra, 1)
		if w.clearBlocker(s, 0, cell{11, 10}) >= 0 {
			t.Fatal("ignored another claim")
		}
		w = lane(1)
		key := uint16(10*256 + 11)
		w.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{{Entity: 2, Current: true}}}
		w.cellRecords = []SavedActorCell{{Cell: key, Ground: SavedActorSlot{Key: 99, Entity: 2, Bound: true}}}
		if w.clearBlocker(newRouteScratch(w), 0, cell{11, 10}) != 1 {
			t.Fatal("missed the loaded body")
		}
		w.cellRecords[0].Ground.Entity = 3
		if w.clearBlocker(newRouteScratch(w), 0, cell{11, 10}) >= 0 {
			t.Fatal("accepted a conflicting slot")
		}

		w = lane(1)
		calls := listen(w, 1)
		w.SetBuildingVisits(true, nil)
		w.inn.InnQuests = []InnQuest{{Kind: innKill, State: innActive, Owner: SelfSlot, Giver: 7, Subject: 2, Count: 1}}
		Step(w, nil)
		w.savedGroupPass(nil)
		if !w.entities[0].clearingAlly() {
			t.Fatal("group rewrote the reservation")
		}
		before := w.entities[0].SkillXP
		for range 80 {
			Step(w, nil)
			if b, ok := w.Entity(2); ok && !b.CorpseDecayed {
				if !b.HasKillCredit || b.KillCreditSource != 3 || w.entities[0].SkillXP != before || w.relations.Hostile(2, 2) {
					t.Fatal("allied strike changed credit, experience or relations")
				}
			}
			if w.entities[0].X > 10 {
				break
			}
		}
		w.drainInnKills()
		if *calls != 1 || w.entities[0].X == 10 || w.entities[0].AttackTarget != 3 || len(w.inn.InnQuests) != 1 || w.inn.InnQuests[0].State != innFinished {
			t.Fatalf("failed to cross or credit the quest, calls %d, x %d, quests %+v", *calls, w.entities[0].X, w.inn.InnQuests)
		}

		w = lane(1)
		w.entities[1].Owner = SelfSlot
		w.entities[0].DamageBase = 2
		calls = listen(w, 1)
		if !w.offerClearPath(newRouteScratch(w), 0, 2, cell{11, 10}) || *calls != 1 || w.entities[0].clearingAlly() {
			t.Fatal("hostile blocker")
		}
		for range 8 {
			Step(w, nil)
			if w.entities[1].HP < 0 {
				break
			}
		}
		if b := w.entities[1]; b.HP >= 0 || !b.HasKillCredit || b.KillCreditSource != 1 {
			t.Fatal("hostile strike lost normal credit")
		}

		w = lane(1)
		listen(w, 1)
		Step(w, nil)
		w.entities[0].Reach = 2
		Step(w, nil)
		if w.entities[0].AttackTarget != 3 || w.entities[0].clearingPath() {
			t.Fatal("changed weapon did not cancel")
		}
		w = lane(1)
		w.entities[0].DamageBase = 0
		w.entities[1].Dwell = 200
		calls = listen(w, 1)
		for range 30 * clearTries {
			Step(w, nil)
		}
		if *calls != clearTries || w.entities[1].HP != 0 || w.entities[1].ClearPath != clearTries || w.entities[1].KillCreditSource != 3 || w.entities[0].clearingPath() {
			t.Fatalf("zero damage: %d calls, %d attempts", *calls, w.entities[1].ClearPath)
		}
	})
}
