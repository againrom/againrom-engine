package game

import (
	"encoding/binary"
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// R2-ENGINE-5934: a SAVE holds progress 1 in a blow and 2 in a cast, 0 when
// the unit stands, and drops a loaded progress whose blow is over and a loaded
// cast order whose cast is. Without the engine's document the cast goes on.
func TestSecondMissionSaveHoldsTheBlowAndTheCastThatRun(t *testing.T) {
	hero := secondMissionFixtureHero()
	hero.spells, hero.bookSlots = []uint8{24}, 30
	f, app, _ := secondMissionLoadFile(t, secondMissionFile(hero, secondMissionStore(4, 0, -1)))
	w := f.live.world
	caster := secondMissionActor(t, w)
	f.live.pending = append(f.live.pending, sim.Cast(caster.ID, caster.ID, 24))
	charging := func() bool {
		books := w.Actions().Books
		return len(books) == 1 && books[0].Phase == 1
	}
	tickUntil(f.live, 40, charging)
	if !charging() {
		t.Fatalf("set-up: no cast runs: %+v", w.Actions().Books)
	}
	command := func(raw []byte) (secondActorRecord, uint32) {
		doc, err := sav.DecodeDocumentData(raw)
		if err != nil {
			t.Fatal(err)
		}
		r := secondActorRecordAt(t, &doc, "Human", caster.X, caster.Y)
		return r, binary.LittleEndian.Uint32(secondRecordRaw(r.r, "U54"))
	}
	casting := secondPageSave(t, f, app)
	r, state := command(casting)
	if spell, _ := savedStructureValue(r.r, "U64"); r.command[9] != 2 || state != 0xd || spell == 0 || r.code != 0xc {
		t.Fatalf("cast: progress %d state %#x spell %#x order %#x, want 2, 0xd, a key and 0xc", r.command[9], state, spell, r.code)
	}
	halfway, _, _ := secondMissionLoadFile(t, withoutEngineLeaf(t, casting))
	checkMissionActions(t, halfway, f)
	castEnds := func(f *FrontEnd) {
		t.Helper()
		w, id := f.live.world, secondMissionActor(t, f.live.world).ID
		over := func() bool {
			e, _ := w.Entity(id)
			return len(w.Actions().Books) == 0 && e.CastWait == 0
		}
		if tickUntil(f.live, 200, over); !over() {
			t.Fatal("the cast does not end")
		}
	}
	castEnds(f)
	idle := secondPageSave(t, f, app)
	retained, retainedApp, _ := secondMissionLoadFile(t, editSecondRecordsOnly(t, casting, func(doc *sav.DocumentData) {
		secondActorRecordAt(t, doc, "Human", caster.X, caster.Y).command[8] = 8
	}))
	if books := retained.live.world.Actions().Books; len(books) != 1 {
		t.Fatalf("set-up: the records give %d casts", len(books))
	}
	castEnds(retained)
	if r, _ := command(secondPageSave(t, retained, retainedApp)); r.command[8] != 0 || r.command[9] != 0 {
		t.Errorf("a cast that ended leaves the order %d at progress %d, want none", r.command[8], r.command[9])
	}
	checkIdle := func(raw []byte) {
		t.Helper()
		r, _ := command(raw)
		if complete, err := savedStructureValue(r.r, "U136"); err != nil || r.command[9] != 0 || complete != 1 {
			t.Fatalf("standing: progress %d, completion %d, want 0 and 1 (error %v)", r.command[9], complete, err)
		}
	}
	checkIdle(idle)
	stale := editSecondRecordsOnly(t, idle, func(doc *sav.DocumentData) {
		secondActorRecordAt(t, doc, "Human", caster.X, caster.Y).command[9] = 1
	})
	cold, coldApp, _ := secondMissionLoadFile(t, stale)
	standing := secondMissionActor(t, cold.live.world)
	if standing.HasAttackTarget || standing.HeldOrder.Complete != 0 || cold.live.world.ActorOrderProgress(standing.ID) != 0 {
		t.Fatal("a completed blow still holds the actor after load")
	}
	checkIdle(secondPageSave(t, cold, coldApp))

	c := secondGuardMission()
	f, app, screen, _ := secondBagFrontOf(t, secondBagSample(), c)
	secondBagEnter(t, f, app, screen)
	w = f.live.world
	all := w.Entities()
	at := slices.IndexFunc(all, func(e sim.Entity) bool { return e.Owner == sim.SelfSlot })
	knight := slices.IndexFunc(all, func(e sim.Entity) bool { return e.MapUnitID == 7 })
	if at < 0 || knight < 0 {
		t.Fatal("the mission holds no hero or no knight 7")
	}
	id := all[at].ID
	f.live.pending = append(f.live.pending, sim.Attack(id, all[knight].ID))
	strikes := func() bool {
		e, _ := w.Entity(id)
		return e.AttackPhase == sim.AttackCharging && e.Transit == 0 && !e.Turning() && !w.ActorMotionActive(id)
	}
	tickUntil(f.live, 1500, strikes)
	if !strikes() {
		t.Fatal("set-up: the hero loads no blow")
	}
	caster, _ = w.Entity(id)
	r, state = command(secondPageSave(t, f, app))
	if victim, _ := savedStructureValue(r.r, "U5C"); r.command[9] != 1 || state != 3 || victim == 0 {
		t.Fatalf("blow: progress %d state %#x victim %#x, want 1, 3 and a key", r.command[9], state, victim)
	}
}
