package sim

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"
)

func TestRetreatWalkBeforeFirstGroupPass(t *testing.T) {
	for _, active := range []uint8{0, 1} {
		w := selectionWorld(t)
		g := SavedGroup{ID: 1, Selector: 1, Members: []SavedGroupMember{{Entity: 1, Bound: true}}}
		g.AI[0x45] = active
		o := SavedActorOrder{Entity: 1, State: uint32(actorStateRetreat)}
		o.Raw[2], o.Raw[3], o.Raw[8], o.Raw[10], o.Raw[11] = 23, 24, 1, 17, 20
		if err := w.ImportOriginalGroups([]SavedGroup{g}, []SavedActorOrder{o}); err != nil {
			t.Fatal(err)
		}
		e := &w.entities[0]
		if !e.Retreat.Pending || e.Retreat.X != 17 || e.Retreat.Y != 20 {
			t.Fatalf("loaded retreat = %+v", e.Retreat)
		}
		wire := o
		wire.Raw[10], wire.Raw[11] = 0, 0
		if got := ProjectActorRetreatOrder(*e, wire); got.Raw != o.Raw {
			t.Fatalf("pending walk changed order bytes: %x", got.Raw[:12])
		}
		w.stepRetreatExecutor(0)
		if e.HasTarget != (active != 0) || e.Retreat.Pending == e.HasTarget {
			t.Fatalf("activity %d: walking %t, retreat %+v", active, e.HasTarget, e.Retreat)
		}
		if got := ProjectActorRetreatOrder(*e, wire); got.Raw != o.Raw {
			t.Fatalf("first pass changed order bytes: %x", got.Raw[:12])
		}
	}
}

func TestRepeatedGuardStandGroundAndRetreatResetGroupAndMemberOrders(t *testing.T) {
	w := selectionWorld(t)
	for _, order := range []int32{OrderGuard, OrderGuard, OrderStandGround, OrderStandGround, 0, 0} {
		o := w.ensureSavedOrder(0)
		o.Raw[0], o.Raw[1], o.Raw[10], o.Raw[11] = 14, 15, 25, 26
		o.Raw[8], o.Raw[0x14], o.Raw[0x38], o.Raw[0x50], o.Raw[0x60] = 1, 9, 8, 6, 7
		old := w.savedGroups.HighWater
		x, y := byte(14), byte(15)
		if order != 0 {
			w.commandStance([]int{0}, order)
			x, y = 20, 20
		} else {
			w.commandRetreat([]int{0})
		}
		o = w.savedOrder(1)
		g := w.savedGroupFor(1)
		if g == nil || g.ID <= old || g.AI[0x20] != byte(order) || g.AI[0x45] != 1 {
			t.Fatalf("order %d: wrong group %v", order, g)
		}
		post, radius := byte(0), byte(0)
		if order == OrderGuard {
			post, radius = 20, 8
		}
		if g.AI[0] != post || g.AI[1] != post || g.AI[0x28] != post || g.AI[0x29] != post ||
			g.AI[0x2d] != radius || g.AI[0x38] != radius || g.AI[0x30] != 0 || g.AI[0x34] != 0 {
			t.Fatalf("order %d: group bytes %x", order, g.AI)
		}
		if o.Raw[0] != x || o.Raw[1] != y || o.Raw[10] != 25 || o.Raw[11] != 26 ||
			o.Raw[8] != 0 || o.Raw[0x14] != 4 || o.Raw[0x38] != 0 || o.Raw[0x50] != 0 || o.Raw[0x60] != 0 {
			t.Fatalf("order %d: member order %x", order, o.Raw)
		}
	}
}

func TestRetreatExecutorSeparatesCompletionClearAndEnteredZero(t *testing.T) {
	w := selectionWorld(t, retreatIntruder(2, 21, 20))
	w.orderAttack(0, 2)
	e := &w.entities[0]
	e.ActorState = actorStateRetreat
	e.AttackPhase, e.AttackCountdown = AttackCharging, 1
	e.Retreat = RetreatContinuation{Known: true, Pending: true, X: 17, Y: 20, Progress: 1, Counter: 2, Complete: true}
	if !w.stepRetreatExecutor(0) || e.Retreat.Progress != 0 || e.HasTarget || !e.Retreat.Pending || e.AttackPhase != AttackCharging {
		t.Fatal("completion-clear entered pending dispatch or reset phase", *e)
	}
	if w.stepRetreatExecutor(0) || !e.HasTarget || e.TargetX != 17 || e.Retreat.Pending {
		t.Fatal("entered-zero retained phase withheld pending move", *e)
	}
}

func TestRetreatExecutorActivityGateAppliesOnlyToEnteredZero(t *testing.T) {
	w := selectionWorld(t)
	w.entities[0].Owner = 2
	g := SavedGroup{ID: 1, Selector: 1, Owner: SavedGroupReference{Class: 1, Owner: 2}, Members: []SavedGroupMember{{Entity: 1, Bound: true}}}
	if err := w.ImportSavedGroups([]SavedGroup{g}, nil); err != nil {
		t.Fatal(err)
	}
	e := &w.entities[0]
	e.ActorState = actorStateRetreat
	e.Retreat = RetreatContinuation{Known: true, Pending: true, X: 17, Y: 20, Progress: 1, Counter: 2, Complete: true}
	w.stepRetreatExecutor(0)
	if e.Retreat.Progress != 0 {
		t.Fatal("inactive group blocked existing progress completion")
	}
	w.stepRetreatExecutor(0)
	if e.HasTarget || !e.Retreat.Pending {
		t.Fatal("inactive entered-zero executor dispatched pending")
	}
	w.savedGroups.Groups[0].AI[0x45] = 1
	w.stepRetreatExecutor(0)
	if !e.HasTarget || e.Retreat.Pending {
		t.Fatal("active group did not admit entered-zero executor")
	}
}

func TestRetreatActiveFailureTailReinstallsProgressWithoutResettingPhase(t *testing.T) {
	for source := range 4 {
		failed := source == 1 || source == 2
		w := selectionWorld(t, retreatIntruder(2, 20, 18), retreatIntruder(3, 21, 20))
		w.orderAttack(0, 2)
		e := &w.entities[0]
		e.ActorState = actorStateRetreat
		e.AttackPhase, e.AttackCountdown = AttackCharging, 1
		e.Retreat = RetreatContinuation{Known: true, Pending: true, X: 17, Y: 20, Progress: 1, Counter: 2, Complete: true, Failure: source == 1}
		if source >= 2 {
			motion := SavedActorMotion{Entity: e.ID, Current: source == 2}
			motion.Mover[0x98] = 1
			w.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{motion}}
		}
		w.stepRetreatExecutor(0)
		if e.AttackPhase != AttackCharging || e.AttackCountdown != 1 {
			t.Fatal("tail reset retained phase")
		}
		if failed {
			if e.Retreat.Progress != 1 || e.Retreat.Counter != 0 || !e.HasAttackTarget || e.AttackTarget != 3 || e.Retreat.Pending || e.Retreat.Failure {
				t.Fatal("active tail did not replace victim and progress", *e)
			}
		} else if e.Retreat.Progress != 0 || !e.HasAttackTarget || e.AttackTarget != 2 || !e.Retreat.Pending {
			t.Fatal("quiet tail reinstalled progress", *e)
		}
		if source == 2 && w.motionFor(e.ID).Mover[0x98] != 0 || source == 3 && w.motionFor(e.ID).Mover[0x98] == 0 {
			t.Fatal("active/stale mover failure consumption")
		}
	}
}

func TestTacticalContinuationBytesAndActionLossControls(t *testing.T) {
	w := selectionWorld(t, retreatIntruder(2, 20, 18), retreatIntruder(3, 20, 22))
	w.takeOffMap(1)
	if !w.returnToMap(1) {
		t.Fatal("return refused")
	}
	w.entities[0].ActorState = actorStateRetreat
	w.entities[0].Retreat = RetreatContinuation{Known: true, Pending: true, X: 17, Y: 20, Progress: 1, Counter: 2, Complete: true}
	form := mustMarshal(t, w)
	if form[0] != tacticalFormVersion {
		t.Fatal("non-default tactical state absent from bytes")
	}
	var cold World
	if err := cold.UnmarshalBinary(form); err != nil {
		t.Fatal(err)
	}
	if cold.Hash() != w.Hash() || !reflect.DeepEqual(cold.ActorTraversal(), []EntityID{1, 3, 2}) {
		t.Fatal("bytes lost tactical state")
	}
	span := int(binary.LittleEndian.Uint32(form[len(form)-9:]))
	stripped := bytes.Clone(form[:len(form)-9-span])
	stripped[0] = form[len(form)-5]
	var lost World
	if err := lost.UnmarshalBinary(stripped); err != nil {
		t.Fatal(err)
	}
	if lost.Hash() == w.Hash() {
		t.Fatal("suffix removal did not change hash")
	}
	actions := actionCopy(t, w.Actions())
	if err := lost.RestoreActions(actions, nil); err != nil {
		t.Fatal(err)
	}
	if lost.Hash() != w.Hash() {
		t.Fatal("action supplement lost tactical state")
	}
	actions.ActorTraversal, actions.Actors[0].Retreat = nil, nil
	if err := lost.RestoreActions(actions, nil); err != nil {
		t.Fatal(err)
	}
	if lost.Hash() == w.Hash() {
		t.Fatal("action loss was invisible")
	}
	w.reacquireWithinReach(0)
	lost.reacquireWithinReach(0)
	if w.entities[0].AttackTarget != 2 || lost.entities[0].AttackTarget != 3 {
		t.Fatal("lost traversal did not change next production selection")
	}
}

func TestLoadedActorTraversalUsesPlayerGroupMemberOrder(t *testing.T) {
	w := selectionWorld(t, retreatIntruder(2, 20, 18), retreatIntruder(3, 20, 22))
	groups := []SavedGroup{
		{ID: 1, Selector: 1, Owner: SavedGroupReference{Class: 1, Owner: SelfSlot}, Members: []SavedGroupMember{{Entity: 1, Bound: true}}},
		{ID: 2, Selector: 2, Owner: SavedGroupReference{Class: 1, Owner: 3}, Members: []SavedGroupMember{{Entity: 3, Bound: true}, {Entity: 2, Bound: true}}},
	}
	if err := w.ImportSavedGroups(groups, nil); err != nil {
		t.Fatal(err)
	}
	if err := w.ImportSavedGroupPlayers([]SavedGroupPlayer{{ID: 7, Slot: SelfSlot}, {ID: 9, Slot: 3}}, []SavedGroupContainer{{GroupID: 1, PlayerID: 7}, {GroupID: 2, PlayerID: 9}}); err != nil {
		t.Fatal(err)
	}
	w.RebuildLoadedActorTraversal()
	if !reflect.DeepEqual(w.ActorTraversal(), []EntityID{1, 3, 2}) {
		t.Fatal("LOAD reconstructed identity order", w.ActorTraversal())
	}
}

func TestActorTraversalIdentityPermutationPreservesSelectionAndBytes(t *testing.T) {
	w := selectionWorld(t, retreatIntruder(2, 20, 18), retreatIntruder(3, 20, 22))
	if err := w.RestoreActorTraversal([]EntityID{1, 3, 2}); err != nil {
		t.Fatal(err)
	}
	before := mustMarshal(t, w)
	if err := w.RestoreActorIdentities(map[EntityID]EntityID{1: 8, 2: 3, 3: 1}, nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(w.ActorTraversal(), []EntityID{8, 1, 3}) || w.entities[w.reacquisitionVictim(indexOfEntity(w.entities, 8))].ID != 3 {
		t.Fatal("identity permutation changed traversal or next selection", w.ActorTraversal())
	}
	if err := w.RestoreActorIdentities(map[EntityID]EntityID{8: 1, 3: 2, 1: 3}, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, mustMarshal(t, w)) {
		t.Fatal("inverse permutation changed explicit traversal bytes")
	}
}

func TestActorTraversalPresenceEditsPreserveSurvivorsAndRejectBadIdentities(t *testing.T) {
	w := selectionWorld(t, retreatIntruder(2, 20, 18), retreatIntruder(3, 20, 22))
	if err := w.RestoreActorTraversal([]EntityID{1, 3, 2}); err != nil {
		t.Fatal(err)
	}
	actors := w.ActorTraversal()
	actors[0] = 99
	if w.ActorTraversal()[0] != 1 {
		t.Fatal("traversal reader exposed live storage")
	}
	actions := actionCopy(t, w.Actions())
	actions.Actors[1].OffMap = true
	if err := w.RestoreActions(actions, nil); err != nil || !reflect.DeepEqual(w.ActorTraversal(), []EntityID{1, 3}) {
		t.Fatal("presence edit lost survivors", err, w.ActorTraversal())
	}
	actions = actionCopy(t, w.Actions())
	actions.Actors[1].OffMap = false
	if err := w.RestoreActions(actions, nil); err != nil || !reflect.DeepEqual(w.ActorTraversal(), []EntityID{1, 3, 2}) || w.reacquisitionVictim(0) != 1 {
		t.Fatal("return edit failed tail append or next selection", err, w.ActorTraversal())
	}
	before := w.Hash()
	for _, bad := range [][]EntityID{{1, 3, 3}, {1, 3, 99}} {
		actions = actionCopy(t, w.Actions())
		actions.ActorTraversal = &bad
		if err := w.RestoreActions(actions, nil); err == nil || w.Hash() != before {
			t.Fatal("invalid traversal identity was admitted or mutated World", bad, err)
		}
	}
	if err := w.RestoreActorTraversal([]EntityID{1, 3}); err == nil || w.Hash() != before {
		t.Fatal("native traversal accepted an incomplete list")
	}
}

func TestActorTraversalLivingAdmissionKeepsUnchangedBytesAndAppendsNewActors(t *testing.T) {
	w := selectionWorld(t, retreatIntruder(2, 20, 18), retreatIntruder(3, 20, 22))
	if err := w.RestoreActorTraversal([]EntityID{1, 3, 2}); err != nil {
		t.Fatal(err)
	}
	e := w.entities[1]
	e.SourceBinding = SourceBinding{Class: 1, ArchiveIndex: 2, Identity: 0x01000002}
	e.ActorLoad = ActorLoad{Present: true, Source: SourceActor{Class: 1}}
	e.TokenSize = 1
	w.entities[1] = e
	before := mustMarshal(t, w)
	if err := w.ImportOriginalLivingActors([]OriginalLivingActor{{Entity: e}}); err != nil || !bytes.Equal(before, mustMarshal(t, w)) {
		t.Fatal("unchanged living admission changed bytes", err)
	}
	e.OffMap = true
	if err := w.ImportOriginalLivingActors([]OriginalLivingActor{{Entity: e}}); err != nil || !reflect.DeepEqual(w.ActorTraversal(), []EntityID{1, 3}) {
		t.Fatal("living admission did not unlink off-map actor", err, w.ActorTraversal())
	}
	e.OffMap = false
	if err := w.ImportOriginalLivingActors([]OriginalLivingActor{{Entity: e}}); err != nil || !reflect.DeepEqual(w.ActorTraversal(), []EntityID{1, 3, 2}) {
		t.Fatal("living admission did not append returned actor", err, w.ActorTraversal())
	}
	e.ID, e.Y = 4, 23
	e.SourceBinding.ArchiveIndex, e.SourceBinding.Identity = 4, 0x01000004
	if err := w.ImportOriginalLivingActors([]OriginalLivingActor{{Entity: e, New: true}}); err != nil || !reflect.DeepEqual(w.ActorTraversal(), []EntityID{1, 3, 2, 4}) {
		t.Fatal("living admission did not append new actor", err, w.ActorTraversal())
	}
}

func inactiveRetreatFailureWorld(t *testing.T, mover bool) *World {
	t.Helper()
	w := selectionWorld(t, retreatIntruder(2, 20, 18), retreatIntruder(3, 21, 20))
	w.entities[0].Owner = 2
	w.relations.Set(2, 3, 1)
	group := SavedGroup{ID: 1, Selector: 1, Owner: SavedGroupReference{Class: 1, Owner: 2}, Members: []SavedGroupMember{{Entity: 1, Bound: true}}}
	if err := w.ImportSavedGroups([]SavedGroup{group}, nil); err != nil {
		t.Fatal(err)
	}
	e := &w.entities[0]
	e.ActorState = actorStateRetreat
	e.Retreat = RetreatContinuation{Known: true, Pending: true, X: 17, Y: 20, Failure: !mover}
	if mover {
		motion := SavedActorMotion{Entity: e.ID, Current: true}
		motion.Mover[0x98] = 1
		w.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{motion}}
	}
	if w.retreatExecutorActive(0) {
		t.Fatal("fixture executor must be inactive")
	}
	return w
}

func TestRetreatInactiveEnteredZeroDoesNotConsumeFailure(t *testing.T) {
	for _, mover := range []bool{false, true} {
		w := inactiveRetreatFailureWorld(t, mover)
		before := w.entities[0]
		if w.stepRetreatExecutor(0) || !reflect.DeepEqual(w.entities[0], before) {
			t.Fatal("inactive entered-zero changed pending/failure or physical state", mover, w.entities[0])
		}
		if mover && w.motionFor(before.ID).Mover[0x98] != 1 {
			t.Fatal("inactive entered-zero consumed current mover failure")
		}
	}
}

func TestRetreatFailureActivityBoundaryControls(t *testing.T) {
	for _, mover := range []bool{false, true} {
		for _, enteredNonzero := range []bool{false, true} {
			w := inactiveRetreatFailureWorld(t, mover)
			e := &w.entities[0]
			wantPhase, wantCountdown := AttackReady, int32(0)
			if enteredNonzero {
				w.orderAttack(0, 2)
				if mover {
					w.motionFor(e.ID).Current, w.motionFor(e.ID).Issue = true, ""
				}
				e.AttackPhase, e.AttackCountdown = AttackCharging, 1
				e.Retreat.Progress, e.Retreat.Counter, e.Retreat.Complete = 1, 2, true
				wantPhase, wantCountdown = AttackCharging, 1
			} else {
				w.savedGroups.Groups[0].AI[0x45] = 1
			}
			if w.stepRetreatExecutor(0) || !e.HasAttackTarget || e.AttackTarget != 3 || e.Retreat.Progress != 1 || e.Retreat.Counter != 0 || e.Retreat.Pending || e.Retreat.Failure || e.Retreat.Complete {
				t.Fatal("admitted failure tail lost replacement/progress", mover, enteredNonzero, *e)
			}
			if e.AttackPhase != wantPhase || e.AttackCountdown != wantCountdown {
				t.Fatal("failure tail reset the retained physical phase")
			}
			if mover && w.motionFor(e.ID).Mover[0x98] != 0 {
				t.Fatal("admitted failure tail did not consume mover failure")
			}
		}
	}
}

func TestRetreatCompletionClearRemainsSerializable(t *testing.T) {
	for _, phase := range []AttackPhase{AttackCharging, AttackBoundaryOne} {
		w := selectionWorld(t, retreatIntruder(2, 21, 20))
		w.orderAttack(0, 2)
		e := &w.entities[0]
		e.ActorState, e.AttackPhase = actorStateRetreat, phase
		if phase == AttackCharging {
			e.AttackCountdown = 1
		}
		e.Retreat = RetreatContinuation{Known: true, Pending: true, X: 17, Y: 20, Progress: 1, Counter: 2, Complete: true}
		countdown := e.AttackCountdown
		Step(w, nil)
		if !e.HasAttackTarget || e.AttackTarget != 2 || e.AttackPhase != phase || e.AttackCountdown != countdown || e.Retreat.Progress != 0 || !e.Retreat.Pending || e.HasTarget || w.entities[1].HP != 100 {
			t.Fatal("completion-clear dispatched or lost/advanced physical carrier", *e)
		}
		var cold World
		if err := cold.UnmarshalBinary(mustMarshal(t, w)); err != nil || cold.Hash() != w.Hash() {
			t.Fatal("completion-clear is not a readable byte boundary", phase, err)
		}
		Step(w, nil)
		Step(&cold, nil)
		if cold.Hash() != w.Hash() || w.entities[0].Retreat.Pending || w.entities[0].AttackPhase != AttackReady || w.entities[1].HP != 100 {
			t.Fatal("cold completion-clear changed next pending action")
		}
	}
}

func TestRawOriginalRetreatAdmissionFollowsControllerAndActorGates(t *testing.T) {
	setup := func(t *testing.T, owner uint32, activity uint8, stage, progress uint8, safeMode bool, dialect ScriptDialect) *World {
		t.Helper()
		w := engWorld(t, engRel(t, [3]uint32{2, 3, 1}),
			withdrawalFighter(1, 2, 20, 20, 100),
			withdrawalFighter(2, 3, 24, 20, 100),
			withdrawalFighter(3, 2, 20, 22, 100))
		if dialect == ScriptROM2 {
			w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
		}
		w.safeMode = safeMode
		w.entities[0].Owner = owner
		if owner != 0 {
			w.relations.Set(owner, 3, 1)
		}
		if activity != 0 && owner != SelfSlot && owner != 0 {
			w.entities[2].Owner = SelfSlot
		}
		g := SavedGroup{ID: 41, Selector: 27, Members: []SavedGroupMember{{Entity: 1, Bound: true}}}
		g.AI[0x45] = activity
		o := SavedActorOrder{Entity: 1, State: 0x16, RepairStage: stage}
		o.Raw[9] = progress
		o.Raw[0x15] = 7
		if err := w.ImportSavedGroups([]SavedGroup{g}, []SavedActorOrder{o}); err != nil {
			t.Fatal(err)
		}
		w.tick = scriptPassPhase
		return w
	}

	t.Run("admitted active group dispatches retreat", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			owner    uint32
			activity uint8
			safeMode bool
			dialect  ScriptDialect
		}{
			{name: "self active group", owner: SelfSlot, activity: 1},
			{name: "computer active group", owner: 4, activity: 1},
			{name: "controller override", owner: 4, activity: 0, safeMode: true},
			{name: "second game self active group", owner: SelfSlot, activity: 1, dialect: ScriptROM2},
			{name: "second game computer active group", owner: 4, activity: 1, dialect: ScriptROM2},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dialect := ScriptROM1
				if tc.dialect == ScriptROM2 {
					dialect = ScriptROM2
				}
				w := setup(t, tc.owner, tc.activity, 0, 0, tc.safeMode, dialect)
				if issues := w.SavedGroupIssues(); len(issues) != 0 {
					t.Fatalf("unexpected issues: %v", issues)
				}
				Step(w, nil)
				e := w.entities[0]
				if e.ActorState != actorStateRetreat || !e.HasTarget || (e.X == 20 && e.Y == 20 && e.Transit == 0) || !e.Retreat.Known || w.savedOrder(1).Authored {
					t.Fatalf("raw 0x16 did not dispatch through retreat executor: entity=%+v order=%+v", e, w.savedOrder(1))
				}
				// The second game's profile set on a first-game World does not
				// marshal, so only the first game takes the byte round trip.
				if dialect == ScriptROM2 {
					return
				}
				var cold World
				if err := cold.UnmarshalBinary(mustMarshal(t, w)); err != nil || cold.Hash() != w.Hash() {
					t.Fatalf("raw 0x16 state failed round-trip: %v", err)
				}
			})
		}
	})

	t.Run("blocked gates stay withheld", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			owner    uint32
			activity uint8
			stage    uint8
			progress uint8
			dialect  ScriptDialect
			wantMsg  string
		}{
			{name: "inactive group", owner: 4, activity: 0, stage: 0, progress: 0, dialect: ScriptROM1},
			{name: "unrepaired stage", owner: SelfSlot, activity: 1, stage: 7, progress: 0, dialect: ScriptROM1, wantMsg: "retreat repair skipped by source stage 7"},
			{name: "ownerless actor", owner: 0, activity: 1, stage: 0, progress: 0, dialect: ScriptROM1, wantMsg: "retreat lacks an owning player"},
			{name: "unsupported progress", owner: SelfSlot, activity: 1, stage: 0, progress: 5, dialect: ScriptROM1, wantMsg: "retreat progress 5 continuation unsupported"},
			{name: "second game unrepaired stage", owner: SelfSlot, activity: 1, stage: 7, progress: 0, dialect: ScriptROM2, wantMsg: "retreat repair skipped by source stage 7"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w := setup(t, tc.owner, tc.activity, tc.stage, tc.progress, false, tc.dialect)
				beforeIssues := w.SavedGroupIssues()
				before := *w.savedOrder(1)
				Step(w, nil)
				if w.entities[0].HasTarget || w.entities[0].X != 20 || !reflect.DeepEqual(before, *w.savedOrder(1)) {
					t.Fatalf("gated raw 0x16 dispatched: entity=%+v order=%+v", w.entities[0], w.savedOrder(1))
				}
				if tc.wantMsg != "" && (len(beforeIssues) == 0 || !bytes.Contains([]byte(beforeIssues[0]), []byte(tc.wantMsg))) {
					t.Fatalf("issues = %v, want %q", beforeIssues, tc.wantMsg)
				}
			})
		}
	})
}

func TestRetreatProgressCounterIncrementsOnlyInStrikeAndCastArms(t *testing.T) {
	for _, tc := range []struct {
		name         string
		progress     uint8
		complete     bool
		heldComplete uint32
		busy         bool
		strike       bool
		wantCounter  uint8
		wantProgress uint8
		wantCleared  bool
	}{
		{name: "progress 1 incomplete", progress: 1, strike: true, wantCounter: 8, wantProgress: 1, wantCleared: false},
		{name: "progress 1 without a strike", progress: 1, wantCounter: 8, wantProgress: 0, wantCleared: true},
		{name: "progress 1 complete", progress: 1, strike: true, complete: true, wantCounter: 8, wantProgress: 0, wantCleared: true},
		{name: "progress 1 saved completion residue", progress: 1, strike: true, heldComplete: 1, wantCounter: 8, wantProgress: 0, wantCleared: true},
		{name: "progress 2 cast held", progress: 2, busy: true, wantCounter: 8, wantProgress: 2, wantCleared: false},
		{name: "progress 2 without a cast", progress: 2, wantCounter: 8, wantProgress: 0, wantCleared: true},
		{name: "progress 3 active crossing", progress: 3, busy: true, wantCounter: 7, wantProgress: 3, wantCleared: false},
		{name: "progress 3 centred", progress: 3, busy: false, wantCounter: 7, wantProgress: 0, wantCleared: true},
		{name: "progress 4 stone held", progress: 4, busy: true, wantCounter: 7, wantProgress: 4, wantCleared: false},
		{name: "progress 4 stone released", progress: 4, busy: false, wantCounter: 7, wantProgress: 0, wantCleared: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := selectionWorld(t)
			e := &w.entities[0]
			e.ActorState = actorStateRetreat
			e.Retreat = RetreatContinuation{Known: true, Progress: tc.progress, Counter: 7, Complete: tc.complete}
			if tc.heldComplete != 0 {
				e.HeldOrder = HeldOrder{Kind: HeldOrderResidue, Complete: tc.heldComplete}
			}
			if tc.strike {
				e.HasAttackTarget = true
			}
			if tc.progress == 2 && tc.busy {
				e.CastWait = 9
			}
			if tc.progress == 3 && tc.busy {
				e.Transit, e.TransitTotal = 2, 4
			}
			if tc.progress == 4 && tc.busy {
				w.attached = []ActiveEffect{{Target: e.ID, Spell: 20, Kind: EffectAbsorption, Mode: EffectDuration, Remaining: 5}}
			}
			cleared := w.consumeRetreatProgress(0)
			if cleared != tc.wantCleared || e.Retreat.Counter != tc.wantCounter || e.Retreat.Progress != tc.wantProgress {
				t.Fatalf("got cleared=%v counter=%d progress=%d, want cleared=%v counter=%d progress=%d",
					cleared, e.Retreat.Counter, e.Retreat.Progress, tc.wantCleared, tc.wantCounter, tc.wantProgress)
			}
		})
	}

	t.Run("second game steps and holds leave the counter too", func(t *testing.T) {
		for _, prog := range []uint8{3, 4} {
			w := selectionWorld(t)
			w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
			e := &w.entities[0]
			e.ActorState = actorStateRetreat
			e.Retreat = RetreatContinuation{Known: true, Progress: prog, Counter: 7}
			w.consumeRetreatProgress(0)
			if e.Retreat.Counter != 7 {
				t.Fatalf("second game progress %d counter = %d, want 7", prog, e.Retreat.Counter)
			}
		}
	})
}

func TestRetreatCastEndedInAnyWayLetsTheCasterFlee(t *testing.T) {
	for _, second := range []bool{false, true} {
		for _, tc := range []struct {
			name string
			blow bool
			end  func(w *World)
		}{
			{name: "target felled by an ally's blow", blow: true},
			{name: "target felled", end: func(w *World) { w.entities[1].HP = -20; w.clearFelled(1) }},
			{name: "target reference cleared", end: func(w *World) { w.entities[1].OffMap = true; w.clearInvalidTargetReferences(2) }},
			{name: "spell removed", end: func(w *World) { w.entities[0].KnownSpells = 0 }},
			{name: "cast record dropped", end: func(w *World) { w.bookCasts = nil }},
		} {
			e := spMage(1, 13, 13, 60, 1000, 1000, 1<<1)
			e.Owner, e.AttackCharge, e.AttackRelax, e.ScanRange = 2, 24, 12, 8
			b, c := spEnt(2, 14, 13), spEnt(3, 13, 16)
			b.Owner, c.Owner = 3, 3
			entities := []Entity{e, b, c}
			cmds := []Command{Cast(1, 2, 1)}
			if tc.blow {
				f := withdrawalFighter(4, 2, 15, 13, 100)
				f.DamageBase, f.AttackCharge = 300, 4
				entities, cmds = append(entities, f), append(cmds, Attack(4, 2))
			}
			w := spWorld(t, 42, []SpellRule{{ID: 1, ManaCost: 5, MaxRange: 10, DamageMin: 4, DamageMax: 4, TargetsUnit: true, Damaging: true}}, entities...)
			if second {
				asSecondGame(t, w)
			}
			w.relations.Set(2, 3, 1)
			w.relations.Set(3, 2, 1)
			stepRead(w, cmds)
			Step(w, []Command{GroupRetreat(1, 2, 91)})
			if len(w.bookCasts) != 1 || w.entities[0].Retreat.Progress != 2 {
				t.Fatalf("second=%t %s: no cast under Retreat: %+v", second, tc.name, w.entities[0].Retreat)
			}
			if tc.end != nil {
				tc.end(w)
			}
			for range 300 {
				Step(w, nil)
			}
			if got := w.entities[0]; got.X == 13 && got.Y == 13 || got.Retreat.Progress != 0 || got.Retreat.Pending {
				t.Errorf("second=%t %s: caster at (%d,%d), %+v", second, tc.name, got.X, got.Y, got.Retreat)
			}
		}
	}
}

func TestRawRetreatProgressResumesWithOrWithoutItsCarrier(t *testing.T) {
	for _, tc := range []struct {
		name               string
		progress, castWait uint8
		lead               uint64
		phase              AttackPhase
	}{
		{name: "progress 0"},
		{name: "progress 1 no strike", progress: 1},
		{name: "progress 1 strike at the pass", progress: 1, phase: AttackCharging},
		{name: "progress 1 strike before the pass", progress: 1, lead: 10, phase: AttackCharging},
		{name: "progress 1 strike ends before the pass", progress: 1, lead: 10, phase: AttackRelaxing},
		{name: "progress 2 no cast", progress: 2},
		{name: "progress 2 recovery ends before the pass", progress: 2, castWait: 3, lead: 10},
		{name: "progress 2 recovery spans the pass", progress: 2, castWait: 30, lead: 10},
		{name: "progress 3", progress: 3},
		{name: "progress 4", progress: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := engWorld(t, engRel(t, [3]uint32{2, 3, 1}),
				withdrawalFighter(1, SelfSlot, 20, 20, 100),
				withdrawalFighter(2, 3, 21, 20, 100),
				withdrawalFighter(3, 2, 20, 22, 100))
			w.relations.Set(SelfSlot, 3, 1)
			g := SavedGroup{ID: 41, Selector: 27, Members: []SavedGroupMember{{Entity: 1, Bound: true}}}
			g.AI[0x45] = 1
			o := SavedActorOrder{Entity: 1, State: 0x16}
			o.Raw[9] = tc.progress
			if err := w.ImportSavedGroups([]SavedGroup{g}, []SavedActorOrder{o}); err != nil {
				t.Fatal(err)
			}
			e := &w.entities[0]
			if tc.phase != AttackReady {
				e.AttackCharge, e.AttackRelax = 5, 5
				e.HasAttackTarget, e.AttackTarget, e.AttackTargetKind = true, 2, AttackTargetUnit
				e.AttackPhase, e.AttackCountdown = tc.phase, 3
			}
			e.CastWait = uint16(tc.castWait)
			w.tick = 16 + scriptPassPhase - tc.lead
			if issues := w.SavedGroupIssues(); len(issues) != 0 {
				t.Fatalf("issues %v", issues)
			}
			for range 200 {
				Step(w, nil)
			}
			if got := w.entities[0]; got.X == 20 || got.Retreat.Progress != 0 || got.Retreat.Pending {
				t.Fatalf("actor at (%d,%d), %+v", got.X, got.Y, got.Retreat)
			}
		})
	}
}
