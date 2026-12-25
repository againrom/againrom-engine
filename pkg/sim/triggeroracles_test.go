package sim

import (
	"encoding/binary"
	"reflect"
	"testing"
)

// TestTriggerGroupAndPresenceClosureMutations holds the second trigger closure table:
// presence operations 16, 17, 18, 32 and 33, effect-time operations 29 and 30,
// and group sub-commands 10, 11 and 15. Every case states the exact field or
// record the production arm must produce and the untouched state it must not
// move.
func TestTriggerGroupAndPresenceClosureMutations(t *testing.T) {
	cases := []struct {
		name string
		run  func(t *testing.T)
	}{
		{"16: removal changes only the bit and no other field", toPresence16},
		{"17: return keeps every other field and refuses a blocked cell", toPresence17},
		{"18: swap removes the first and refuses a blocked second placement", toPresence18},
		{"32 and 33: group presence leaves outsiders and failed members exact", toPresenceGroup},
		{"29 and 30: every duplicate matching effect updates and nonmatches do not", toEffectTime},
		{"10: attack acquire anchor, engagement and resets", toGroupAttack},
		{"11 and 15: defend and follow state, escort fields and resets", toGroupEscort},
	}
	for _, tc := range cases {
		t.Run(tc.name, tc.run)
	}
}

func toWorld(t *testing.T, ents ...Entity) *World {
	t.Helper()
	w, err := NewTerrainWorld(1, Bounds{Width: 48, Height: 48}, ModeCanonical, Terrain{}, ents, nil)
	if err != nil {
		t.Fatalf("NewTerrainWorld: %v", err)
	}
	return w
}

func toUnit(id EntityID, x, y int32, group uint32) Entity {
	return Entity{ID: id, X: x, Y: y, Group: group, Owner: 9, HP: 10, MaxHP: 10, Reach: 1, Speed: 10}
}

func toSnapshot(w *World) map[EntityID]Entity {
	out := map[EntityID]Entity{}
	for _, e := range w.Entities() {
		out[e.ID] = e
	}
	return out
}

func toWant(t *testing.T, got, want Entity, what string) {
	t.Helper()
	// Every field is compared, RuntimeID included: a failed placement changes
	// nothing, so it must leave the runtime id exact too. A successful
	// placement comparison clears RuntimeID on both sides itself, because the
	// placement re-enters the actor in the runtime-id list and allocates it.
	if got == want {
		return
	}
	gv, wv := reflect.ValueOf(got), reflect.ValueOf(want)
	var fields []string
	for i := 0; i < gv.NumField(); i++ {
		if !gv.Field(i).CanInterface() || !wv.Field(i).CanInterface() {
			continue
		}
		if !reflect.DeepEqual(gv.Field(i).Interface(), wv.Field(i).Interface()) {
			fields = append(fields, gv.Type().Field(i).Name)
		}
	}
	t.Errorf("%s differs in exported top-level fields %v", what, fields)
}

func toPresence16(t *testing.T) {
	w := toWorld(t, toUnit(1, 3, 5, 4), toUnit(2, 6, 7, 4))
	before := toSnapshot(w)
	laNode(w, ScriptInstant{Op: ScriptInstantTakeOffMap, Unit: 1, HasUnit: true})
	after := toSnapshot(w)
	want := before[1]
	want.OffMap = true
	toWant(t, after[1], want, "instant 16 named unit")
	toWant(t, after[2], before[2], "instant 16 unnamed unit")
}

func toPresence17(t *testing.T) {
	// The retained cell is held by another unit, so the exact radius-0 tries
	// fail and the radius-3 neighbourhood places it elsewhere.
	w := toWorld(t, toUnit(1, 3, 3, 4), toUnit(2, 3, 3, 9), toUnit(3, 10, 10, 9))
	laNode(w, ScriptInstant{Op: ScriptInstantTakeOffMap, Unit: 1, HasUnit: true})
	before := toSnapshot(w)
	laNode(w, ScriptInstant{Op: ScriptInstantReturnToMap, Unit: 1, HasUnit: true})
	got := toSnapshot(w)[1]
	if got.OffMap {
		t.Fatal("instant 17 left the unit off the map")
	}
	if got.X == 3 && got.Y == 3 || got.X < 2 || got.X > 5 || got.Y < 2 || got.Y > 5 {
		t.Errorf("instant 17 placed the unit at (%d,%d), want the free neighbourhood of (3,3)", got.X, got.Y)
	}
	want := before[1]
	want.OffMap, want.X, want.Y = false, got.X, got.Y
	// The successful return re-enters the actor in the runtime-id list and
	// allocates its runtime id; that membership is the placement's own state.
	got.SourceBinding.RuntimeID, want.SourceBinding.RuntimeID = 0, 0
	toWant(t, got, want, "instant 17 return except its placement")
	after := toSnapshot(w)
	toWant(t, after[2], before[2], "instant 17 blocker")
	toWant(t, after[3], before[3], "instant 17 outsider")

	// Every cell the search reaches is filled: the failed return changes no
	// field, including the retained cell and the off-map bit.
	ents := []Entity{toUnit(1, 3, 3, 4)}
	id := EntityID(10)
	for x := int32(2); x <= 5; x++ {
		for y := int32(2); y <= 5; y++ {
			ents = append(ents, toUnit(id, x, y, 9))
			id++
		}
	}
	failed := toWorld(t, ents...)
	laNode(failed, ScriptInstant{Op: ScriptInstantTakeOffMap, Unit: 1, HasUnit: true})
	failBefore := toSnapshot(failed)
	laNode(failed, ScriptInstant{Op: ScriptInstantReturnToMap, Unit: 1, HasUnit: true})
	failAfter := toSnapshot(failed)
	for eid, e := range failBefore {
		toWant(t, failAfter[eid], e, "blocked instant 17 failed placement")
	}
	if !failAfter[1].OffMap {
		t.Error("blocked instant 17 put the unit back on the map")
	}
}

// A script's placement draws x then y in the first game and y then x in the
// second, which also keeps the upper rows of a session map free
// (TRIG-RETURN-042, R2-ENGINE-1744, R2-ENGINE-2636).
func TestAScriptPlacesAUnitByItsGamesSearch(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := asWorld(t, second, asFighter(1, SelfSlot, 30, 30), asFighter(2, SelfSlot, 10, 20), asFighter(3, SelfSlot, 40, 11))
		var a, b int32
		for a == b {
			w.rng.state++
			draws := w.rng
			a, b = draws.uniform(placeRadius), draws.uniform(placeRadius)
		}
		laNode(w, ScriptInstant{Op: ScriptInstantSwapOnMap, Unit: 1, HasUnit: true, Unit2: 2, HasUnit2: true})
		want := cell{29 + a, 29 + b}
		if second {
			want = cell{29 + b, 29 + a}
		}
		if e := w.entities[1]; e.OffMap || e.X != want.x || e.Y != want.y {
			t.Errorf("the swap put the unit at (%d,%d) off the map %v, want %+v", e.X, e.Y, e.OffMap, want)
		}
		w.visits = true
		laNode(w, ScriptInstant{Op: ScriptInstantTakeOffMap, Unit: 3, HasUnit: true})
		laNode(w, ScriptInstant{Op: ScriptInstantReturnToMap, Unit: 3, HasUnit: true})
		if e := w.entities[2]; e.OffMap || (e.Y >= 12) != second {
			t.Errorf("the return put the unit on row %d, off the map %v", e.Y, e.OffMap)
		}
	})
}

func toPresence18(t *testing.T) {
	w := toWorld(t, toUnit(1, 3, 3, 4), toUnit(2, 10, 10, 4), toUnit(3, 20, 20, 9))
	before := toSnapshot(w)
	laNode(w, ScriptInstant{Op: ScriptInstantSwapOnMap, Unit: 1, HasUnit: true, Unit2: 2, HasUnit2: true})
	after := toSnapshot(w)
	first := after[1]
	if !first.OffMap || first.X != before[1].X || first.Y != before[1].Y {
		t.Errorf("instant 18 first unit = %+v, want it removed at its retained cell", first)
	}
	wantFirst := before[1]
	wantFirst.OffMap = true
	toWant(t, first, wantFirst, "instant 18 first unit")
	second := after[2]
	if second.OffMap || second.X < 2 || second.X > 5 || second.Y < 2 || second.Y > 5 {
		t.Errorf("instant 18 second unit = %+v, want placement near (3,3)", second)
	}
	wantSecond := before[2]
	wantSecond.OffMap, wantSecond.X, wantSecond.Y = false, second.X, second.Y
	// The successful placement re-enters the second unit in the runtime-id
	// list and allocates its runtime id.
	second.SourceBinding.RuntimeID, wantSecond.SourceBinding.RuntimeID = 0, 0
	toWant(t, second, wantSecond, "instant 18 second unit except its placement")
	toWant(t, after[3], before[3], "instant 18 outsider")

	ents := []Entity{toUnit(1, 3, 3, 4), toUnit(2, 10, 10, 4)}
	id := EntityID(10)
	for x := int32(2); x <= 5; x++ {
		for y := int32(2); y <= 5; y++ {
			ents = append(ents, toUnit(id, x, y, 9))
			id++
		}
	}
	failed := toWorld(t, ents...)
	laNode(failed, ScriptInstant{Op: ScriptInstantTakeOffMap, Unit: 1, HasUnit: true})
	failBefore := toSnapshot(failed)
	laNode(failed, ScriptInstant{Op: ScriptInstantSwapOnMap, Unit: 1, HasUnit: true, Unit2: 2, HasUnit2: true})
	failAfter := toSnapshot(failed)
	wantFirst = failBefore[1]
	wantFirst.OffMap = true
	toWant(t, failAfter[1], wantFirst, "blocked instant 18 first unit")
	for eid, e := range failBefore {
		if eid == 1 {
			continue
		}
		toWant(t, failAfter[eid], e, "blocked instant 18 second/blocker failed placement")
	}
}

func toPresenceGroup(t *testing.T) {
	w := toWorld(t, toUnit(1, 3, 3, 7), toUnit(2, 7, 7, 7), toUnit(3, 10, 10, 9))
	before := toSnapshot(w)
	laNode(w, ScriptInstant{Op: ScriptInstantGroupOffMap, Group: 7, HasGroup: true})
	off := toSnapshot(w)
	for _, id := range []EntityID{1, 2} {
		want := before[id]
		want.OffMap = true
		toWant(t, off[id], want, "instant 32 group member")
	}
	toWant(t, off[3], before[3], "instant 32 outsider")

	laNode(w, ScriptInstant{Op: ScriptInstantGroupOnMap, Group: 7, HasGroup: true})
	after := toSnapshot(w)
	for _, id := range []EntityID{1, 2} {
		e := after[id]
		if e.OffMap {
			t.Errorf("instant 33 left group member %d off the map", id)
		}
		if e.X < before[id].X-3 || e.X > before[id].X+3 || e.Y < before[id].Y-3 || e.Y > before[id].Y+3 {
			t.Errorf("instant 33 member %d placed at (%d,%d), outside its retained cell (%d,%d)",
				id, e.X, e.Y, before[id].X, before[id].Y)
		}
		want := before[id]
		want.OffMap, want.X, want.Y = false, e.X, e.Y
		// Each successful member placement re-enters it in the runtime-id
		// list and allocates its runtime id.
		e.SourceBinding.RuntimeID, want.SourceBinding.RuntimeID = 0, 0
		toWant(t, e, want, "instant 33 member except its placement")
	}
	toWant(t, after[3], before[3], "instant 33 outsider")

	// A failed member placement leaves that member exact and does not stop
	// another member's own return.
	ents := []Entity{toUnit(1, 3, 3, 7), toUnit(2, 20, 20, 7), toUnit(3, 30, 30, 9)}
	id := EntityID(10)
	for x := int32(2); x <= 5; x++ {
		for y := int32(2); y <= 5; y++ {
			ents = append(ents, toUnit(id, x, y, 9))
			id++
		}
	}
	failed := toWorld(t, ents...)
	laNode(failed, ScriptInstant{Op: ScriptInstantGroupOffMap, Group: 7, HasGroup: true})
	failBefore := toSnapshot(failed)
	laNode(failed, ScriptInstant{Op: ScriptInstantGroupOnMap, Group: 7, HasGroup: true})
	failAfter := toSnapshot(failed)
	toWant(t, failAfter[1], failBefore[1], "blocked instant 33 first member")
	if !failAfter[1].OffMap {
		t.Error("blocked instant 33 put the first member back on the map")
	}
	got := failAfter[2]
	if got.OffMap {
		t.Error("instant 33 stopped returning the second member after the first failed")
	}
	want := failBefore[2]
	want.OffMap, want.X, want.Y = false, got.X, got.Y
	// The second member's successful placement re-enters it in the runtime-id
	// list and allocates its runtime id; the first member's failed placement
	// above was compared without that normalisation.
	got.SourceBinding.RuntimeID, want.SourceBinding.RuntimeID = 0, 0
	toWant(t, got, want, "instant 33 second member except its placement")
	toWant(t, failAfter[3], failBefore[3], "blocked instant 33 outsider")
}

func toEffectTime(t *testing.T) {
	w := toWorld(t, toUnit(1, 5, 5, 4))
	// Two legacy anchor records match the same cell and spell exactly. One
	// after-record cannot satisfy both: every matching record changes.
	before := []cellEffect{
		{Key: cellKey(5, 5), Spell: 3, Remaining: 11, Power: 17, Mode: 0, Caster: 1, HasCaster: true},
		{Key: cellKey(5, 5), Spell: 3, Remaining: 22, Power: 18, Mode: 0, Caster: 1, HasCaster: true},
		{Key: cellKey(5, 5), Spell: 19, Remaining: 33, Power: 19, Mode: 0, Caster: 1, HasCaster: true},
		{Key: cellKey(6, 5), Spell: 3, Remaining: 44, Power: 20, Mode: 0, Caster: 1, HasCaster: true},
	}
	w.effects = append([]cellEffect(nil), before...)
	want := append([]cellEffect(nil), before...)
	want[0].Remaining, want[1].Remaining = 500, 500
	laNode(w, ScriptInstant{Op: ScriptInstantCellEffectAge, Args: [scriptParams]int32{5, 5, 3, 500}})
	if !reflect.DeepEqual(w.effects, want) {
		t.Errorf("instant 29 effects = %+v, want %+v", w.effects, want)
	}

	// Two canonical attached records on one target whose id bytes equal 20:
	// both receive the word duration; the other target and spell do not move.
	attached := []ActiveEffect{
		{Target: 1, Caster: 2, HasCaster: true, Spell: 20, Kind: EffectBless, Mode: EffectDuration, Magnitude: 9, Remaining: 111},
		{Target: 1, Caster: 2, HasCaster: true, Spell: 276, Kind: EffectBless, Mode: EffectDuration, Magnitude: 9, Remaining: 222},
		{Target: 1, Caster: 2, HasCaster: true, Spell: 21, Kind: EffectBless, Mode: EffectDuration, Magnitude: 9, Remaining: 333},
		{Target: 2, Caster: 2, HasCaster: true, Spell: 20, Kind: EffectBless, Mode: EffectDuration, Magnitude: 9, Remaining: 444},
	}
	w.attached = append([]ActiveEffect(nil), attached...)
	wantAttached := append([]ActiveEffect(nil), attached...)
	wantAttached[0].Remaining, wantAttached[1].Remaining = 600, 600
	laNode(w, ScriptInstant{Op: ScriptInstantUnitEffectAge, Unit: 1, HasUnit: true, Args: [scriptParams]int32{20, 600}})
	if !reflect.DeepEqual(w.attached, wantAttached) {
		t.Errorf("instant 30 attached effects = %+v, want %+v", w.attached, wantAttached)
	}
}

func toGroupWorld(t *testing.T, ents ...Entity) *World {
	t.Helper()
	return engWorld(t, engRel(t), ents...)
}

func toSeedGroupState(w *World, ids ...EntityID) {
	for _, id := range ids {
		i := indexOfEntity(w.entities, id)
		e := &w.entities[i]
		e.ActorState = actorStateFollow
		e.EscortTarget, e.HasEscortTarget = 4, true
		e.EscortRange = 6
		e.EscortOrder = 1
		e.EscortTurnPending = true
		e.TargetX, e.TargetY, e.HasTarget = 40, 41, true
		e.PostX, e.PostY = 7, 8
		o := w.ensureSavedOrder(i)
		o.State = uint32(actorStateGuard)
		o.Raw[8] = 7
		o.Raw[0x70] = 6
		o.Patrol = []uint16{1, 2}
	}
	if g := w.savedGroupFor(1); g != nil {
		g.AI[0x20] = orderGuard
	}
}

func toCheckSavedGroup(t *testing.T, w *World, ids []EntityID, attack bool) {
	t.Helper()
	for _, id := range ids {
		e := laEnt(t, w, id)
		o := w.savedOrder(id)
		if o == nil {
			t.Fatalf("member %d has no saved order", id)
		}
		if o.State != uint32(e.ActorState) {
			t.Errorf("member %d saved state %d, entity state %d", id, o.State, e.ActorState)
		}
		if o.Raw[8] != 0 {
			t.Errorf("member %d saved pending order = %d, want reset to 0", id, o.Raw[8])
		}
		if o.Raw[0x70] != e.EscortRange {
			t.Errorf("member %d saved escort range %d, entity %d", id, o.Raw[0x70], e.EscortRange)
		}
		if got := binary.LittleEndian.Uint16(o.Raw[:]); got != uint16(e.PostX)|uint16(e.PostY)<<8 {
			t.Errorf("member %d saved post = (%d,%d), entity (%d,%d)", id, byte(got), byte(got>>8), e.PostX, e.PostY)
		}
		if len(o.Patrol) != 0 {
			t.Errorf("member %d saved patrol list survived: %v", id, o.Patrol)
		}
		if attack && e.HasAttackTarget && o.Raw[0x14] != uint8(e.Reach) {
			t.Errorf("member %d saved attack reach %d, entity reach %d", id, o.Raw[0x14], e.Reach)
		}
	}
	if order, _, ok := regState(w, 2, 7); !ok || order != orderNone {
		t.Errorf("group order = %d/%v, want reset to %d", order, ok, orderNone)
	}
}

func toGroupAttack(t *testing.T) {
	w := toGroupWorld(t, laFighter(1, 2, 7, 5, 5), laFighter(2, 2, 7, 6, 5), laFighter(3, 2, 7, 7, 5), laFighter(4, 3, 8, 10, 10))
	toSeedGroupState(w, 1, 2, 3)
	outsider := laEnt(t, w, 4)
	laNode(w, ScriptInstant{Op: ScriptInstantGroupOrder, Group: 7, HasGroup: true, Unit: 1, HasUnit: true, Args: [scriptParams]int32{subCommandAttack}})

	named := laEnt(t, w, 1)
	if named.ActorState != actorStateAcquire || named.PostX != named.X || named.PostY != named.Y ||
		named.HasAttackTarget || named.HasTarget || named.TargetX != 0 || named.TargetY != 0 ||
		named.HasEscortTarget || named.EscortTarget != 0 || named.EscortRange != 0 ||
		named.EscortOrder != escortOrderNone || named.EscortTurnPending {
		t.Errorf("group 10 named unit = %+v, want acquire anchored at its own cell and all orders reset", named)
	}
	for _, id := range []EntityID{2, 3} {
		e := laEnt(t, w, id)
		if e.ActorState != actorStateEngage || !e.HasAttackTarget || e.AttackTarget != 1 ||
			e.AttackTargetKind != AttackTargetUnit || e.AttackPhase != AttackReady || e.AttackCountdown != 0 ||
			e.AcquirePursuit || e.PursuitIdle || e.HasTarget || e.TargetX != 0 || e.TargetY != 0 ||
			e.HasEscortTarget || e.EscortTarget != 0 || e.EscortRange != 0 ||
			e.EscortOrder != escortOrderNone || e.EscortTurnPending {
			t.Errorf("group 10 member %d = %+v, want engagement on 1 and all resets", id, e)
		}
	}
	toWant(t, laEnt(t, w, 4), outsider, "group 10 outsider")
	toCheckSavedGroup(t, w, []EntityID{1, 2, 3}, true)

	// A vetoed member takes the same acquire anchor as the named unit.
	v := toGroupWorld(t, laFlier(1, 2, 7, 5, 5), laFighter(2, 2, 7, 6, 5), laFighter(3, 2, 7, 7, 5))
	toSeedGroupState(v, 1, 2, 3)
	if !v.targetVetoed(1, 0) {
		t.Fatal("fixture: the ground member is not vetoed against its flier")
	}
	laNode(v, ScriptInstant{Op: ScriptInstantGroupOrder, Group: 7, HasGroup: true, Unit: 1, HasUnit: true, Args: [scriptParams]int32{subCommandAttack}})
	veto := laEnt(t, v, 2)
	if veto.ActorState != actorStateAcquire || veto.PostX != veto.X || veto.PostY != veto.Y ||
		veto.HasAttackTarget || veto.HasEscortTarget || veto.EscortTarget != 0 || veto.EscortRange != 0 ||
		veto.EscortOrder != escortOrderNone || veto.EscortTurnPending {
		t.Errorf("group 10 vetoed member = %+v, want its acquire anchor at its own cell and all resets", veto)
	}
	if got := laEnt(t, v, 1); got.ActorState != actorStateAcquire || got.PostX != got.X || got.PostY != got.Y {
		t.Errorf("group 10 veto fixture named unit = %+v, want acquire anchored at its own cell", got)
	}
}

func toGroupEscort(t *testing.T) {
	for _, tc := range []struct {
		name  string
		sub   int32
		state uint8
	}{
		{"11 defend", subCommandDefend, actorStateDefend},
		{"15 follow", subCommandFollow, actorStateFollow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := toGroupWorld(t, laFighter(1, 2, 7, 5, 5), laFighter(2, 2, 7, 6, 5), laFighter(3, 2, 7, 7, 5), laFighter(4, 3, 8, 10, 10))
			toSeedGroupState(w, 1, 2, 3)
			outsider := laEnt(t, w, 4)
			laNode(w, ScriptInstant{Op: ScriptInstantGroupOrder, Group: 7, HasGroup: true, Unit: 1, HasUnit: true, Args: [scriptParams]int32{tc.sub, 4}})

			named := laEnt(t, w, 1)
			if named.ActorState != actorStateAcquire || named.PostX != named.X || named.PostY != named.Y ||
				named.HasEscortTarget || named.EscortTarget != 0 || named.EscortRange != 0 ||
				named.EscortOrder != escortOrderNone || named.EscortTurnPending ||
				named.HasTarget || named.TargetX != 0 || named.TargetY != 0 || named.HasAttackTarget {
				t.Errorf("group %d named unit = %+v, want acquire anchor and no escort/target", tc.sub, named)
			}
			for _, id := range []EntityID{2, 3} {
				e := laEnt(t, w, id)
				if e.ActorState != tc.state || !e.HasEscortTarget || e.EscortTarget != 1 || e.EscortRange != 4 ||
					e.EscortOrder != escortOrderNone || e.EscortTurnPending || e.HasTarget || e.TargetX != 0 || e.TargetY != 0 {
					t.Errorf("group %d member %d = %+v, want state %#x escorting 1 at 4 and all other orders reset",
						tc.sub, id, e, tc.state)
				}
			}
			toWant(t, laEnt(t, w, 4), outsider, "group escort outsider")
			toCheckSavedGroup(t, w, []EntityID{1, 2, 3}, false)
		})
	}
}
