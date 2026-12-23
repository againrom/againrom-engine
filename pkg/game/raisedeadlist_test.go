package game

import (
	"reflect"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// raiseSAVFront is the first-game corpse SAV fixture with mage 100 at 12,14
// knowing Control Spirit, a Ghost template and the actors given.
func raiseSAVFront(t *testing.T, extra ...sim.Entity) *FrontEnd {
	t.Helper()
	f := castOrderFront(t)
	spells := make(dbCollection, 26)
	for i := 1; i < len(spells); i++ {
		spells[i] = dbEntry{name: "synthetic spell", params: make([]int32, 19)}
	}
	p := spells[25].params
	p[1], p[4], p[6], p[8] = 2, 1, 4, 1
	f.Table.Spells = spells
	mage := sim.Entity{ID: 100, X: 12, Y: 14, HP: 40, MaxHP: 40, Class: 35, TypeID: 0x41, Owner: 2, Speed: 10, ScanRange: 10,
		Mana: 100, MaxMana: 100, Mind: 40, KnownSpells: 1 << 25}
	actors := append(append(f.live.world.Entities()[:1], mage), extra...)
	for i := range actors {
		if actors[i].Capacity == 0 {
			actors[i].Capacity = data.UnitCapacity()
		}
		if actors[i].TokenSize == 0 {
			actors[i].TokenSize = 1
		}
	}
	ghost := sim.GhostTemplate{Class: 35, TypeID: 0x41, Domain: sim.DomainGhost, Speed: 1, TokenSize: 1, Capacity: data.UnitCapacity()}
	w, err := sim.NewSummoningWorld(1, f.live.world.Bounds(), sim.ModeCanonical, sim.Terrain{}, actors, nil, sim.Relations{}, nil, nil,
		mapload.SpellRules(f.Table), ghost)
	if err != nil {
		t.Fatal(err)
	}
	// A mission start gives its World the session head and the Player's Diary,
	// as LOAD gives them to a file without them.
	w.ConstructSessionHead()
	w.SetSavedDiaries([]sim.SavedDiary{{Owner: sim.SavedDiaryOwner{Player: true}, Length: w.DiaryRows()}})
	f.live.world, f.live.mission.state.World = insertFixtureRuntimeIDs(w), w
	return f
}

// raiseSAVBody is a body of the fixture's unit kind on 14,14.
func raiseSAVBody(id sim.EntityID, decay sim.DecayStage, hp int32, dwell uint16) sim.Entity {
	return sim.Entity{ID: id, X: 14, Y: 14, HP: hp, MaxHP: 50, Class: 35, TypeID: 0x41, Owner: 3, Decay: decay, Dwell: dwell, DyingTime: 200}
}

// raiseSAVCold SAVEs the live World and cold LOADs it, failing unless the
// World hash and the dead list are kept.
func raiseSAVCold(t *testing.T, f *FrontEnd, label string) *FrontEnd {
	t.Helper()
	snapshot, _, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(snapshot, label)
	if err != nil {
		t.Fatal(err)
	}
	cold := currentPoolFixtureFront(t, 91, 92)
	cold.Table, cold.Humans = f.Table, f.Humans
	opener, town, err := cold.RestoreOriginal(raw)
	if err == nil && !town {
		err = cold.App(label).OpenMission(opener)
	}
	if err != nil || town {
		t.Fatal(label, "cold LOAD", town, err)
	}
	w, c := f.live.world, cold.live.world
	if c.Hash() != w.Hash() || !reflect.DeepEqual(c.DeadList(), w.DeadList()) {
		currentMenuWorldDiagnostics(t, w, c)
		t.Fatalf("%s: SAVE/LOAD changed the World: dead list %v, want %v", label, c.DeadList(), w.DeadList())
	}
	return cold
}

// raiseSAVCast casts Control Spirit from mage 100 at target until body
// consumed holds stage 5.
func raiseSAVCast(t *testing.T, w *sim.World, target, consumed sim.EntityID) {
	t.Helper()
	sim.Step(w, []sim.Command{sim.Cast(100, target, 25)})
	for range 256 {
		for _, r := range w.CurrentTerminalActors() {
			if r.ID == consumed && r.Stage == 5 {
				return
			}
		}
		sim.Step(w, nil)
	}
	t.Fatalf("body %d was not consumed: refusal %q", consumed, w.BookSpellRefusal(100, target, 25))
}

// The dead list's teardown order crosses SAVE and a cold LOAD, the raise
// takes its first body on the cell, and the raised World crosses again.
func TestFirstGameRaiseDeadListCrossesSAVE(t *testing.T) {
	f := raiseSAVFront(t, raiseSAVBody(101, sim.DecayFallen, -15, 4), raiseSAVBody(102, sim.DecayFallen, -15, 2))
	for range 6 {
		sim.Step(f.live.world, nil)
	}
	if got := f.live.world.DeadList(); !reflect.DeepEqual(got, []sim.EntityID{102, 101}) {
		t.Fatalf("dead list %v, want [102 101]", got)
	}
	cold := raiseSAVCold(t, f, "two teardowns")
	w := cold.live.world
	raiseSAVCast(t, w, 101, 102)
	if _, kept := w.Entity(101); !kept {
		t.Fatal("the target body was consumed, want the dead list's first")
	}
	raised := false
	for _, e := range w.Entities() {
		raised = raised || e.Alive() && e.X == 14 && e.Y == 14
	}
	if !raised {
		t.Fatal("nothing was raised on the corpse's cell")
	}
	raiseSAVCold(t, cold, "raised")
}

// A living ground actor on the corpse's cell refuses the placement: the
// corpse is consumed, nothing is raised, and the World crosses SAVE.
func TestFirstGameFailedRaiseCrossesSAVE(t *testing.T) {
	blocker := sim.Entity{ID: 103, X: 14, Y: 14, HP: 30, MaxHP: 30, Class: 35, TypeID: 0x41, Owner: 3, Speed: 10}
	f := raiseSAVFront(t, raiseSAVBody(101, sim.DecayBones, -12, 0), blocker)
	before := len(f.live.world.Entities())
	raiseSAVCast(t, f.live.world, 101, 101)
	if got := len(f.live.world.Entities()); got != before-1 {
		t.Fatalf("actors %d, want %d: the corpse gone and nothing raised", got, before-1)
	}
	raiseSAVCold(t, f, "refused raise")
}

// An original SAV restores a torn-down body as a dead record with no actor
// binding. Its dead-actor root names it by the record's class and Identity,
// so the LOAD ranks the bodies in root order, as a cold LOAD of the engine's
// resave does (SAV-DOC-053, MAGIC-539).
func TestOriginalLoadRanksDeadRecordBodiesInRootOrder(t *testing.T) {
	var actors []sim.Entity
	var batch []sim.OriginalDeadActor
	doc := &sav.DocumentData{}
	for i, id := range []sim.EntityID{11, 12, 13} {
		key := 0x900 + uint32(id)
		actors = append(actors, sim.Entity{ID: id, MapUnitID: uint16(id), X: int32(i), Y: 1, HP: 20, MaxHP: 20, Class: 35,
			TypeID: 0x41, Owner: 3, Capacity: data.UnitCapacity(), TokenSize: 1})
		batch = append(batch, sim.OriginalDeadActor{ID: id, Source: sim.OriginalDeadSource{Identity: key, ArchiveIndex: uint16(id),
			MapUnitID: uint16(id), Class: 1, State: sim.DeadActorState{RuntimeID: 50 + uint32(id), Cell: 0x0100 | uint16(i),
				FineX: 128, FineY: 128, Stage: 2, HP: -40}}})
		doc.Objects = append(doc.Objects, sav.DocumentRecordData{Class: "Unit", Values: []sav.DocumentValueData{{Name: "Identity", Value: key}}})
	}
	w, err := sim.NewWorld(1, sim.Bounds{Width: 8, Height: 8}, sim.ModeCanonical, make([]byte, 64), actors)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.ImportOriginalDeadActors(batch); err != nil {
		t.Fatal(err)
	}
	doc.DeadActors = []uint16{3, 1, 2}
	importSavedDeadList(w, &SnapshotSAVDocument{Document: doc})
	if got := w.DeadList(); !reflect.DeepEqual(got, []sim.EntityID{13, 11, 12}) {
		t.Fatalf("dead list %v, want the root order [13 11 12]", got)
	}
}
