package game

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// withoutEngineLeaf is the file without the engine's own document: its
// records and the leaves beside them.
func withoutEngineLeaf(t *testing.T, raw []byte) []byte {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	n := len(doc.State.ValueRecords)
	doc.State.ValueRecords = slices.DeleteFunc(slices.Clone(doc.State.ValueRecords), func(r sav.CityStateRecordData) bool {
		return r.Path == sav.NativeFormPath
	})
	if len(doc.State.ValueRecords) != n-1 {
		t.Fatal("the mission file holds no engine document leaf")
	}
	bare, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	return bare
}

// beforeKeptRows is raw, a mission file, as a build that lost what Kept states
// wrote it: without that row and the owners of the projectiles, beside the copy.
func beforeKeptRows(t *testing.T, raw []byte) []byte {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _, err := sav.NativeActions(doc.State)
	if err != nil {
		t.Fatal(err)
	}
	a, err := readMissionRows(leaf)
	if err != nil || a.Mission.Kept == nil {
		t.Fatalf("the mission file has no row Kept: %v", err)
	}
	a.Mission.Owners, a.Mission.Kept = nil, nil
	if err := writeTownRows(&doc, a); err != nil {
		t.Fatal(err)
	}
	older, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	return older
}

// withDamagedCopy is raw with an engine document that does not open.
func withDamagedCopy(raw []byte) []byte {
	raw = bytes.Clone(raw)
	raw[bytes.LastIndex(raw, []byte(sav.FirstGame.Magic))] ^= 0xff
	return raw
}

// asOlderBuild is doc without its session leaf, as an older build wrote a
// mission: LOAD reads the engine's own document in it.
func asOlderBuild(doc sav.DocumentData) sav.DocumentData {
	doc.State.ValueRecords = slices.DeleteFunc(slices.Clone(doc.State.ValueRecords), func(r sav.CityStateRecordData) bool {
		return r.Path == sav.NativeSessionPath
	})
	return doc
}

// withCopyActions is raw with one byte of the actions leaf inside its engine
// document spoiled: the one at place at of the name of its WriterCarriers.
func withCopyActions(t *testing.T, raw []byte, at int) []byte {
	t.Helper()
	raw = bytes.Clone(raw)
	engine := raw[bytes.LastIndex(raw, []byte(sav.FirstGame.Magic)):]
	k := bytes.Index(engine, []byte(`"WriterCarriers":`))
	if k < 0 {
		t.Fatal("the engine document holds no actions leaf in the clear")
	}
	engine[k+at] ^= 0x01
	return raw
}

// withCopyBlocks is raw with the first two block records of its engine document
// in each other's place. The document decodes and its actions leaf reads, but
// its records do not make a whole document.
func withCopyBlocks(t *testing.T, raw []byte) []byte {
	t.Helper()
	engine, err := sav.EngineDocument(raw)
	if err != nil {
		t.Fatal(err)
	}
	f, err := sav.Open(engine)
	if err != nil || f.World == nil || len(f.World.Blocks) < 2 {
		t.Fatalf("the engine document has no two block records: %v", err)
	}
	at := f.Body[f.World.BlocksDataOff:][:8]
	copy(at, slices.Concat(at[4:], at[:4]))
	engine = f.Marshal()
	copied, err := sav.DecodeDocumentData(engine)
	if err != nil {
		t.Fatalf("control: the engine document does not decode: %v", err)
	}
	if _, err := readCurrentActions(&copied); err != nil {
		t.Fatalf("control: its actions leaf does not read: %v", err)
	}
	if _, _, err := sav.ReindexDocumentData(copied); err == nil {
		t.Fatal("control: its records make a whole document")
	}
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	k := slices.IndexFunc(doc.State.ValueRecords, func(r sav.CityStateRecordData) bool { return r.Path == sav.NativeFormPath })
	if k < 0 {
		t.Fatal("the mission file holds no engine document leaf")
	}
	leaf := make([]byte, (len(engine)+11)&^3)
	binary.LittleEndian.PutUint32(leaf, 1)
	binary.LittleEndian.PutUint32(leaf[4:], uint32(len(engine)))
	copy(leaf[8:], engine)
	doc.State.ValueRecords[k].Value.Bytes = leaf
	if raw, err = sav.EncodeDocumentData(doc); err != nil {
		t.Fatal(err)
	}
	return raw
}

func savedMission(t *testing.T, f *FrontEnd) []byte {
	t.Helper()
	s, label, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(s, label)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// missionFighter is one living unit of a mission by the names a player and
// the map give him, for LOAD numbers its actors anew.
type missionFighter struct {
	member string
	unit   uint16
}

func missionFighters(f *FrontEnd) map[missionFighter]sim.Entity {
	out := map[missionFighter]sim.Entity{}
	for _, e := range f.live.world.Entities() {
		if !e.Alive() {
			continue
		}
		who := missionFighter{unit: e.MapUnitID}
		if at := slices.Index(f.live.mission.ids, e.ID); at >= 0 {
			who = missionFighter{member: f.LiveParty()[at].Name}
		}
		out[who] = e
	}
	return out
}

// checkMissionFighters: every unit of want lives in f with the kind and the
// values he had there.
func checkMissionFighters(t *testing.T, name string, f *FrontEnd, want map[missionFighter]sim.Entity) {
	t.Helper()
	got := missionFighters(f)
	if len(got) != len(want) {
		t.Fatalf("%s: %d living units, want %d", name, len(got), len(want))
	}
	for who, w := range want {
		g, ok := got[who]
		if !ok {
			t.Fatalf("%s: %+v is not there", name, who)
		}
		if g.SourceBinding.Class != w.SourceBinding.Class || g.ActorLoad.Source.Class != w.ActorLoad.Source.Class ||
			g.ActorLoad.Present != w.ActorLoad.Present || g.CurrentProfileBasis != w.CurrentProfileBasis {
			t.Errorf("%s: %+v has the kind %d/%d/%d, want %d/%d/%d", name, who, g.SourceBinding.Class, g.ActorLoad.Source.Class,
				g.CurrentProfileBasis, w.SourceBinding.Class, w.ActorLoad.Source.Class, w.CurrentProfileBasis)
		}
		if g.TypeID != w.TypeID || g.HeldOrder != w.HeldOrder {
			t.Errorf("%s: %+v type %d, held order %+v, want %d and %+v", name, who, g.TypeID, g.HeldOrder, w.TypeID, w.HeldOrder)
		}
		if g.HP != w.HP || g.MaxHP != w.MaxHP || g.Mana != w.Mana || g.MaxMana != w.MaxMana || g.Speed != w.Speed || g.SpeedModifier != w.SpeedModifier {
			t.Errorf("%s: %+v health %d/%d mana %d/%d speed %d+%d, want %d/%d %d/%d %d+%d", name, who, g.HP, g.MaxHP, g.Mana, g.MaxMana,
				g.Speed, g.SpeedModifier, w.HP, w.MaxHP, w.Mana, w.MaxMana, w.Speed, w.SpeedModifier)
		}
		if g.Skill != w.Skill || g.SkillXP != w.SkillXP || g.NativeTraining != w.NativeTraining || g.NativeClass != w.NativeClass {
			t.Errorf("%s: %+v skills %v experience %v training %+v class %+v, want %v %v %+v %+v", name, who, g.Skill, g.SkillXP,
				g.NativeTraining, g.NativeClass, w.Skill, w.SkillXP, w.NativeTraining, w.NativeClass)
		}
		if g.NativeBasis != w.NativeBasis || g.PotionHeadroom != w.PotionHeadroom || g.KindWord != w.KindWord || g.Book.State != w.Book.State {
			t.Errorf("%s: %+v basis %+v room %v kind word %d book %d, want %+v %v %d %d", name, who, g.NativeBasis, g.PotionHeadroom,
				g.KindWord, g.Book.State, w.NativeBasis, w.PotionHeadroom, w.KindWord, w.Book.State)
		}
	}
}

// knightOf is one living unit of the knights' player.
func knightOf(t *testing.T, f *FrontEnd) sim.EntityID {
	t.Helper()
	for _, e := range f.live.world.Entities() {
		if e.Owner == 2 && e.Alive() {
			return e.ID
		}
	}
	t.Fatal("no knight lives")
	return 0
}

// checkMissionClocks: the random stream, the free runtime ids and each unit's
// action clock in f are those of w, the World and the units saved.
func checkMissionClocks(t *testing.T, f *FrontEnd, w *sim.World, want map[missionFighter]sim.Entity) {
	t.Helper()
	g := f.live.world
	if g.RandomMode() != w.RandomMode() || g.RandomState() != w.RandomState() {
		t.Errorf("random stream %v %x, want %v %x", g.RandomMode(), g.RandomState(), w.RandomMode(), w.RandomState())
	}
	if !slices.Equal(g.RuntimeOrphans(), w.RuntimeOrphans()) || len(w.RuntimeOrphans()) == 0 {
		t.Errorf("runtime ids no object carries %v, want %v and one at least", g.RuntimeOrphans(), w.RuntimeOrphans())
	}
	unbegun := 0
	for who, e := range missionFighters(f) {
		if e.ActionClock != want[who].ActionClock {
			t.Errorf("%+v has the action clock %+v, want %+v", who, e.ActionClock, want[who].ActionClock)
		}
		if !e.ActionClock.Known {
			unbegun++
		}
	}
	if unbegun == 0 {
		t.Error("no action clock is still to begin")
	}
}

// playMissionMotions puts the hero in the middle of a step of a walk, his
// companion in the middle of a turn and a knight in the middle of a blow.
func playMissionMotions(t *testing.T, f *FrontEnd) {
	t.Helper()
	w, ids := f.live.world, f.live.mission.ids
	hero, _ := w.Entity(ids[0])
	f.live.pending = append(f.live.pending, sim.MoveTo(hero.ID, sim.CellPoint{X: hero.X, Y: hero.Y + 12}))
	steps := func() bool { e, _ := w.Entity(hero.ID); return e.HasTarget && e.Transit > 1 }
	if tickUntil(f.live, 160, steps); !steps() {
		t.Fatal("the hero is in no step")
	}
	var victim sim.EntityID
	striker := knightOf(t, f)
	for _, e := range w.Entities() {
		if e.Owner == 2 && e.Alive() && e.ID != striker {
			victim = e.ID
		}
	}
	if err := w.ImportOriginalActorActions([]sim.OriginalActorAction{{Entity: striker, Target: victim, HasTarget: true,
		Phase: sim.AttackCharging, Countdown: 1, Struck: victim, HasStruck: true}}); err != nil {
		t.Fatal(err)
	}
	e, _ := w.Entity(ids[1])
	to := e.Facing + 96
	turn := sim.ActorContinuation{Entity: e.ID, Facing: e.Facing, DesiredFacing: to, TurnRemaining: 3, TurnTotal: 5,
		TurnState: &sim.TurnState{Present: true, Active: true, Counter: 2, Drawn: e.Facing & 0xf0, DrawTarget: to >> 4, DrawRemaining: 3},
		PostX:     e.PostX, PostY: e.PostY, CommandGroup: e.CommandGroup, ActorState: e.ActorState}
	if err := w.RestoreMissionContinuation(sim.MissionContinuation{Motions: []sim.MissionMotion{{Actor: turn}}}); err != nil {
		t.Fatal(err)
	}
}

// checkMissionMotions: every unit of got turns, steps, walks and strikes as he
// does in want.
func checkMissionMotions(t *testing.T, got, want *FrontEnd) {
	t.Helper()
	fighters := missionFighters(got)
	for who, w := range missionFighters(want) {
		g, ok := fighters[who]
		if !ok {
			t.Fatalf("%+v is not there", who)
		}
		if g.Facing != w.Facing || g.DesiredFacing != w.DesiredFacing || g.TurnRemaining != w.TurnRemaining || g.TurnTotal != w.TurnTotal || g.TurnState != w.TurnState {
			t.Errorf("%+v faces %d and turns to %d, %d of %d left, %+v, want %d to %d, %d of %d, %+v", who, g.Facing, g.DesiredFacing, g.TurnRemaining,
				g.TurnTotal, g.TurnState, w.Facing, w.DesiredFacing, w.TurnRemaining, w.TurnTotal, w.TurnState)
		}
		if g.Transit != w.Transit || w.Transit != 0 && (g.TransitTotal != w.TransitTotal || g.Stride != w.Stride) {
			t.Errorf("%+v is in the step %+v, %d of %d left, want %+v, %d of %d", who, g.Stride, g.Transit, g.TransitTotal, w.Stride, w.Transit, w.TransitTotal)
		}
		if g.HasTarget != w.HasTarget || g.TargetX != w.TargetX || g.TargetY != w.TargetY || g.Walk != w.Walk || g.Stall != w.Stall ||
			g.GroupSpeed != w.GroupSpeed || !slices.Equal(got.live.world.Route(g.ID), want.live.world.Route(w.ID)) {
			t.Errorf("%+v walks %v to %d/%d %+v stalled %d at the group speed %d, want %v to %d/%d %+v %d %d", who, g.HasTarget, g.TargetX, g.TargetY, g.Walk,
				g.Stall, g.GroupSpeed, w.HasTarget, w.TargetX, w.TargetY, w.Walk, w.Stall, w.GroupSpeed)
		}
		if g.PostX != w.PostX || g.PostY != w.PostY || g.CommandGroup != w.CommandGroup {
			t.Errorf("%+v has the post %d/%d in the command Group %d, want %d/%d in %d", who, g.PostX, g.PostY, g.CommandGroup, w.PostX, w.PostY, w.CommandGroup)
		}
		if g.HasAttackTarget != w.HasAttackTarget || g.AttackPhase != w.AttackPhase || g.AttackCountdown != w.AttackCountdown {
			t.Errorf("%+v strikes %v in phase %d with %d left, want %v %d %d", who, g.HasAttackTarget, g.AttackPhase, g.AttackCountdown,
				w.HasAttackTarget, w.AttackPhase, w.AttackCountdown)
		}
	}
}

// playMissionOrders puts the two members of f under each kind of order in turn
// and asks after each that a LOAD without the copy goes on with it.
func playMissionOrders(t *testing.T, f *FrontEnd, load func(raw []byte) *FrontEnd) {
	t.Helper()
	w, ids := f.live.world, f.live.mission.ids
	hero, companion := ids[0], ids[1]
	at, _ := w.Entity(companion)
	states := map[uint8]bool{}
	for _, orders := range [][]sim.Command{
		{sim.GroupPatrolTo(companion, sim.CellPoint{X: at.X + 6, Y: at.Y}, 1), sim.GroupDefend(hero, companion, 2)},
		{sim.Attack(hero, knightOf(t, f)), sim.GroupRetreat(companion, sim.SelfSlot, 3)},
		{sim.GroupStance(hero, sim.OrderStandGround, 4), sim.GroupStance(companion, sim.OrderGuard, 5)},
	} {
		f.live.pending = append(f.live.pending, orders...)
		for range 3 {
			f.live.tick()
		}
		for _, id := range ids {
			e, _ := w.Entity(id)
			states[e.ActorState] = true
		}
		checkMissionActions(t, load(withoutEngineLeaf(t, savedMission(t, f))), f)
	}
	if len(states) < 3 {
		t.Errorf("the members stood under the orders %v alone", states)
	}
}

// checkMissionActions: every unit of got has the order, the attack and the cast
// he has in want, and the orders stand in the same sequence.
func checkMissionActions(t *testing.T, got, want *FrontEnd) {
	t.Helper()
	names := func(f *FrontEnd) func(id sim.EntityID, named bool) missionFighter {
		who := map[sim.EntityID]missionFighter{}
		for name, e := range missionFighters(f) {
			who[e.ID] = name
		}
		return func(id sim.EntityID, named bool) (name missionFighter) {
			if named {
				name = who[id]
			}
			return name
		}
	}
	gn, wn := names(got), names(want)
	fighters := missionFighters(got)
	for who, w := range missionFighters(want) {
		g, ok := fighters[who]
		if !ok {
			t.Fatalf("%+v is not there", who)
		}
		if g.ActorState != w.ActorState || g.PendingOrder.Kind != w.PendingOrder.Kind || g.PendingOrder.Stored != w.PendingOrder.Stored || g.Retreat != w.Retreat {
			t.Errorf("%+v stands under %d with %+v pending and the retreat %+v, want %d, %+v and %+v", who, g.ActorState, g.PendingOrder, g.Retreat,
				w.ActorState, w.PendingOrder, w.Retreat)
		}
		if g.HasAttackTarget != w.HasAttackTarget || gn(g.AttackTarget, g.HasAttackTarget) != wn(w.AttackTarget, w.HasAttackTarget) || g.AttackPhase != w.AttackPhase ||
			g.AttackCountdown != w.AttackCountdown || g.AcquirePursuit != w.AcquirePursuit || g.PursuitIdle != w.PursuitIdle || g.CastWait != w.CastWait {
			t.Errorf("%+v attacks %v %+v in phase %d with %d left, own choice %v, idle %v, recovery %d, want %v %+v %d %d %v %v %d", who,
				g.HasAttackTarget, gn(g.AttackTarget, g.HasAttackTarget), g.AttackPhase, g.AttackCountdown, g.AcquirePursuit, g.PursuitIdle, g.CastWait,
				w.HasAttackTarget, wn(w.AttackTarget, w.HasAttackTarget), w.AttackPhase, w.AttackCountdown, w.AcquirePursuit, w.PursuitIdle, w.CastWait)
		}
		if g.HasPendingAttackTarget != w.HasPendingAttackTarget || gn(g.PendingAttackTarget, g.HasPendingAttackTarget) != wn(w.PendingAttackTarget, w.HasPendingAttackTarget) || g.PendingAttackRow != w.PendingAttackRow {
			t.Errorf("%+v is to attack %v %+v as %d, want %v %+v %d", who, g.HasPendingAttackTarget, gn(g.PendingAttackTarget, g.HasPendingAttackTarget), g.PendingAttackRow,
				w.HasPendingAttackTarget, wn(w.PendingAttackTarget, w.HasPendingAttackTarget), w.PendingAttackRow)
		}
		if g.HasEscortTarget != w.HasEscortTarget || gn(g.EscortTarget, g.HasEscortTarget) != wn(w.EscortTarget, w.HasEscortTarget) || g.EscortRange != w.EscortRange || g.EscortOrder != w.EscortOrder {
			t.Errorf("%+v guards %v %+v at %d by %d, want %v %+v %d %d", who, g.HasEscortTarget, gn(g.EscortTarget, g.HasEscortTarget), g.EscortRange, g.EscortOrder,
				w.HasEscortTarget, wn(w.EscortTarget, w.HasEscortTarget), w.EscortRange, w.EscortOrder)
		}
		if g.PatrolHeadX != w.PatrolHeadX || g.PatrolHeadY != w.PatrolHeadY || g.PatrolTailX != w.PatrolTailX || g.PatrolTailY != w.PatrolTailY || g.PatrolLeg != w.PatrolLeg {
			t.Errorf("%+v patrols %d/%d to %d/%d on leg %d, want %d/%d to %d/%d on %d", who, g.PatrolHeadX, g.PatrolHeadY, g.PatrolTailX, g.PatrolTailY, g.PatrolLeg,
				w.PatrolHeadX, w.PatrolHeadY, w.PatrolTailX, w.PatrolTailY, w.PatrolLeg)
		}
	}
	_, a, _ := got.live.world.SavedGroups()
	_, b, _ := want.live.world.SavedGroups()
	if len(a) != len(b) {
		t.Fatalf("%d orders, want %d", len(a), len(b))
	}
	for i, w := range b {
		g := a[i]
		if gn(g.Entity, true) != wn(w.Entity, true) || g.State != w.State || g.Authored != w.Authored || !slices.Equal(g.Patrol, w.Patrol) || g.EscortBound != w.EscortBound {
			t.Errorf("order %d is %d of %+v, authored %v, ring %v, bound %v, want %d of %+v, %v, %v, %v", i, g.State, gn(g.Entity, true), g.Authored, g.Patrol,
				g.EscortBound, w.State, wn(w.Entity, true), w.Authored, w.Patrol, w.EscortBound)
		}
		if runs := sim.ProjectedOrderBytes(g.Raw[:], w.Raw[:], func(int) bool { return false }); len(runs) != 0 {
			t.Errorf("order %d of %+v holds other bytes: %+v", i, wn(w.Entity, true), runs)
		}
		if gn(g.Strike.Attacker, g.Strike.Attacker != 0) != wn(w.Strike.Attacker, w.Strike.Attacker != 0) || g.Strike.Held != w.Strike.Held || g.Strike.Clock != w.Strike.Clock || g.Strike.Stamp != w.Strike.Stamp {
			t.Errorf("order %d of %+v has the blow %+v, want %+v", i, wn(w.Entity, true), g.Strike, w.Strike)
		}
	}
	gb, wb := got.live.world.Actions().Books, want.live.world.Actions().Books
	if len(gb) != len(wb) {
		t.Fatalf("%d casts, want %d", len(gb), len(wb))
	}
	casts := map[missionFighter]sim.BookContinuation{}
	for _, c := range gb {
		casts[gn(c.Caster, true)] = c
	}
	for _, w := range wb {
		who := wn(w.Caster, true)
		g := casts[who]
		if gn(g.Target, !g.AtCell) != wn(w.Target, !w.AtCell) || g.Spell != w.Spell || g.X != w.X || g.Y != w.Y || g.Phase != w.Phase || g.Remaining != w.Remaining ||
			g.Progress != w.Progress || g.Paid != w.Paid || g.Retained != w.Retained || g.Complete != w.Complete {
			t.Errorf("the cast of %+v is %+v, want %+v", who, g, w)
		}
	}
}

// playMissionGroups gives the World of f what no record of a mission file
// holds: a Group of a player's order, a script mark on the knights' Group, the
// units in the reverse order, numbers taken by units that are gone, a knight
// whose action clock has not begun and a runtime id no object carries.
func playMissionGroups(t *testing.T, f *FrontEnd) {
	t.Helper()
	w := f.live.world
	hero, _ := w.Entity(f.live.mission.ids[0])
	sim.Step(w, []sim.Command{sim.MoveTo(hero.ID, sim.CellPoint{X: hero.X, Y: hero.Y})})
	groups, _, _ := w.SavedGroups()
	if !slices.ContainsFunc(groups, func(g sim.SavedGroup) bool { return g.Authored }) || !w.GroupsConstructed() {
		t.Fatal("the hero's order made no Group beside those of the mission's start")
	}
	if slices.ContainsFunc(groups, func(g sim.SavedGroup) bool { return g.Owner.Owner == 2 && g.RecordNamed() }) {
		t.Fatal("the record of the knights' Group holds the script mark")
	}
	order := w.ActorTraversal()
	slices.Reverse(order)
	w.RestoreRuntimeIDs([]sim.RuntimeIDLoad{{Saved: 900}})
	// A relation of no player and a step of no unit are left out alone.
	left := 0
	err := w.RestoreMissionContinuation(sim.MissionContinuation{Traversal: order, EntityIDFloor: 40, Unclocked: []sim.EntityID{knightOf(t, f)},
		Activity:  []sim.CurrentROM2GroupActivity{{Owner: 2, Group: 5, Forced: true}},
		Relations: []sim.RelationCell{{From: 9999, To: 9999, Value: 1}},
		Motions:   []sim.MissionMotion{{Actor: sim.ActorContinuation{Entity: 9999}}},
		LeftOut:   func(error) { left++ }})
	if err != nil || left != 2 {
		t.Fatalf("%d rows left out, want 2, %v", left, err)
	}
}

// checkMissionGroups: the World of got has the Groups, the order of action,
// the relations and the lowest free number of want's.
func checkMissionGroups(t *testing.T, got, want *FrontEnd) {
	t.Helper()
	g, w := got.live.world, want.live.world
	names := func(f *FrontEnd, ids []sim.EntityID) (out []missionFighter) {
		who := map[sim.EntityID]missionFighter{}
		for name, e := range missionFighters(f) {
			who[e.ID] = name
		}
		for _, id := range ids {
			out = append(out, who[id])
		}
		return out
	}
	if a, b := names(got, g.ActorTraversal()), names(want, w.ActorTraversal()); !slices.Equal(a, b) {
		t.Errorf("the units act in the order %+v, want %+v", a, b)
	}
	if !slices.Equal(g.Relations().Cells(), w.Relations().Cells()) {
		t.Error("the relations of the players differ")
	}
	if a, b := g.NativeForm(), w.NativeForm(); (a == nil) != (b == nil) || a != nil && !reflect.DeepEqual(*a, *b) {
		t.Errorf("the World stands in the form %+v, want %+v", a, b)
	}
	a, b := g.CurrentPolicy(), w.CurrentPolicy()
	if !slices.Equal(a.ROM2.Groups, b.ROM2.Groups) {
		t.Errorf("script marks %+v, want %+v", a.ROM2.Groups, b.ROM2.Groups)
	}
	if *a.EntityIDFloor != *b.EntityIDFloor {
		t.Errorf("lowest free number %d, want %d", *a.EntityIDFloor, *b.EntityIDFloor)
	}
	if g.GroupsConstructed() != w.GroupsConstructed() || g.GroupsNative() != w.GroupsNative() || g.GroupHighWater() != w.GroupHighWater() {
		t.Errorf("registry constructed %v native %v last number %d, want %v %v %d", g.GroupsConstructed(), g.GroupsNative(), g.GroupHighWater(),
			w.GroupsConstructed(), w.GroupsNative(), w.GroupHighWater())
	}
	gs, _, _ := g.SavedGroups()
	ws, _, _ := w.SavedGroups()
	if len(gs) != len(ws) {
		t.Fatalf("%d Groups, want %d", len(gs), len(ws))
	}
	members := func(f *FrontEnd, group sim.SavedGroup) []missionFighter {
		var ids []sim.EntityID
		for _, m := range group.Members {
			ids = append(ids, m.Entity)
		}
		return names(f, ids)
	}
	for i := range ws {
		a, b := gs[i], ws[i]
		if a.ID != b.ID || a.Selector != b.Selector || a.Authored != b.Authored || a.Owner != b.Owner || a.AI[0x20] != b.AI[0x20] ||
			!slices.Equal(members(got, a), members(want, b)) {
			t.Errorf("Group %d: number %d selector %d authored %v owner %+v programme %d members %+v, want %d %d %v %+v %d %+v", i, a.ID, a.Selector,
				a.Authored, a.Owner, a.AI[0x20], members(got, a), b.ID, b.Selector, b.Authored, b.Owner, b.AI[0x20], members(want, b))
		}
	}
}

// missionMarks is the members f shows as selected and as the numbered group n.
func missionMarks(f *FrontEnd, n int) (selected, grouped []string) {
	names := func(ids []uint32) (out []string) {
		for _, id := range ids {
			name := "no member"
			if at := slices.Index(f.live.mission.ids, sim.EntityID(id)); at >= 0 {
				name = f.LiveParty()[at].Name
			}
			out = append(out, name)
		}
		slices.Sort(out)
		return out
	}
	view := f.live.view.SaveApplication()
	return names(view.Selection), names(view.Groups[n])
}

// A mission of our own, saved and loaded without the engine's own document,
// goes on with units of our own, whose health the first derives do not touch,
// with the selection and the numbered groups the player left, and with the
// AI Groups, the order of action, the relations, the random stream and the
// clocks it was saved with; units saved in a step, a turn and a blow go on in
// them, and so does each kind of order. Its records alone bind every unit; a mission of units of both kinds keeps each unit's,
// and its starting hero is still the holder of quest documents. Rows that do
// not fit leave the records' units.
// checkMissionCampaign: got stands in the campaign of want and shows its view.
func checkMissionCampaign(t *testing.T, got, want *FrontEnd) {
	t.Helper()
	g, w := got.Town, want.Town
	if got.Offered != want.Offered || g.docMission != w.docMission || g.gold != w.gold || !reflect.DeepEqual(g.won, w.won) {
		t.Errorf("offered %d, documents of mission %d, purse %d, won %v, want %d %d %d %v", got.Offered, g.docMission, g.gold, g.won, want.Offered, w.docMission, w.gold, w.won)
	}
	if g.second.bank != w.second.bank || g.second.entryTown != w.second.entryTown {
		t.Errorf("bank cell 900 is %d and the town of entry %+v, want %d and %+v", g.second.bank[900], g.second.entryTown, w.second.bank[900], w.second.entryTown)
	}
	if a, b := missionBank(got), missionBank(want); a != b {
		t.Errorf("the mission's own bank has %v in cells 753 and 754, want %v", a[753:755], b[753:755])
	}
	if a, b := got.live.world.PlayerTally(sim.SelfSlot), want.live.world.PlayerTally(sim.SelfSlot); a != b {
		t.Errorf("the player's kills %+v, want %+v", a, b)
	}
	if a, b := got.live.view.SaveApplication(), want.live.view.SaveApplication(); a.ViewX != b.ViewX || a.ViewY != b.ViewY || a.Zoom != b.Zoom {
		t.Errorf("the view stands at %v,%v under zoom %v, want %v,%v and %v", a.ViewX, a.ViewY, a.Zoom, b.ViewX, b.ViewY, b.Zoom)
	}
}

func missionBank(f *FrontEnd) [1024]int32 {
	bank, _ := f.live.world.ROM2ScenarioState()
	return bank
}

// checkMissionForms loads whole, a mission file of units want, with a damaged
// copy, with an actions leaf that does not read and with misfit, rows of
// another file. The records alone bind every unit.
func checkMissionForms(t *testing.T, c secondMissionContent, whole []byte, misfit *currentMissionRows, want map[missionFighter]sim.Entity) {
	t.Helper()
	form := func(change func(doc *sav.DocumentData) error) []byte {
		doc, err := sav.DecodeDocumentData(whole)
		if err == nil {
			err = change(&doc)
		}
		if err != nil {
			t.Fatal(err)
		}
		raw, err := sav.EncodeDocumentData(doc)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	unread := form(func(doc *sav.DocumentData) error { return sav.SetNativeActions(&doc.State, []byte("x")) })
	strange := form(func(doc *sav.DocumentData) error {
		return writeTownRows(doc, &currentActionData{Version: 1, Mission: misfit})
	})
	damaged := withDamagedCopy(form(func(*sav.DocumentData) error { return nil }))
	for name, raw := range map[string][]byte{"a damaged copy": damaged, "a leaf that does not read": unread, "rows of another file": strange} {
		checkMissionFighters(t, name, secondMissionLoadBytesOf(t, c, raw), want)
	}
	for name, raw := range map[string][]byte{"a leaf that does not read": unread, "rows of another file": strange} {
		f := secondMissionFrontOf(t, c)
		f.App("second-mission")
		_, town, err := f.RestoreOriginal(withoutEngineLeaf(t, raw))
		if lost, err := lostPart(err); err != nil || town || lost != ui.LostMission {
			t.Errorf("%s and no copy: the LOAD tells that %q is lost, town %v, %v, want %q", name, lost, town, err, ui.LostMission)
		}
	}
}

// missionThings is where the things and the gold of f's mission are.
func missionThings(f *FrontEnd) string {
	w := f.live.world
	var b strings.Builder
	for _, e := range w.Entities() {
		stacks, _ := w.CarriedStacks(e.ID)
		worn, _ := w.EquippedItems(e.ID)
		fmt.Fprintf(&b, "%d:", e.ID)
		for _, s := range stacks {
			fmt.Fprintf(&b, " %#04x*%d%v", s.Code, s.Count, s.Effects)
		}
		for slot, it := range worn {
			if !it.Empty() {
				fmt.Fprintf(&b, " %d=%#04x", slot+1, it.Code)
			}
		}
		b.WriteByte('\n')
	}
	for _, s := range w.Sacks() {
		fmt.Fprintf(&b, "%d/%d: %d gold %#04x\n", s.X, s.Y, s.Gold, s.Items)
	}
	fmt.Fprintf(&b, "purse %d", w.Purse(sim.SelfSlot))
	return b.String()
}

// checkMissionThings gives the same orders on things to a played mission, whose
// things have numbers in savedObjects, and to the LOAD of its file by the
// records, whose things have none. After each order the two Worlds are equal,
// and nothing on the ground has a number.
func checkMissionThings(t *testing.T) {
	t.Helper()
	sword, mace, shield := sim.PlainItem(eqSwordCode), sim.PlainItem(eqMaceCode), sim.PlainItem(eqShieldCode)
	potion := sim.ItemInstance{Code: 0x0e01, Kind: 3, Price: 20, Effects: []sim.ItemEffect{{Kind: 6, Operand: 30}}}
	strong := sim.ItemInstance{Code: 0x0e01, Kind: 3, Price: 20, Effects: []sim.ItemEffect{{Kind: 6, Operand: 50}}}
	scroll := sim.ItemInstance{Code: 0x0e02, Kind: 4, Price: 40, Effects: []sim.ItemEffect{{Kind: sim.ItemEffectCast, Operand: 29 | 5<<16}}}
	content := secondGuardMission()
	content.with = func(f *FrontEnd) {
		defs := eqDefsTable(t)
		f.Table.Shapes, f.Table.Materials = actorItemModeScale("Common"), actorItemModeScale("Iron")
		f.Table.Weapons, f.Table.Shields, f.Table.Armors = defs.Weapons, defs.Shields, defs.Armors
		secondBagPotionTable(f)
	}
	f, app, screen, _ := secondBagFrontOf(t, nil, content)
	give := func(member int, items ...sim.ItemInstance) {
		m := mapload.CloneParty(f.Carried[member : member+1])[0]
		m.WornItems, m.Worn = [sim.EquipSlots]sim.ItemInstance{}, [sim.EquipSlots]uint16{}
		m.WornItems[0], m.Worn[0] = sword, sword.Code
		m, ok := memberWithPack(m, items, f.Table, true)
		if !ok {
			t.Fatalf("member %d takes no things", member)
		}
		f.Carried[member] = m
	}
	give(0, sword, mace, shield, potion, potion, potion, potion, potion, potion, strong, scroll, scroll)
	give(1, potion, potion, mace, scroll)
	secondBagEnter(t, f, app, screen)
	hero, companion := f.live.mission.ids[0], f.live.mission.ids[1]
	load := func(f *FrontEnd) *FrontEnd {
		return secondMissionLoadBytesOf(t, content, withoutEngineLeaf(t, savedMission(t, f)))
	}
	cold := load(f)
	assertMissionWorldEqual(t, f.live.world, cold.live.world, "things: the first LOAD")

	held := func(f *FrontEnd, id sim.EntityID, item sim.ItemInstance) (sim.ItemSlot, sim.ItemInstance) {
		t.Helper()
		stacks, _ := f.live.world.CarriedStacks(id)
		k := slices.IndexFunc(stacks, func(s sim.ItemStack) bool { return s.Code == item.Code && slices.Equal(s.Effects, item.Effects) })
		if k < 0 {
			t.Fatalf("unit %d has no %#04x %v in\n%s", id, item.Code, item.Effects, missionThings(f))
		}
		return sim.ItemSlot(k), stacks[k].Instance()
	}
	at := func(f *FrontEnd, id sim.EntityID) sim.CellPoint {
		e, _ := f.live.world.Entity(id)
		return sim.CellPoint{X: e.X, Y: e.Y}
	}
	// beside is a cell next to the hero where nobody stands.
	beside := func(f *FrontEnd) sim.CellPoint {
		t.Helper()
		c := at(f, hero)
		for _, d := range []sim.CellPoint{{X: 1}, {Y: 1}, {X: -1}, {Y: -1}, {X: 1, Y: 1}, {X: -1, Y: -1}} {
			to := sim.CellPoint{X: c.X + d.X, Y: c.Y + d.Y}
			if got, ok := f.live.world.DropLanding(hero, to.X, to.Y); ok && got == to {
				return to
			}
		}
		t.Fatal("no cell beside the hero takes a thing")
		return c
	}
	sackCell := func(f *FrontEnd) sim.CellPoint {
		t.Helper()
		sacks := f.live.world.Sacks()
		if len(sacks) == 0 {
			t.Fatal("no sack lies on the ground")
		}
		return sim.CellPoint{X: sacks[0].X, Y: sacks[0].Y}
	}
	drop := func(f *FrontEnd, id sim.EntityID, item sim.ItemInstance, whole bool, cell sim.CellPoint) sim.Command {
		slot, thing := held(f, id, item)
		if whole {
			return sim.DropCarriedStack(id, slot, cell).ForItem(thing)
		}
		return sim.DropCarried(id, slot, cell).ForItem(thing)
	}
	wear := func(f *FrontEnd, item sim.ItemInstance, slot sim.EquipSlot) sim.Command {
		place, thing := held(f, hero, item)
		return sim.Equip(hero, place, slot).ForItem(thing)
	}
	worn := func(f *FrontEnd, slot int) sim.ItemInstance {
		t.Helper()
		item := f.live.world.WornAt(hero, slot)
		if item.Empty() {
			t.Fatalf("the hero wears nothing at %d", slot)
		}
		return item
	}
	for _, item := range []sim.ItemInstance{sword, potion, scroll} {
		_, a := held(f, hero, item)
		_, b := held(cold, hero, item)
		if a.ObjectID == 0 || b.ObjectID != 0 {
			t.Fatalf("%#04x has the number %d in the played mission and %d after LOAD, want one and none", item.Code, a.ObjectID, b.ObjectID)
		}
	}

	type commands = []sim.Command
	steps := []struct {
		name  string
		ticks int
		give  func(f *FrontEnd) commands
		// still: the order leaves every thing where it was.
		still bool
	}{
		{"one thing and a part of a stack dropped", 2, func(f *FrontEnd) commands {
			return commands{drop(f, hero, potion, false, at(f, hero)), drop(f, hero, mace, false, at(f, hero))}
		}, false},
		{"a sack with things as in the pack", 3, func(*FrontEnd) commands { return commands{sim.PickUpUnderfoot(hero)} }, false},
		{"a whole stack dropped", 2, func(f *FrontEnd) commands { return commands{drop(f, hero, scroll, true, at(f, hero))} }, false},
		{"a second unit's things in the sack", 2, func(f *FrontEnd) commands {
			return commands{drop(f, companion, potion, false, at(f, hero)), drop(f, companion, scroll, true, at(f, hero)), drop(f, hero, potion, false, at(f, hero))}
		}, false},
		{"the sack of two units taken", 3, func(*FrontEnd) commands { return commands{sim.PickUpUnderfoot(hero)} }, false},
		{"things for another member dropped", 2, func(f *FrontEnd) commands {
			c := beside(f)
			return commands{drop(f, hero, potion, false, c), drop(f, hero, strong, false, c)}
		}, false},
		{"the other member takes them", 60, func(f *FrontEnd) commands { return commands{sim.PickUp(companion, sackCell(f))} }, false},
		{"a weapon changed", 2, func(f *FrontEnd) commands { return commands{wear(f, mace, 1)} }, false},
		{"the weapon changed back", 2, func(f *FrontEnd) commands { return commands{wear(f, sword, 1)} }, false},
		{"a shield put on", 2, func(f *FrontEnd) commands { return commands{wear(f, shield, 2)} }, false},
		{"the shield taken off", 2, func(f *FrontEnd) commands { return commands{sim.UnequipAt(hero, 2, 0).ForItem(worn(f, 2))} }, false},
		{"a weapon changed for one like it, and the first taken off", 2, func(f *FrontEnd) commands {
			if _, spare := held(f, hero, sword); !sim.SameUnit(spare, worn(f, 1), sim.UnitForm) && f == cold {
				t.Fatalf("the swords %+v and %+v are not alike", spare, worn(f, 1))
			}
			return commands{wear(f, sword, 1), sim.UnequipAt(hero, 1, 0).ForItem(worn(f, 1))}
		}, true},
		{"a weapon changed for one like it, and the first dropped", 2, func(f *FrontEnd) commands {
			return commands{wear(f, sword, 1), sim.DropWorn(hero, 1, at(f, hero)).ForItem(worn(f, 1))}
		}, true},
		{"the worn weapon dropped", 2, func(f *FrontEnd) commands {
			return commands{sim.DropWorn(hero, 1, at(f, hero)).ForItem(worn(f, 1))}
		}, false},
		{"the weapon taken again", 3, func(*FrontEnd) commands { return commands{sim.PickUpUnderfoot(hero)} }, false},
		{"the weapon worn again", 2, func(f *FrontEnd) commands { return commands{wear(f, sword, 1)} }, false},
		{"a potion", 2, func(f *FrontEnd) commands {
			slot, thing := held(f, hero, potion)
			return commands{sim.Damage(hero, 5), sim.UsePotion(hero, slot).ForItem(thing)}
		}, false},
		{"two orders on one stack after another thing left the pack", 2, func(f *FrontEnd) commands {
			slot, thing := held(f, hero, potion)
			use := sim.UsePotion(hero, slot).ForItem(thing)
			return commands{drop(f, hero, mace, true, at(f, hero)), use, use}
		}, false},
		{"a scroll", 24, func(f *FrontEnd) commands {
			slot, thing := held(f, hero, scroll)
			return commands{sim.UseScroll(hero, slot, hero).ForItem(thing)}
		}, false},
		{"a stack moved in the pack", 2, func(f *FrontEnd) commands {
			slot, thing := held(f, hero, potion)
			stacks, _ := f.live.world.CarriedStacks(hero)
			to := sim.ItemSlot(0)
			if slot == 0 {
				to = sim.ItemSlot(len(stacks) - 1)
			}
			return commands{sim.RearrangeCarried(hero, slot, to, true).ForItem(thing)}
		}, false},
		{"gold on the ground", 2, func(f *FrontEnd) commands { return commands{sim.DropGold(sim.SelfSlot, 7, at(f, hero))} }, false},
		{"the gold and the things collected", 40, func(f *FrontEnd) commands { return commands{sim.CollectPickUp(hero, sackCell(f))} }, false},
	}
	both := func(name string, play func(f *FrontEnd)) {
		t.Helper()
		before := missionThings(f)
		play(f)
		play(cold)
		assertMissionWorldEqual(t, f.live.world, cold.live.world, "things: "+name)
		if before == missionThings(f) {
			t.Errorf("%s: the order did nothing in\n%s", name, before)
		}
	}
	for k, s := range steps {
		play := func(f *FrontEnd) {
			f.live.pending = append(f.live.pending, s.give(f)...)
			for range s.ticks {
				f.live.tick()
			}
		}
		if !s.still {
			both(s.name, play)
		} else {
			play(f)
			play(cold)
			assertMissionWorldEqual(t, f.live.world, cold.live.world, "things: "+s.name)
			worn(f, 1)
		}
		if n := groundNumbers(f.live.world) + groundNumbers(cold.live.world); n != 0 {
			t.Fatalf("%s: %d sacks and things on the ground have a number", s.name, n)
		}
		if k%6 == 3 {
			// The next SAVE and LOAD of both.
			again := load(cold)
			assertMissionWorldEqual(t, load(f).live.world, again.live.world, "things: SAVE and LOAD of both after "+s.name)
			assertMissionWorldEqual(t, f.live.world, again.live.world, "things: the second LOAD after "+s.name)
			cold = again
		}
	}

	// Orders of a pause, saved before the first of them is carried out.
	knight := knightOf(t, f)
	post := at(f, hero)
	for _, pause := range []struct {
		name string
		give func() commands
	}{
		{"walk, attack, take off and drop", func() commands {
			slot, thing := held(f, hero, potion)
			f.live.groupTag++
			return commands{
				sim.UnequipAt(hero, 1, 0).ForItem(worn(f, 1)),
				sim.DropCarried(hero, slot, at(f, hero)).ForItem(thing),
				sim.GroupMoveTo(hero, sim.CellPoint{X: post.X + 3, Y: post.Y}, f.live.groupTag),
				sim.Attack(companion, knight),
			}
		}},
		{"wear, a potion and a scroll", func() commands {
			slot, thing := held(f, hero, potion)
			page, spell := held(f, hero, scroll)
			return commands{wear(f, sword, 1), sim.UsePotion(hero, slot).ForItem(thing), sim.UseScroll(hero, page, hero).ForItem(spell)}
		}},
	} {
		before := missionThings(f)
		f.live.pending = append(f.live.pending, pause.give()...)
		raw := savedMission(t, f)
		runs := []*FrontEnd{secondMissionLoadBytesOf(t, content, raw), secondMissionLoadBytesOf(t, content, withoutEngineLeaf(t, raw))}
		for i, run := range runs {
			cut := fmt.Sprintf("a pause, %s, file %d (0 whole, 1 a damaged copy)", pause.name, i)
			if len(run.live.pending) != len(f.live.pending) {
				t.Fatalf("%s: %d orders wait, want %d", cut, len(run.live.pending), len(f.live.pending))
			}
			for _, c := range run.live.pending {
				if sim.ListsUnits(c.Kind) && c.Group > run.live.groupTag {
					t.Fatalf("%s: an order of group %d waits and the last tag is %d", cut, c.Group, run.live.groupTag)
				}
			}
			assertMissionWorldEqual(t, f.live.world, run.live.world, cut)
		}
		for tick := range 60 {
			for _, run := range append(runs, f) {
				run.live.tick()
			}
			if tick%10 == 0 || tick == 59 {
				for i, run := range runs {
					assertMissionWorldEqual(t, f.live.world, run.live.world, fmt.Sprintf("a pause, %s, file %d, tick %d after it", pause.name, i, tick+1))
				}
			}
		}
		if missionThings(f) == before {
			t.Errorf("a pause, %s: the orders did nothing in\n%s", pause.name, before)
		}
		cold = runs[1]
	}
	// The pair before the last weapon swap and the events behind a window.
	_, spare := held(f, hero, shield)
	f.live.weaponSwap.previous = map[sim.EntityID]heldPair{hero: {weapon: spare}}
	f.live.mission.pendingMessages = []int32{41, 7}
	raw := savedMission(t, f)
	for name, file := range map[string][]byte{"whole": raw, "a damaged copy": withoutEngineLeaf(t, raw)} {
		live := secondMissionLoadBytesOf(t, content, file).live
		if got, want := live.weaponMemoryRows(), f.live.weaponMemoryRows(); len(want) != 1 || !slices.Equal(got, want) {
			t.Errorf("%s: the pairs before the last swap are %+v, want %+v", name, got, want)
		}
		if got := live.mission.pendingMessages; !slices.Equal(got, f.live.mission.pendingMessages) {
			t.Errorf("%s: the events that wait are %v", name, got)
		}
	}
	f.live.weaponSwap.previous, f.live.mission.pendingMessages = nil, nil

	for _, giver := range []sim.EntityID{hero, companion} {
		for _, to := range []sim.EntityID{hero + companion - giver, knight} {
			both(fmt.Sprintf("unit %d gives unit %d the first thing of his pack", giver, to), func(f *FrontEnd) {
				stacks, _ := f.live.world.CarriedStacks(giver)
				if len(stacks) == 0 {
					t.Fatalf("unit %d carries nothing", giver)
				}
				if err := f.live.world.MoveCarried(giver, to, stacks[0].Code, 1); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
	dies := func(id sim.EntityID) {
		both(fmt.Sprintf("unit %d dies", id), func(f *FrontEnd) {
			f.live.pending = append(f.live.pending, sim.Damage(id, 1<<20))
			for range 200 {
				f.live.tick()
			}
		})
	}
	dies(knight)
	end := load(f)
	assertMissionWorldEqual(t, f.live.world, end.live.world, "things: the LOAD after a unit's death")
	assertMissionWorldEqual(t, end.live.world, load(cold).live.world, "things: SAVE and LOAD of both after it")
	// A member's death loses the mission, and nobody saves it.
	dies(companion)

	// Equal things in one sack join, whether or not a thing had a number: a new
	// mission and the two LOADs of its file hold the same sacks, in the same
	// order and of the same value, and the same packs.
	f, app, screen, _ = secondBagFrontOf(t, nil, content)
	give(0, sword, mace, shield, potion, potion, potion, potion, potion, potion, strong, scroll, scroll)
	give(1, potion, potion, mace, scroll)
	secondBagEnter(t, f, app, screen)
	hero, knight = f.live.mission.ids[0], knightOf(t, f)
	raw = savedMission(t, f)
	runs := []*FrontEnd{f, secondMissionLoadBytesOf(t, content, raw), secondMissionLoadBytesOf(t, content, withoutEngineLeaf(t, raw))}
	alike := func(name string, play func(f *FrontEnd)) {
		t.Helper()
		for i, run := range runs {
			play(run)
			if got, want := missionGoods(run.live.world), missionGoods(f.live.world); got != want {
				t.Errorf("equal things, %s, file %d (1 whole, 2 a damaged copy): the mission holds\n%s\nwant\n%s", name, i, got, want)
			}
			if n := groundNumbers(run.live.world); n != 0 {
				t.Errorf("equal things, %s, file %d: %d sacks and things on the ground have a number", name, i, n)
			}
		}
	}
	alike("a unit of the map gets things", func(f *FrontEnd) {
		if err := f.live.world.MoveCarried(hero, knight, potion.Code, 4); err != nil {
			t.Fatal(err)
		}
		if err := f.live.world.MoveCarried(hero, knight, scroll.Code, 2); err != nil {
			t.Fatal(err)
		}
	})
	for i, run := range runs {
		if _, thing := held(run, knight, potion); (thing.ObjectID != 0) != (i == 0) {
			t.Fatalf("file %d: the unit's potion has the number %d", i, thing.ObjectID)
		}
	}
	for range 2 {
		alike("equal things dropped on one sack", func(run *FrontEnd) {
			c := at(run, knight)
			run.live.pending = append(run.live.pending, drop(run, knight, potion, false, c), drop(run, knight, scroll, false, c))
			run.live.tick()
		})
	}
	alike("the pack of a dead unit poured on the sack", func(run *FrontEnd) {
		if err := run.live.world.HeadlessKill(knight); err != nil {
			t.Fatal(err)
		}
		for range 200 {
			run.live.tick()
		}
		sacks := run.live.world.Sacks()
		if len(sacks) != 1 {
			t.Fatalf("%d sacks lie on the ground, want one", len(sacks))
		}
		if n := len(slices.DeleteFunc(slices.Clone(sacks[0].ItemInstances), func(i sim.ItemInstance) bool { return i.Code != potion.Code })); n != 4 {
			t.Fatalf("the sack holds %d potions, want 4", n)
		}
	})
	alike("a unit of the map lays things without a number, weight or operands", func(run *FrontEnd) {
		p := sim.LoadedPlace{X: sackCell(run).X, Y: sackCell(run).Y}
		p.Owner.Kind = sim.SavedOwnerSack
		for _, item := range []sim.ItemInstance{mace, potion} {
			_, thing := held(run, hero, item)
			thing.ObjectID, thing.Weight, thing.WeightPresent, thing.SourceEquipment = 0, 0, false, sim.SourceEquipment{}
			if _, ok := run.live.world.ReturnLoadedItem(p, sim.StackItem(thing, 1)); !ok {
				t.Fatalf("the sack takes no %#04x", item.Code)
			}
		}
	})
	alike("the hero lays equal things on that sack", func(run *FrontEnd) {
		c := sackCell(run)
		if err := run.live.world.HeadlessPlace(hero, c.X, c.Y); err != nil {
			t.Fatal(err)
		}
		was := len(run.live.world.Sacks()[0].Items)
		run.live.pending = append(run.live.pending, drop(run, hero, potion, false, c), drop(run, hero, mace, false, c))
		run.live.tick()
		sacks := run.live.world.Sacks()
		if len(sacks) != 1 || len(sacks[0].Items) != was+2 {
			t.Fatalf("the hero's things are not in the one sack: %+v", sacks)
		}
	})
	alike("the sack taken", func(run *FrontEnd) {
		c := sackCell(run)
		if err := run.live.world.TakeSack(hero, c.X, c.Y); err != nil {
			t.Fatal(err)
		}
	})
	alike("a thing of that sack worn", func(run *FrontEnd) {
		run.live.pending = append(run.live.pending, wear(run, mace, 1))
		run.live.tick()
		if got := worn(run, 1).Code; got != mace.Code {
			t.Fatalf("the hero wears %#04x, want the mace", got)
		}
	})
}

// groundNumbers counts the sacks of w and the things in them that have a number
// in savedObjects.
func groundNumbers(w *sim.World) (n int) {
	for _, s := range w.Sacks() {
		if s.ObjectID != 0 {
			n++
		}
		for _, item := range s.ItemInstances {
			if item.ObjectID != 0 {
				n++
			}
		}
	}
	return n
}

// missionGoods is each sack of w with its value and its things in their order,
// and each unit's pack in its order with the weights.
func missionGoods(w *sim.World) string {
	var b strings.Builder
	thing := func(item sim.ItemInstance, count uint32) {
		fmt.Fprintf(&b, "\t%#04x*%d kind %d price %d weight %d %v %v\n", item.Code, count, item.Kind, item.Price, item.Weight, item.WeightPresent, item.Effects)
	}
	for _, s := range w.Sacks() {
		value, _ := w.SackValue(s.X, s.Y)
		fmt.Fprintf(&b, "%d/%d: %d gold, value %d, index %d\n", s.X, s.Y, s.Gold, value, s.Index)
		for k, code := range s.Items {
			item := sim.PlainItem(code)
			if len(s.ItemInstances) != 0 {
				item = s.ItemInstances[k]
			}
			thing(item, 1)
		}
	}
	for _, e := range w.Entities() {
		pack, _ := w.ContainerWeight(e.ID)
		worn, _ := w.WornWeight(e.ID)
		fmt.Fprintf(&b, "unit %d: pack %d, worn %d\n", e.ID, pack, worn)
		stacks, _ := w.CarriedStacks(e.ID)
		for _, st := range stacks {
			thing(st.Instance(), st.Count)
		}
	}
	fmt.Fprintf(&b, "purse %d", w.Purse(sim.SelfSlot))
	return b.String()
}

// checkMissionSeries: a mage's series of support spells comes through SAVE and
// LOAD in the player's order, with the copy, a damaged one and none, and plays
// on as in the mission saved. The record's command holds its first spell, and
// a mission without a series has no row of one.
func checkMissionSeries(t *testing.T) {
	t.Helper()
	const bless, heal, shield = 20, 24, 27
	hero, install := secondMissionRealHero(), secondMissionContent{terrain: true, spells: map[int]dbEntry{}}
	hero.spells, hero.defensive, hero.bookSlots = []uint8{bless, heal, shield}, []uint8{bless, heal, shield}, 30
	for _, id := range []int{bless, shield} {
		p := make([]int32, 19)
		p[1], p[4], p[6], p[8], p[14], p[18] = 1, 1, 10, 1, 5, 1
		install.spells[id] = dbEntry{name: "support", params: p}
	}
	f, _, _ := secondMissionLoadFileOf(t, install, secondMissionFile(hero, secondMissionWholeStore(4, 0, -1)))
	mage := secondMissionActor(t, f.live.world).ID
	// save is the file of g, with first in the command, and whether it has the row.
	save := func(g *FrontEnd, first uint16) (raw []byte, row bool) {
		t.Helper()
		raw = savedMission(t, g)
		doc, err := sav.DecodeDocumentData(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := secondCommandBlock(secondHeroCommandRecord(t, &doc))[0x78]; uint16(got) != first {
			t.Errorf("the command holds spell %d, want %d", got, first)
		}
		leaf, _, err := sav.NativeActions(doc.State)
		if err != nil || !bytes.Contains(leaf, []byte(`"Mission":`)) {
			t.Fatalf("the file has no mission rows: %v", err)
		}
		return raw, bytes.Contains(leaf, []byte(`"AutoSpells":`))
	}
	mark := func(want sim.AutoSpells, orders ...sim.Command) {
		t.Helper()
		f.live.pending = append(f.live.pending, orders...)
		f.live.tick()
		if got := secondMissionActor(t, f.live.world).AutoSpells; got != want {
			t.Fatalf("the mage holds %v, want %v", got.IDs(), want.IDs())
		}
	}
	if _, row := save(f, 0); row {
		t.Error("a mission without automatic spells has a row of a series")
	}
	mark(sim.AutoSpellsOf(shield), sim.Autocast(mage, shield))
	if _, row := save(f, shield); row {
		t.Error("one automatic spell has a row of a series")
	}
	series := sim.AutoSpellsOf(shield, heal, bless)
	mark(series, sim.AutocastJoin(mage, heal), sim.AutocastJoin(mage, bless))
	raw, row := save(f, shield)
	if !row {
		t.Fatal("the series has no row")
	}
	again := secondMissionLoadBytesOf(t, install, withoutEngineLeaf(t, raw))
	second, _ := save(again, shield)
	var runs []*FrontEnd
	for _, file := range [][]byte{raw, withDamagedCopy(raw), withoutEngineLeaf(t, raw), withoutEngineLeaf(t, second)} {
		runs = append(runs, secondMissionLoadBytesOf(t, install, file))
	}
	for tick := range 61 {
		if tick != 0 {
			f.live.tick()
		}
		for i, run := range runs {
			if tick != 0 {
				run.live.tick()
			}
			cut := fmt.Sprintf("a series, file %d (0 whole, 1 a damaged copy, 2 no copy, 3 the second SAVE), tick %d", i, tick)
			if got := secondMissionActor(t, run.live.world).AutoSpells; got != series {
				t.Fatalf("%s: the mage holds %v, want %v", cut, got.IDs(), series.IDs())
			}
			if tick <= 1 || tick == 60 {
				assertMissionWorldEqual(t, f.live.world, run.live.world, cut)
			}
		}
	}
}

// checkMissionScenery: a mission from a file whose store does not decode has
// no cell planes, and its own block plane closes the scenery and the border to
// a ghost. Our SAVE of it gives the same plane without the copy.
func checkMissionScenery(t *testing.T) {
	t.Helper()
	const closed = 1 << 3
	for _, terrain := range []bool{false, true} {
		install := secondMissionContent{terrain: terrain}
		f, _, _ := secondMissionLoadFileOf(t, install, secondMissionFile(secondMissionFixtureHero(), secondMissionStore(4, 0, -1)))
		cold := secondMissionLoadBytesOf(t, install, withoutEngineLeaf(t, savedMission(t, f)))
		want, got := f.live.world.NativeForm(), cold.live.world.NativeForm()
		if want == nil || got == nil {
			t.Fatalf("a table of costs %v: the forms are %+v and after LOAD %+v, want two Worlds without planes", terrain, want, got)
		}
		a, b := f.live.world.CurrentPolicy().Terrain.Block, cold.live.world.CurrentPolicy().Terrain.Block
		if !slices.ContainsFunc(a, func(c byte) bool { return c&closed != 0 }) {
			t.Fatalf("a table of costs %v: no cell of the loaded mission is closed to a ghost", terrain)
		}
		if !slices.Equal(a, b) {
			at := 0
			for at < len(a) && at < len(b) && a[at] == b[at] {
				at++
			}
			t.Errorf("a table of costs %v: the block planes differ from cell %d of %d and %d", terrain, at, len(a), len(b))
		}
	}
}

// beforeOwnRows is raw, a mission begun with cell planes, as a build that had no
// rows for its buildings, cells and Groups wrote it: without the head leaf and
// with the session in Spare.
func beforeOwnRows(t *testing.T, raw []byte) []byte {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	session, held, err := sav.ReadNativeSession(doc.State)
	if err != nil || !held {
		t.Fatalf("the file has a session leaf %v: %v", held, err)
	}
	leaf, _, err := sav.NativeActions(doc.State)
	if err != nil {
		t.Fatal(err)
	}
	a, err := readMissionRows(leaf)
	if err != nil {
		t.Fatal(err)
	}
	rows := a.Mission
	rows.Form, rows.Listed, rows.ScriptNames, rows.Slotless, rows.Kept, rows.Owners = nil, nil, nil, nil, nil, nil
	rows.Events, rows.Screen, rows.Numbers, rows.Steps, rows.Apart = nil, nil, nil, nil, nil
	rows.Spare = &session
	if err := writeTownRows(&doc, a); err != nil {
		t.Fatal(err)
	}
	if raw, err = sav.EncodeDocumentData(asOlderBuild(doc)); err != nil {
		t.Fatal(err)
	}
	return raw
}

// checkMissionBegun: a mission begun on an install that gives cell planes has
// the head leaf, and LOAD gives its World by the records and the rows, whatever
// stands in the engine document, and so does the LOAD of a SAVE after it. A
// file of a build without those rows is read by the document, and by its
// records where that is damaged or absent; the player is told of no loss.
func checkMissionBegun(t *testing.T) {
	t.Helper()
	content := secondGuardMission()
	content.terrain, content.costs = true, true
	content.objects = []alm.Object{{X: 30<<8 | 0x80, Y: 30<<8 | 0x80, Kind: 1, Field0C: 1, Field12: 7}}
	content.buildings = dbCollection{{}, {name: "Hut", params: []int32{3, 2, 0, 100, secondBuildingCellBlocking, -1}}}
	content.actions = []alm.ScriptNode{secondGlobalNode("Set", uint32(sim.ScriptInstantSetScenario), 1, 768, 35)}
	f, app, screen, _ := secondBagFrontOf(t, secondBagSample(), content)
	secondBagEnter(t, f, app, screen)
	for range 4 {
		f.live.tick()
	}
	w := f.live.world
	if !w.BegunWithCellPlanes() || len(w.Structures()) == 0 {
		t.Fatalf("the mission holds planes of its own %v and %d buildings", w.BegunWithCellPlanes(), len(w.Structures()))
	}
	old := beforeOwnRows(t, savedMission(t, f))
	whole := secondMissionLoadBytesOf(t, content, old)
	assertMissionWorldEqual(t, w, whole.live.world, "a mission begun with cell planes, a file without its rows")
	if !whole.live.world.BegunWithCellPlanes() {
		t.Error("LOAD makes the mission one of a save's records")
	}
	spoiled := withCopyActions(t, old, len(`"WriterCarriers"`))
	for name, file := range map[string][]byte{"a damaged copy": withDamagedCopy(old), "a damaged leaf in the copy": spoiled, "blocks of the copy out of order": withCopyBlocks(t, old), "no copy": withoutEngineLeaf(t, old)} {
		cold := secondMissionLoadBytesOf(t, content, file)
		checkMissionFighters(t, "a mission begun with cell planes, "+name, cold, missionFighters(f))
		if got, want := cold.live.world.RandomState(), w.RandomState(); got != want {
			t.Errorf("%s: the random stream stands at %#x, want %#x", name, got, want)
		}
		told := secondMissionFrontOf(t, content)
		told.App("second-mission")
		if _, town, err := told.RestoreOriginal(file); err != nil || town {
			t.Errorf("%s: the LOAD answers town %v, %v", name, town, err)
		}
	}

	// A member of an unknown name is of a newer build: that copy still refuses.
	newer := secondMissionFrontOf(t, content)
	newer.App("second-mission")
	if _, _, err := newer.RestoreOriginal(withCopyActions(t, old, 1)); !errors.Is(err, errNewerSave) {
		t.Errorf("a copy of a newer build: the LOAD answers %v", err)
	}

	// The list of Groups has one without units and lacks one with them, and
	// records left out of the script name a unit, one that is gone and a Group.
	groups := slices.Clone(w.CurrentPolicy().ROM2.Groups)
	if len(groups) == 0 {
		t.Fatal("the mission lists no Group")
	}
	groups = append(groups[1:], sim.CurrentROM2GroupActivity{Owner: 2, Group: 77})
	slices.SortFunc(groups, func(a, b sim.CurrentROM2GroupActivity) int {
		return cmp.Or(cmp.Compare(a.Owner, b.Owner), cmp.Compare(a.Group, b.Group))
	})
	if err := w.RestoreMissionContinuation(sim.MissionContinuation{Listed: groups}); err != nil {
		t.Fatal(err)
	}
	names := []sim.ScriptNames{{Unit: f.live.mission.ids[0], HasUnit: true, Unit2: 9999, HasUnit2: true}, {Group: 5, HasGroup: true}, {}}
	w.SetScriptNamesLeftOut(names)
	if got := w.ScriptNamesLeftOut(); !slices.Equal(got, names) {
		t.Fatalf("the script of the mission takes the names %+v", got)
	}
	raw := savedMission(t, f)
	if len(townLeaf(t, raw, sav.NativeSessionPath)) == 0 {
		t.Error("a mission begun with cell planes has no head leaf")
	}
	for name, file := range map[string][]byte{"the whole file": raw, "a damaged copy": withDamagedCopy(raw), "no copy": withoutEngineLeaf(t, raw)} {
		cold := secondMissionLoadBytesOf(t, content, file)
		assertMissionWorldEqual(t, w, cold.live.world, "a mission begun with cell planes, "+name)
		if got := cold.live.world.ScriptNamesLeftOut(); !slices.Equal(got, names) {
			t.Errorf("%s: the script has the names %+v, want %+v", name, got, names)
		}
		next := savedMission(t, cold)
		if len(townLeaf(t, next, sav.NativeSessionPath)) == 0 {
			t.Errorf("%s: a SAVE after the LOAD has no head leaf", name)
		}
		assertMissionWorldEqual(t, w, secondMissionLoadBytesOf(t, content, withoutEngineLeaf(t, next)).live.world, "a mission begun with cell planes, the SAVE after "+name)
	}

	// The marks the byte form of the World leaves out come by the rows too: an
	// old Bless, a stand-down the order gives no more, a projectile's owner.
	for range 40 {
		f.live.tick()
	}
	hero, _ := w.Entity(f.live.mission.ids[0])
	if _, ok := w.ReleaseCast(sim.CastRecord{Caster: hero.ID, Picture: 1, Phases: 1, Segments: 40, X: hero.X*256 + 128, Y: hero.Y*256 + 128,
		AimX: (hero.X+8)*256 + 128, AimY: hero.Y*256 + 128, Owner: 3}); !ok {
		t.Fatal("no projectile flies")
	}
	w.SetIdleMarks(sim.IdleMarks{Blessed: map[sim.EntityID]uint64{hero.ID: 1}, StoodDown: []sim.EntityID{knightOf(t, f)}})
	marks := w.IdleMarks()
	if len(marks.Owners) != 1 || len(marks.Blessed) != 1 || len(marks.StoodDown) != 1 {
		t.Fatalf("the mission takes the marks %+v", marks)
	}
	if got := secondMissionLoadBytesOf(t, content, savedMission(t, f)).live.world.IdleMarks(); !reflect.DeepEqual(got, marks) {
		t.Errorf("the LOAD gives the marks %+v, want %+v", got, marks)
	}
	checkMissionScreen(t, content, f)

	// A mission an older build began has no planes; the install gives them now.
	older := content
	older.costs = false
	f, app, screen, _ = secondBagFrontOf(t, secondBagSample(), older)
	secondBagEnter(t, f, app, screen)
	for range 4 {
		f.live.tick()
	}
	costs := defaultTerrainCosts
	f.Table.TerrainCosts = &costs
	if f.live.world.NativeForm() == nil || f.live.world.BegunWithCellPlanes() {
		t.Fatal("the mission of an older build holds cell planes")
	}
	raw = savedMission(t, f)
	if len(townLeaf(t, raw, sav.NativeSessionPath)) != 0 {
		t.Error("a mission an older build began has the head leaf")
	}
	// The words of its scripts read the table it began with.
	assertMissionWorldEqual(t, f.live.world, secondMissionLoadBytesOf(t, older, raw).live.world, "a mission an older build began")
	if now := secondMissionLoadBytesOf(t, content, raw).live.world; now.NativeForm() == nil || now.Tick() != f.live.world.Tick() {
		t.Error("the LOAD on an install with the costs of terrain gives the mission cell planes")
	}
}

// checkMissionScreen: LOAD by the records gives two bodies the ages they lay
// for and a caster his run, whose strike a later one waits behind. A row whose
// unit is not in the file is left out alone.
func checkMissionScreen(t *testing.T, content secondMissionContent, f *FrontEnd) {
	t.Helper()
	w, caster := f.live.world, f.live.mission.ids[0]
	ages := map[uint16]int{}
	var fallen []sim.EntityID
	for len(fallen) < 2 {
		id := knightOf(t, f)
		e, _ := w.Entity(id)
		sim.Step(w, []sim.Command{sim.Damage(id, e.HP+20)})
		if e, _ = w.Entity(id); e.Alive() || e.MapUnitID == 0 {
			t.Fatalf("the knight %+v did not fall", e)
		}
		ages[e.MapUnitID] = 5 + 4*len(fallen)
		f.live.died[id] = f.live.scene - ages[e.MapUnitID]
		fallen = append(fallen, id)
	}
	f.live.castRun[caster], f.live.swing[caster] = castRun{span: 12, spell: 5}, 3
	f.live.shots.begin(caster, sim.AttackCasting)
	f.live.shots.drop(caster)
	check := func(name string, raw []byte, want map[uint16]int) {
		t.Helper()
		cold := secondMissionLoadBytesOf(t, content, raw).live
		for _, e := range cold.world.Entities() {
			age, stated := want[e.MapUnitID]
			if stamp, seen := cold.died[e.ID]; stated && (!seen || cold.scene-stamp != age) {
				t.Errorf("%s: the body of %d lies for %d ticks (seen %v), want %d", name, e.MapUnitID, cold.scene-stamp, seen, age)
			}
		}
		id := cold.mission.ids[0]
		strike := currentStrike{Phase: sim.AttackCasting, Late: true}
		if cold.castRun[id] != (castRun{span: 12, spell: 5}) || cold.swing[id] != 3 || cold.shots.strike(id) != strike {
			t.Errorf("%s: the caster has the run %+v at %d and the strike %+v", name, cold.castRun[id], cold.swing[id], cold.shots.strike(id))
		}
	}
	raw := savedMission(t, f)
	check("the whole file", raw, ages)
	check("no copy", withoutEngineLeaf(t, raw), ages)

	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _, err := sav.NativeActions(doc.State)
	if err != nil {
		t.Fatal(err)
	}
	a, err := readMissionRows(leaf)
	if err != nil {
		t.Fatal(err)
	}
	if a.Mission.Screen == nil || len(a.Mission.Screen.DeathAges) != 2 || len(a.Mission.Screen.Runs) != 1 {
		t.Fatalf("the file states the screen %+v", a.Mission.Screen)
	}
	a.Mission.Screen.DeathAges[0].Entity = 0x7ffffff0
	if err := writeTownRows(&doc, a); err != nil {
		t.Fatal(err)
	}
	if raw, err = sav.EncodeDocumentData(doc); err != nil {
		t.Fatal(err)
	}
	last, _ := w.Entity(max(fallen[0], fallen[1]))
	check("a row of no unit", raw, map[uint16]int{last.MapUnitID: ages[last.MapUnitID]})
}

// checkMissionBody: a unit that fell in a loaded mission and lies there comes
// through the records and the rows with all he was, at his stage of decay.
func checkMissionBody(t *testing.T, content secondMissionContent, records []byte) {
	t.Helper()
	f := secondMissionLoadBytesOf(t, content, records)
	w := f.live.world
	unit := knightOf(t, f)
	was, _ := w.Entity(unit)
	burnt := []uint16{uint16(was.Y)<<8 | uint16(was.X)}
	if err := w.RestoreMissionContinuation(sim.MissionContinuation{Scorched: burnt}); err != nil {
		t.Fatal(err)
	}
	sim.Step(w, []sim.Command{sim.Damage(unit, was.HP+20)})
	body := func(w *sim.World) sim.Entity {
		t.Helper()
		for _, e := range w.Entities() {
			if e.MapUnitID == was.MapUnitID && !e.Alive() {
				return e
			}
		}
		t.Fatal("the body is gone")
		return was
	}
	for n := 0; n < 4000 && body(w).Decay < sim.DecayBones; n++ {
		sim.Step(w, nil)
	}
	want := body(w)
	if want.Decay < sim.DecayBones || want.SourceBinding.Class == 0 || len(w.MissionBodies()) != 1 {
		t.Fatalf("the body stands at stage %d with the kind %d", want.Decay, want.SourceBinding.Class)
	}
	raw := savedMission(t, f)
	cold := secondMissionLoadBytesOf(t, content, withoutEngineLeaf(t, raw)).live.world
	if cells := cold.ScorchedCells(); !slices.Equal(cells, burnt) {
		t.Errorf("the burnt cells are %v, want %v", cells, burnt)
	}
	got := body(cold)
	if got.SourceBinding.Class != want.SourceBinding.Class || got.SourceBinding.TokenRow != want.SourceBinding.TokenRow ||
		got.ActorLoad.Present != want.ActorLoad.Present || got.ActorLoad.Source.ManaFloor != want.ActorLoad.Source.ManaFloor ||
		got.CurrentProfileBasis != want.CurrentProfileBasis || got.HumanMovement != want.HumanMovement {
		t.Errorf("the body has the kind %+v and the load %+v, want %+v and %+v", got.SourceBinding, got.ActorLoad, want.SourceBinding, want.ActorLoad)
	}
	if got.HP != want.HP || got.MaxHP != want.MaxHP || got.Decay != want.Decay || got.Dwell != want.Dwell || got.CorpseDecayed != want.CorpseDecayed ||
		got.ActorState != want.ActorState || got.PostX != want.PostX || got.PostY != want.PostY || got.X != want.X || got.Y != want.Y {
		t.Errorf("the body lies as %+v, want %+v", got, want)
	}
	if len(cold.OriginalDeadActors()) != len(w.OriginalDeadActors()) || len(cold.MissionBodies()) != 1 {
		t.Errorf("%d bodies of the file and %d of the mission, want %d and 1", len(cold.OriginalDeadActors()), len(cold.MissionBodies()), len(w.OriginalDeadActors()))
	}

	// A fault of the rows in a step of the LOAD gives way to the copy.
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _, err := sav.NativeActions(doc.State)
	if err != nil {
		t.Fatal(err)
	}
	a, err := readMissionRows(leaf)
	if err != nil {
		t.Fatal(err)
	}
	a.Mission.Bodies[0].PostX++
	a.Mission.Bodies = append(a.Mission.Bodies, a.Mission.Bodies[0])
	if err := writeTownRows(&doc, a); err != nil {
		t.Fatal(err)
	}
	if raw, err = sav.EncodeDocumentData(doc); err != nil {
		t.Fatal(err)
	}
	if got := body(secondMissionLoadBytesOf(t, content, raw).live.world); got.PostX != want.PostX || got.Decay != want.Decay {
		t.Errorf("by the copy the body has the post %d at stage %d, want %d at %d", got.PostX, got.Decay, want.PostX, want.Decay)
	}
}

// checkMissionTokens: the Tokens of ended effects, which no record holds, come
// through the rows in their order.
func checkMissionTokens(t *testing.T, w *sim.World) {
	t.Helper()
	d := w.SavedWorldEffectDrivers()
	if d == nil {
		d = &sim.SavedWorldEffects{}
	}
	d.Tokens = []sim.SavedObjectToken{{Identity: 0x101, T0E: 36}, {Identity: 0x102, T0E: 12}}
	played, cold := *w, *w
	if err := played.ImportOriginalWorldEffectDrivers(d); err != nil {
		t.Fatal(err)
	}
	rows := missionTokens(&played, &sav.DocumentData{World: &sav.DocumentWorldData{}}, nil)
	if rows == nil || len(rows.Rows) != 2 || rows.Rows[0].Record != 0 || rows.Rows[0].Value == nil {
		t.Fatalf("the rows of two ended effects: %+v", rows)
	}
	if _, err := restoreMissionTokens(&cold, nil, rows); err != nil {
		t.Fatal(err)
	}
	if got := cold.SavedWorldEffectDrivers(); got == nil || !slices.Equal(got.Tokens, d.Tokens) {
		t.Errorf("the LOAD has the effects %+v, want the Tokens %+v", got, d.Tokens)
	}
}

// checkMissionAutoSpellByte: the byte of a command that names the automatic
// spell and holds the number of no spell comes through LOAD and SAVE as it is,
// by the whole file, by its records and rows and by the engine document, and
// the unit has no row of a series.
func checkMissionAutoSpellByte(t *testing.T) {
	t.Helper()
	const at, noSpell = 0x78, 0x81
	content := secondCommandMission()
	check := func(cut string, raw []byte) sav.DocumentData {
		t.Helper()
		doc := checkSecondMissionFile(t, raw, 10)
		if got := secondCommandBlock(secondKnightRecord(t, &doc, 7))[at]; got != noSpell {
			t.Errorf("%s: the knight's automatic spell is saved as %#x, want %#x", cut, got, noSpell)
		}
		leaf, held, err := sav.NativeActions(doc.State)
		if err != nil || !held {
			t.Fatalf("%s: the file has no actions leaf: %v", cut, err)
		}
		a, err := readMissionRows(leaf)
		if err != nil {
			t.Fatalf("%s: %v", cut, err)
		}
		if len(a.Mission.AutoSpells) != 0 {
			t.Errorf("%s: a file without a series has the rows %+v", cut, a.Mission.AutoSpells)
		}
		return doc
	}
	f, app := secondCommandLoad(t, content, func(doc *sav.DocumentData) {
		secondCommandBlock(secondKnightRecord(t, doc, 7))[at] = noSpell
	})
	raw := secondPageSave(t, f, app)
	doc := check("a file of the original's records", raw)
	if len(townLeaf(t, raw, sav.NativeSessionPath)) == 0 {
		t.Fatal("the mission has no head leaf, so the whole file is read by its copy")
	}
	older, err := sav.EncodeDocumentData(asOlderBuild(doc))
	if err != nil {
		t.Fatal(err)
	}
	for cut, file := range map[string][]byte{"the whole file": raw, "the records alone": withoutEngineLeaf(t, raw), "the copy alone": older} {
		g, app := casterLoad(t, content, file)
		check(cut, secondPageSave(t, g, app))
	}
}

func TestSecondMissionFileKeepsTheKindOfItsUnits(t *testing.T) {
	checkMissionComparison(t)
	checkSampleComparison(t)
	checkMissionThings(t)
	checkMissionSeries(t)
	checkMissionScenery(t)
	checkMissionBegun(t)
	checkMissionAutoSpellByte(t)
	content := secondGuardMission()
	f, app, screen, _ := secondBagFrontOf(t, secondBagSample(), content)
	secondBagEnter(t, f, app, screen)
	for range 4 {
		f.live.tick()
	}
	playMissionGroups(t, f)
	played := missionFighters(f)
	if len(played) != 4 {
		t.Fatalf("%d living units, want two members and two knights", len(played))
	}
	for who, e := range played {
		if e.SourceBinding.Class != 0 || e.ActorLoad.Present {
			t.Fatalf("%+v is no unit of our own", who)
		}
	}
	const group = 7
	ids := f.live.mission.ids
	groups := f.live.view.Groups()
	groups[group] = []uint32{uint32(ids[0]), uint32(ids[1])}
	f.live.view.SetGroups(groups)
	if !f.live.view.SelectUnit(uint32(ids[1])) {
		t.Fatal("the companion cannot be selected")
	}
	selected, grouped := missionMarks(f, group)
	if len(selected) != 1 || len(grouped) != 2 {
		t.Fatalf("selected %v, in the group %v", selected, grouped)
	}
	f.Offered, f.Town.docMission, f.Town.gold = 12, 11, 345
	f.Town.second.bank[900], f.Town.second.bank[753] = 7, 1
	bank, _ := f.live.world.ROM2ScenarioState()
	bank[753], bank[754] = 3, 2
	if !f.live.world.SetROM2ScenarioState(bank) || !f.live.world.SetPlayerTally(sim.SelfSlot, sim.PlayerTally{Monsters: 5}) {
		t.Fatal("the mission takes no bank or no count of kills")
	}
	f.Town.second.entryTown = partyPlace{placeTown, 2}
	view := f.live.view.SaveApplication()
	view.ViewX, view.Zoom = view.ViewX+0.25, 1.25
	if err := f.live.view.RestoreSaveApplication(view); err != nil {
		t.Fatal(err)
	}
	raw := savedMission(t, f)
	checkSecondMissionFile(t, raw, 10)
	cold := secondMissionLoadBytesOf(t, content, withoutEngineLeaf(t, raw))
	checkMissionFighters(t, "our own mission", cold, played)
	checkMissionGroups(t, cold, f)
	checkMissionCampaign(t, cold, f)
	checkMissionClocks(t, cold, f.live.world, played)
	if s, g := missionMarks(cold, group); !slices.Equal(s, selected) || !slices.Equal(g, grouped) {
		t.Errorf("after LOAD selected %v, in the group %v, want %v and %v", s, g, selected, grouped)
	}
	for range 8 {
		f.live.tick()
		cold.live.tick()
	}
	later := missionFighters(f)
	for who, g := range missionFighters(cold) {
		if w := later[who]; g.HP != w.HP || g.MaxHP != w.MaxHP || g.MaxMana != w.MaxMana || g.Defence != w.Defence {
			t.Errorf("%+v after 8 ticks: health %d/%d mana %d defence %d, want %d/%d %d %d", who, g.HP, g.MaxHP, g.MaxMana, g.Defence,
				w.HP, w.MaxHP, w.MaxMana, w.Defence)
		}
	}

	playMissionMotions(t, f)
	halfway := secondMissionLoadBytesOf(t, content, withoutEngineLeaf(t, savedMission(t, f)))
	checkMissionMotions(t, halfway, f)
	checkMissionActions(t, halfway, f)
	playMissionOrders(t, f, func(raw []byte) *FrontEnd { return secondMissionLoadBytesOf(t, content, raw) })

	bound := secondMissionLoadBytesOf(t, content, withoutEngineDocument(t, raw))
	var hero, companion missionFighter
	for who, e := range missionFighters(bound) {
		if e.SourceBinding.Class == 0 || !e.ActorLoad.Present {
			t.Fatalf("the records alone do not bind %+v", who)
		}
		if who.member == bound.LiveParty()[0].Name {
			hero = who
		} else if who.member != "" {
			companion = who
		}
	}
	for _, row := range f.live.world.ActorKinds() {
		if row.ID == later[companion].ID {
			row.ID = missionFighters(bound)[companion].ID
			if err := bound.live.world.RestoreActorKinds([]sim.ActorKindRow{row}); err != nil {
				t.Fatal(err)
			}
		}
	}
	both := missionFighters(bound)
	if both[hero].SourceBinding.Class == 0 || both[companion].SourceBinding.Class != 0 {
		t.Fatal("the mission holds units of one kind")
	}
	whole := savedMission(t, bound)
	mixed := withoutEngineLeaf(t, whole)
	cold = secondMissionLoadBytesOf(t, content, mixed)
	checkMissionFighters(t, "a mission of both kinds", cold, both)
	taker := missionFighters(cold)[companion]
	sim.Step(cold.live.world, []sim.Command{sim.DropCarried(taker.ID, 0, sim.CellPoint{X: taker.X, Y: taker.Y})})
	taken, outcome := cold.live.world.PickUpSackUnderfoot(taker.ID)
	if holder := missionFighters(cold)[hero].ID; outcome != sim.SackPickupTaken || len(taken.Holders) != 2 || taken.Holders[1].Holder != holder {
		t.Errorf("the companion's pickup ends as %d with the holders %+v, want the starting hero %d as the second", outcome, taken.Holders, holder)
	}

	doc, err := sav.DecodeDocumentData(mixed)
	if err != nil {
		t.Fatal(err)
	}
	rows := currentMissionRows{Kinds: []currentMissionKind{{}, {Units: []uint32{1}, Kind: sim.ActorKind{Profile: sim.ProfileNativeRetired}}}}
	if err := writeTownRows(&doc, &currentActionData{Version: 1, Mission: &rows}); err != nil {
		t.Fatal(err)
	}
	if mixed, err = sav.EncodeDocumentData(doc); err != nil {
		t.Fatal(err)
	}
	for who, e := range missionFighters(secondMissionLoadBytesOf(t, content, mixed)) {
		if e.SourceBinding.Class == 0 {
			t.Errorf("a row of no unit changed the kind of %+v", who)
		}
	}
	checkMissionForms(t, content, whole, &rows, both)
	checkMissionBody(t, content, withoutEngineDocument(t, raw))
	checkMissionTokens(t, cold.live.world)

	// A mark in the record of a Group the World does not list.
	w := cold.live.world
	fileGroups, orders, _ := w.SavedGroups()
	for i := range fileGroups {
		if fileGroups[i].Owner.Owner == 2 {
			fileGroups[i].Selector, fileGroups[i].AI[0x48] = 77, 1
		}
	}
	if err := w.ImportSavedGroups(fileGroups, orders); err != nil {
		t.Fatal(err)
	}
	if err := w.RestoreMissionContinuation(sim.MissionContinuation{}); err != nil {
		t.Fatal(err)
	}
	marked := slices.DeleteFunc(w.CurrentPolicy().ROM2.Groups, func(g sim.CurrentROM2GroupActivity) bool { return !g.Forced })
	if want := (sim.CurrentROM2GroupActivity{Owner: 2, Group: 77, Forced: true}); len(marked) != 1 || marked[0] != want {
		t.Errorf("script marks %+v, want %+v alone", marked, want)
	}
	listed := len(w.CurrentPolicy().ROM2.Groups)
	if err := w.RestoreMissionContinuation(sim.MissionContinuation{Unlisted: []sim.CurrentROM2GroupActivity{{Owner: 2, Group: 77}}}); err != nil {
		t.Fatal(err)
	}
	if groups := w.CurrentPolicy().ROM2.Groups; len(groups) != listed-1 {
		t.Errorf("the World lists %d Groups with one the saved World had not, want %d", len(groups), listed-1)
	}
}
