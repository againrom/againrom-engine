package sim

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"
)

func widenedGroupRoamPin(old []byte) []byte {
	out := append(bytes.Clone(old), 0, 0, 0, 0)
	out[0] = 87
	return widenedScorchedPin(out)
}
func strippedGroupRoamPin(form []byte) []byte {
	out := strippedScorchedPin(form)
	if len(out) > 0 && out[0] >= 87 {
		span := int(binary.LittleEndian.Uint32(out[len(out)-4:]))
		out = out[:len(out)-4-span]
		out[0] = 86
	}
	return out
}

func roamWorld1148(t *testing.T) *World {
	t.Helper()
	w, err := NewWorld(17, Bounds{Width: 80, Height: 80}, ModeCanonical, nil, []Entity{
		{ID: 1, Owner: 9, Group: 19, X: 30, Y: 30, HP: 100, MaxHP: 100},
		{ID: 2, Owner: 9, Group: 19, X: 31, Y: 30, HP: 100, MaxHP: 100},
	})
	if err != nil {
		t.Fatal(err)
	}
	wakeGroups(w)
	return w
}

func TestGroupRoam1148CommandAndColdContinuation(t *testing.T) {
	w := roamWorld1148(t)
	if !groupOrderSupported(17) || groupOrderSupported(18) {
		t.Fatal("wrong support table")
	}
	regGroup(t, w, 9, 19).AI[0x15] = 50
	w.entities[0].HasTarget, w.entities[0].TargetX, w.entities[0].TargetY = true, 50, 50
	w.cmdGroupOrder(ScriptInstant{Op: ScriptInstantGroupOrder, HasGroup: true, Group: 19, Args: [10]int32{17, 70, 60}})
	g := regGroup(t, w, 9, 19)
	if g.AI[0x20] != 17 || g.AI[10] != 30 || g.AI[11] != 30 || g.AI[0x15] != 50 || !w.entities[0].HasTarget {
		t.Fatal("command17 seed/counter, or it ended the running walk", g)
	}
	w.clearOrder(0)
	for range 130 {
		cold := retreatRoundTrip1089(t, w)
		Step(w, nil)
		Step(cold, nil)
		if w.Hash() != cold.Hash() {
			t.Fatal("Roam differs after cold LOAD")
		}
		for _, e := range w.entities {
			if e.HasTarget || e.X < 30 || e.X > 31 || e.Y != 30 {
				t.Fatal("Group cell was invented as member destination", e)
			}
		}
	}
	if g := regGroup(t, w, 9, 19); g.AI[0x15] == 50 || g.AI[10] == 30 && g.AI[11] == 30 {
		t.Fatal("Roam never evaluated")
	}
}

func TestGroupRoam1148RerollBoundariesAndNoValidCell(t *testing.T) {
	for _, tc := range []struct {
		distance int32
		counter  byte
		roll     bool
	}{{9, 50, true}, {10, 50, false}, {10, 51, true}} {
		w := roamWorld1148(t)
		w.entities[0].X = 30 + tc.distance
		before := w.rng
		dst, c, ok := w.rollRoamCell(cell{30, 30}, []int{0}, tc.counter)
		if !ok || (w.rng != before) != tc.roll || tc.roll && (c != 0 || dst == (cell{30, 30})) || !tc.roll && (c != 50 || dst != (cell{30, 30})) {
			t.Fatal("reroll threshold", tc, dst, c, ok)
		}
	}
}

func TestGroupRoam1148SavedSetterPreservesOtherRawFields(t *testing.T) {
	w := savedGroupWorld(t)
	g := &w.savedGroups.Groups[0]
	before := g.AI
	first := w.entities[indexOfEntity(w.entities, g.Members[0].Entity)]
	g.AI[0x15] = 37
	before[0x15] = 37
	w.cmdGroupOrder(ScriptInstant{HasGroup: true, Group: 19, Args: [10]int32{17, 70, 60}})
	before[0x20] = 17
	binary.LittleEndian.PutUint16(before[10:], uint16(first.X)|uint16(first.Y)<<8)
	if g.AI != before {
		t.Fatal("saved Group writes differ")
	}
	if !reflect.DeepEqual(retreatRoundTrip1089(t, w).savedGroups, w.savedGroups) {
		t.Fatal("saved command lost on LOAD")
	}
}

func TestGroupRoam1148LiteralFooterAndAtomicRefusals(t *testing.T) {
	w := roamWorld1148(t)
	w.groups[0].roamCounter = 51
	b := strippedScorchedPin(mustMarshal(t, w))
	if b[0] != 87 || !bytes.Equal(b[len(b)-13:], []byte{9, 0, 0, 0, 19, 0, 0, 0, 51, 9, 0, 0, 0}) {
		t.Fatal("literal Group counter footer")
	}
	for _, mutate := range []func([]byte){
		func(b []byte) { b[len(b)-5] = 0 },
		func(b []byte) { b[len(b)-13] = 8 },
		func(b []byte) { binary.LittleEndian.PutUint32(b[len(b)-4:], 0xffffffff) },
		func(b []byte) { binary.LittleEndian.PutUint32(b[len(b)-4:], 8) },
	} {
		bad := bytes.Clone(b)
		mutate(bad)
		before := w.Hash()
		if w.UnmarshalBinary(widenedScorchedPin(bad)) == nil || w.Hash() != before {
			t.Fatal("non-atomic malformed Group counter")
		}
	}
}

func TestGroupRoam1148Historical86Pins(t *testing.T) {
	for _, tc := range []struct {
		form []byte
		hash uint64
	}{{pinBytesHistorical, 0x346cf600ac185ef1}, {rtfBytesHistorical, 0x285c8ca36b96e898}} {
		old := strippedGroupRoamPin(tc.form)
		// pinBytes and rtfBytes both close on entityIDFloorLen=10 (see their own
		// var declarations); the widen chain up to widenedAttackNoticePin stops
		// at form93 to keep areaHeaderDigest1164's frozen digest untouched, so
		// form94's own outermost floor wrap is applied here explicitly.
		if old[0] != 86 || fnv1a(old) != tc.hash || !bytes.Equal(widenedEntityIDFloorPin(widenedGroupRoamPin(old), 10), tc.form) {
			t.Fatal("historical form86 changed outside the new footer/tag")
		}
	}
}

func importedRoamWorld1148(t *testing.T) *World {
	t.Helper()
	w := roamWorld1148(t)
	g := SavedGroup{ID: 71, Selector: 19, Members: []SavedGroupMember{{2, 2, true}, {1, 1, true}}}
	g.AI[0x45], g.AI[0x20], g.AI[0x15] = 1, 3, 50
	orders := []SavedActorOrder{{Entity: 1, State: 0xb}, {Entity: 2, State: 0xb}}
	for i := range orders {
		orders[i].Raw[10], orders[i].Raw[11] = uint8(30+i), 30
	}
	if err := w.ImportSavedGroups([]SavedGroup{g}, orders); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestGroupRoam1148CompiledTriggerAndPersistence(t *testing.T) {
	for _, imported := range []bool{false, true} {
		w := roamWorld1148(t)
		if imported {
			w = importedRoamWorld1148(t)
		}
		w.script = mustScript(t, []ScriptCheck{constCheck(0, 1), constCheck(1, 1)},
			[]ScriptInstant{{Op: ScriptInstantGroupOrder, HasGroup: true, Group: 19, Args: [10]int32{17, 70, 70}}},
			[]ScriptTrigger{{Pairs: [3]ScriptPair{pair(0, 1, ScriptCmpEQ)}, Instants: acts(0), Once: true}})
		if len(w.script.Unsupported()) != 0 {
			t.Fatal("compiled command17 still reports a gap")
		}
		w.scriptPass(nil)
		if w.latches[0] == 0 || w.savedGroups.Groups[0].AI[0x20] != 17 {
			t.Fatal("trigger did not reach command17", imported)
		}
		for range 130 {
			cold := retreatRoundTrip1089(t, w)
			Step(w, nil)
			Step(cold, nil)
			if w.Hash() != cold.Hash() {
				t.Fatal("compiled Roam continuation diverged", imported)
			}
		}
	}
}

func TestGroupRoam1148RefusedSelectorIsAtomic(t *testing.T) {
	for _, fault := range []string{"no-selector", "absent", "empty", "unbound", "duplicate"} {
		w := savedGroupWorld(t)
		in := ScriptInstant{HasGroup: true, Group: 19, Args: [10]int32{17}}
		switch fault {
		case "no-selector":
			in.HasGroup = false
		case "absent":
			in.Group = 987
		case "empty":
			in.Group = 88
		case "unbound":
			w.savedGroups.Groups[0].Members[1].Bound = false
		case "duplicate":
			w.savedGroups.Groups[1].Selector = 19
		}
		before := w.Hash()
		w.cmdGroupOrder(in)
		if w.Hash() != before {
			t.Fatal("refused command partly changed state", fault)
		}
	}
}

func TestGroupRoam1148KeepsActorStateButSupersedesPatrol(t *testing.T) {
	checkRoamEmptyRouteWalksToSharedPoint(t)
	w := roamWorld1148(t)
	// A dormant Group (no party unit near, AI-ACTIVITY-324): only the actor
	// layer could move the old patroller, and Roam supersedes it.
	clear(w.savedGroups.Groups[0].AI[0x48:0x4c])
	w.cmdGroupOrder(ScriptInstant{HasGroup: true, Group: 19, Args: [10]int32{14, 50, 50}})
	before := w.entities[0]
	w.cmdGroupRoam(19)
	e := w.entities[0]
	if e.ActorState != actorStatePatrol || e.PatrolHeadX != before.PatrolHeadX || e.PatrolTailX != before.PatrolTailX || e.PatrolLeg != before.PatrolLeg || e.HasTarget != before.HasTarget {
		t.Fatal("command17 rebuilt the old patrol ring or ended the running walk")
	}
	w.clearOrder(0)
	for range 32 {
		Step(w, nil)
	}
	if w.entities[0].X != 30 || w.entities[0].Y != 30 || w.entities[0].HasTarget {
		t.Fatal("old actor patrol decided alongside Roam")
	}
	w.commandPatrol([]int{0}, cell{50, 50})
	for range 32 {
		Step(w, nil)
	}
	if w.entities[0].X == 30 && w.entities[0].Y == 30 && !w.entities[0].HasTarget {
		t.Fatal("new player patrol did not leave the Roam group")
	}
	_ = retreatRoundTrip1089(t, w)
}

func TestGroupRoam1148CounterThresholdAndReplacement(t *testing.T) {
	w := roamWorld1148(t)
	group := regGroup(t, w, 9, 19)
	group.AI[0x20], group.AI[0x15] = orderRoam, 50
	group.AI[10], group.AI[11] = 50, 50
	g := aiGroup{owner: 9, group: 19, members: []int{0, 1}}
	regDecide(t, w, g.owner, g.group, g.members)
	if group.AI[0x15] != 51 || group.AI[10] != 50 || group.AI[11] != 50 {
		t.Fatal("counter50 did not increment after evaluation")
	}
	regDecide(t, w, g.owner, g.group, g.members)
	if group.AI[0x15] != 1 || group.AI[10] == 50 && group.AI[11] == 50 {
		t.Fatal("counter51 did not reroll/reset then increment")
	}
	group.AI[0x15] = 255
	w.cmdGroupOrder(ScriptInstant{HasGroup: true, Group: 19, Args: [10]int32{3}})
	if regGroup(t, retreatRoundTrip1089(t, w), 9, 19).AI[0x15] != 255 {
		t.Fatal("replacement order lost retained counter")
	}
	w.cmdGroupRoam(19)
	regDecide(t, w, g.owner, g.group, g.members)
	if group.AI[0x15] != 1 {
		t.Fatal("counter255 did not reset before increment")
	}
}

func TestGroupRoam1148BoundedRerollFallback(t *testing.T) {
	w, err := NewWorld(94, Bounds{17, 40}, ModeCanonical, nil, []Entity{{ID: 1, X: 8, Y: 8}})
	if err != nil {
		t.Fatal(err)
	}
	// Only south reaches the inset rectangle. This literal SplitMix64 seed
	// draws no south direction in its first32 calls; the state is seed+32*gamma.
	dst, counter, ok := w.rollRoamCell(cell{8, 8}, []int{0}, 0)
	if !ok || dst != (cell{8, 28}) || counter != 0 || w.rng.state != 0xc6ef372fe94f82fe {
		t.Fatal("bounded fallback did not terminate at32 draws", dst, counter, w.rng)
	}
}

func TestGroupRoam1148SavedStopWritesAndRetainedOrder(t *testing.T) {
	w := importedRoamWorld1148(t)
	o := w.savedOrder(1)
	o.State, o.Patrol = 0xa, []uint16{0x1e1e, 0x3232}
	binary.LittleEndian.PutUint16(o.Raw[2:], 0x3232)
	o.Raw[8], o.Raw[0x14] = 5, 99
	for _, at := range []int{0x38, 0x50, 0x60} {
		binary.LittleEndian.PutUint32(o.Raw[at:], 0x12345678)
	}
	before := *o
	before.Patrol = append([]uint16(nil), o.Patrol...)
	w.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{{Entity: 1, ActorAction: 7}}}
	binary.LittleEndian.PutUint32(w.motionFor(1).Mover[0x7c:], 0xffffffff)
	w.cmdGroupRoam(19)
	want := before
	want.Raw[0x14] = uint8(w.entities[0].Reach)
	for _, at := range []int{0x38, 0x50, 0x60} {
		clear(want.Raw[at : at+4])
	}
	if !reflect.DeepEqual(*w.savedOrder(1), want) || w.motionFor(1).ActorAction != 0 || binary.LittleEndian.Uint32(w.motionFor(1).Mover[0x7c:]) != 0 {
		t.Fatal("STOP changed state/ring/destination or omitted a retained field")
	}
}

func TestGroupRoam1148SameSelectorAcrossNativeOwners(t *testing.T) {
	w, err := NewWorld(17, Bounds{80, 80}, ModeCanonical, nil, []Entity{
		{ID: 8, Owner: 2, Group: 19, X: 40, Y: 40},
		{ID: 7, Owner: 2, Group: 19, X: 30, Y: 30},
		{ID: 6, Owner: 3, Group: 19, X: 50, Y: 50},
	})
	if err != nil {
		t.Fatal(err)
	}
	early, late := regGroup(t, w, 2, 19), regGroup(t, w, 3, 19)
	early.AI[0x15], late.AI[0x15] = 33, 44
	w.cmdGroupRoam(19)
	early, late = regGroup(t, w, 2, 19), regGroup(t, w, 3, 19)
	if early.AI[10] != 0 || early.AI[0x20] == 17 || late.AI[10] != 50 || late.AI[0x20] != 17 {
		t.Fatal("selector reached the earlier owner or missed the later owner's own first member")
	}
	cold := retreatRoundTrip1089(t, w)
	if !reflect.DeepEqual(cloneSavedGroups(w.savedGroups).Groups, cloneSavedGroups(cold.savedGroups).Groups) {
		t.Fatal("owner/group counter binding changed on LOAD")
	}
}

func TestGroupRoam1148WithdrawalKeepsEvaluationAcrossSave(t *testing.T) {
	a := withdrawalFighter(1, 2, 30, 30, 100)
	a.Group, a.Withdraw, a.Speed, a.ScanRange = 19, 100, 1, 20
	a.MaxHP = 101
	b := withdrawalFighter(2, 3, 31, 30, 100)
	b.ScanRange = 0
	w, err := NewRelatedWorld(17, Bounds{80, 80}, ModeCanonical,
		Terrain{}, []Entity{a, b}, nil, engRel(t, [3]uint32{2, 3, 1}))
	if err != nil {
		t.Fatal(err)
	}
	wakeGroups(w)
	w.script = mustScript(t,
		[]ScriptCheck{constCheck(0, 1), constCheck(1, 1)},
		[]ScriptInstant{{Op: ScriptInstantGroupOrder, HasGroup: true,
			Group: 19, Args: [10]int32{17}}},
		[]ScriptTrigger{{Pairs: [3]ScriptPair{pair(0, 1, ScriptCmpEQ)},
			Instants: acts(0), Once: true}})
	w.tick = scriptPassPhase
	Step(w, nil)
	if w.latches[0] == 0 || !w.entities[0].HasTarget || w.entities[0].HasAttackTarget {
		t.Fatal("command17 did not reach automatic withdrawal")
	}
	before := regGroup(t, w, 2, 19).AI[0x15]
	cold := retreatRoundTrip1089(t, w)
	for range 16 {
		Step(w, nil)
		Step(cold, nil)
		if w.Hash() != cold.Hash() {
			t.Fatal("withdrawal Roam changed after cold reload")
		}
	}
	if regGroup(t, w, 2, 19).AI[0x15] == before {
		t.Fatal("withdrawal removed the live Roam group from evaluation")
	}
}

func TestGroupRoam1148MovingMemberCountsTowardDistance(t *testing.T) {
	w := roamWorld1148(t)
	g := regGroup(t, w, 9, 19)
	g.AI[0x20], g.AI[0x15], g.AI[10], g.AI[11] = orderRoam, 50, 30, 30
	w.entities[1].X = 50
	w.entities[1].HasTarget, w.entities[1].TargetX, w.entities[1].TargetY = true, 60, 30
	members, complete := w.savedLiving(g)
	if !complete || len(members) != 2 {
		t.Fatal("moving Roam member vanished from the distance population", members)
	}
	rng := w.rng
	regDecide(t, w, 9, 19, members)
	if g.AI[0x15] != 51 || g.AI[10] != 30 || g.AI[11] != 30 || w.rng != rng {
		t.Fatal("far moving member did not prevent the proximity reroll")
	}
}

// A roam member's refused patrol walk with no route heads for the Group's one
// point, whatever its own cursor holds, and never advances that point
// (R2-ENGINE-4347).
func checkRoamEmptyRouteWalksToSharedPoint(t *testing.T) {
	t.Helper()
	w, err := NewWorld(17, Bounds{Width: 80, Height: 80}, ModeCanonical, nil, []Entity{
		{ID: 1, Owner: 9, Group: 19, X: 30, Y: 30, HP: 100, MaxHP: 100},
		{ID: 2, Owner: 9, Group: 19, X: 31, Y: 30, HP: 100, MaxHP: 100},
	})
	if err != nil {
		t.Fatal(err)
	}
	wakeGroups(w)
	w.cmdGroupOrder(ScriptInstant{Op: ScriptInstantGroupOrder, HasGroup: true, Group: 19, Args: [10]int32{17, 70, 60}})
	w.entities[1].X, w.entities[1].Y = 45, 38
	o := w.ensureSavedOrder(1)
	o.State = 0xa
	o.Patrol = nil
	o.Raw[10], o.Raw[11] = 7, 7
	w.patrolRefusedTail(1)
	g := regGroup(t, w, 9, 19)
	e := w.entities[1]
	if g.AI[10] != 30 || g.AI[11] != 30 || !e.HasTarget || e.TargetX != 30 || e.TargetY != 30 || o.Raw[10] != 30 || o.Raw[11] != 30 {
		t.Fatalf("point (%d,%d) target (%d,%d,%v) order %d,%d", g.AI[10], g.AI[11], e.TargetX, e.TargetY, e.HasTarget, o.Raw[10], o.Raw[11])
	}
}
