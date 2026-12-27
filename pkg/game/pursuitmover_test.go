package game

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// pursuitMoverFront opens a mission whose unit 1 pursues the living enemy 2
// across open ground, with the search held.
func pursuitMoverFront(t *testing.T) *FrontEnd {
	t.Helper()
	return pursuitMoverFrontImporting(t, importNone)
}

// pursuitMoverFrontImporting is pursuitMoverFront with the motion an original
// LOAD imports given before the order or after the search is held.
func pursuitMoverFrontImporting(t *testing.T, importAt int) *FrontEnd {
	t.Helper()
	f := currentPoolFixtureFront(t, 91, 92)
	if err := f.App("pursuit mover SAV").OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	actors := []sim.Entity{
		{ID: 1, Owner: sim.SelfSlot, X: 4, Y: 10, HP: 100, MaxHP: 100, Reach: 1, ScanRange: 8, Facing: 64},
		{ID: 2, Owner: 2, X: 20, Y: 12, HP: 100, MaxHP: 100, Reach: 1, ScanRange: 8, Facing: 192},
	}
	for i := range actors {
		actors[i].TokenSize, actors[i].TypeID, actors[i].Speed = 1, 1, 30
		actors[i].HealthRegenPeriod, actors[i].ManaRegenPeriod, actors[i].Capacity = 1, 1, data.UnitCapacity()
		if importAt != importNone {
			actors[i].SourceBinding = sim.SourceBinding{Class: sim.GeneratedUnitBinding, Identity: 7001 + uint32(i), RuntimeID: 8001 + uint32(i), TokenRow: 1, TypeID: 1}
			source := currentActorSource(actors[i], sim.SourceActor{})
			// A fighter: a player's mage of reach 1 holds an attack order and
			// does not walk (AI-462, AI-678).
			source.Fighter, source.HasSpellbook, source.HasOwner, source.ManaReservePercent = true, true, true, 95
			actors[i].ActorLoad = sim.ActorLoad{Present: true, Source: source}
		}
	}
	var rel sim.Relations
	rel.Set(sim.SelfSlot, 2, 1)
	rel.Set(2, sim.SelfSlot, 2)
	w, err := sim.NewRelatedWorld(1, f.live.world.Bounds(), sim.ModeCanonical, sim.Terrain{}, actors, nil, rel)
	if importAt != importNone {
		w, err = sim.NewStockedSpelledWorld(1, f.live.world.Bounds(), sim.ModeCanonical, sim.Terrain{}, actors, nil, rel, nil, nil, mapload.SpellRules(f.Table))
	}
	if err != nil {
		t.Fatal(err)
	}
	startFixtureWorld(t, f, w)
	if importAt != importNone {
		manifest := &SnapshotActorManifest{Version: actorManifestVersion}
		for _, e := range actors {
			manifest.Actors = append(manifest.Actors, SnapshotActor{ID: e.ID})
		}
		f.live.mission.state.ActorManifest = manifest
		importPursuitMotion(t, w, importAt == importAdopted)
	}
	if importAt != importAdopted {
		sim.Step(w, []sim.Command{sim.Attack(1, 2)})
	}
	for tick := 0; tick < 6; tick++ {
		sim.Step(w, nil)
	}
	if e := pursuitMoverActor(t, w, 1); !e.Pursuit.Held || e.Pursuit.Victim != 2 {
		t.Fatalf("set-up: pursuit %+v", e.Pursuit)
	}
	return f
}

const (
	importNone = iota
	importOrdered
	importAdopted
)

// importPursuitMotion gives every actor of w the motion an original LOAD
// imports, current and carrying the mover this build projects for it. With
// adopted, actor 1's mover also holds a search for actor 2, which the load
// adopts as the identity map names it.
func importPursuitMotion(t *testing.T, w *sim.World, adopted bool) {
	t.Helper()
	var motions []sim.SavedActorMotion
	for _, e := range w.Entities() {
		m, err := w.ProjectMotion(e, sim.SavedActorMotion{Entity: e.ID}, true)
		if err != nil {
			t.Fatal(err)
		}
		if adopted && e.ID == 1 {
			binary.LittleEndian.PutUint32(m.Mover[0x7c:], 0x5002)
			binary.LittleEndian.PutUint16(m.Mover[0x8a:], 7)
			binary.LittleEndian.PutUint16(m.Mover[0x76:], 7|10<<8)
			binary.LittleEndian.PutUint16(m.Mover[0x8c:], 14|10<<8)
			m.Mover[0x09] = 2
		}
		motions = append(motions, m)
	}
	if err := w.ImportOriginalActorMotions(motions, nil, nil); err != nil {
		t.Fatal(err)
	}
	if adopted {
		w.ImportOriginalPursuits(map[sim.EntityID]sim.EntityID{1: 2})
	}
}

func pursuitMoverActor(t *testing.T, w *sim.World, id sim.EntityID) sim.Entity {
	t.Helper()
	e, ok := w.Entity(id)
	if !ok {
		t.Fatalf("no actor %d", id)
	}
	return e
}

// pursuitMoverObject is the document object a loaded front binds actor id to.
func pursuitMoverObject(t *testing.T, f *FrontEnd, id sim.EntityID) archiveIndex {
	t.Helper()
	for _, a := range f.live.mission.state.savedDocument.Actors {
		if a.EntityID == id && !a.Retired {
			return a.ObjectIndex
		}
	}
	t.Fatalf("actor %d has no document object", id)
	return 0
}

// SAVE writes the seven pursuit fields into the mover bytes and the action
// supplement no longer carries the search; LOAD reads them back and the
// pursuit continues as the uninterrupted world does (SAV-1465).
func TestCurrentSAVCarriesThePursuitSearchInTheMover(t *testing.T) {
	f := pursuitMoverFront(t)
	w := f.live.world
	want := pursuitMoverActor(t, w, 1)
	raw, doc, actions := saveCurrentEffect(t, f)
	for _, a := range actions.Actions.Actors {
		if a.Pursuit != nil {
			t.Fatalf("actor %d: the action supplement carries the search", a.Entity)
		}
	}
	cold := openCurrentEffectSave(t, f, raw)
	if got := pursuitMoverActor(t, cold.live.world, 1); got.Pursuit != want.Pursuit {
		t.Fatalf("loaded search %+v, want %+v", got.Pursuit, want.Pursuit)
	}
	victim, err := savedStructureValue(&doc.Objects[pursuitMoverObject(t, cold, 2)-1], "Identity")
	if err != nil {
		t.Fatal(err)
	}
	m, err := savedMotionRaw(&doc.Objects[pursuitMoverObject(t, cold, 1)-1], "U154", sim.MoverLen)
	if err != nil {
		t.Fatal(err)
	}
	p := want.Pursuit
	end, aim := uint16(p.EndX)|uint16(p.EndY)<<8, uint16(p.AimX)|uint16(p.AimY)<<8
	if binary.LittleEndian.Uint32(m[0x7c:]) != victim || binary.LittleEndian.Uint16(m[0x8a:]) != p.Count ||
		binary.LittleEndian.Uint16(m[0x8c:]) != aim || binary.LittleEndian.Uint16(m[0x74:]) != aim ||
		binary.LittleEndian.Uint16(m[0x76:]) != end || m[0x09] != p.Passes || m[0x78] != want.Walk.Age {
		t.Fatalf("mover % x, search %+v, age %d, victim key %#x", m[0x70:0x90], p, want.Walk.Age, victim)
	}
	assertCurrentWorldEqual(t, w, cold.live.world, "pursuit mover cold LOAD")
	for tick := 0; tick < 48; tick++ {
		sim.Step(w, nil)
		sim.Step(cold.live.world, nil)
		a, b := pursuitMoverActor(t, w, 1), pursuitMoverActor(t, cold.live.world, 1)
		if a.X != b.X || a.Y != b.Y || w.Hash() != cold.live.world.Hash() {
			t.Fatalf("tick %d: loaded pursuer at %d,%d, uninterrupted at %d,%d", tick, b.X, b.Y, a.X, a.Y)
		}
	}
}

// A key the identity map holds maps to its actor; a key it lacks adopts no
// search (SAV-1465).
func TestLoadMapsThePursuitKeyOnAHitAndKeepsItOnAMiss(t *testing.T) {
	f := pursuitMoverFront(t)
	raw, doc, _ := saveCurrentEffect(t, f)
	hit := openCurrentEffectSave(t, f, raw)
	if p := pursuitMoverActor(t, hit.live.world, 1).Pursuit; !p.Held || p.Victim != 2 {
		t.Fatalf("hit: search %+v", p)
	}
	mover, err := savedMotionRaw(&doc.Objects[pursuitMoverObject(t, hit, 1)-1], "U154", sim.MoverLen)
	if err != nil {
		t.Fatal(err)
	}
	const missed = 0xfffffff0
	binary.LittleEndian.PutUint32(mover[0x7c:], missed)
	patched, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	miss := openCurrentEffectSave(t, f, patched)
	if p := pursuitMoverActor(t, miss.live.world, 1).Pursuit; p != (sim.PursuitSearch{}) {
		t.Fatalf("miss: search %+v", p)
	}
}

// An actor whose stage, actor +0x13c, is nonzero keeps its saved key
// unmapped (SAV-1465, SAV-1406).
func TestLoadLeavesThePursuitKeyOfANonzeroStage(t *testing.T) {
	f := pursuitMoverFront(t)
	raw, doc, _ := saveCurrentEffect(t, f)
	cold := openCurrentEffectSave(t, f, raw)
	record := &doc.Objects[pursuitMoverObject(t, cold, 1)-1]
	motion, err := readSavedActorMotion(record, 1)
	if err != nil {
		t.Fatal(err)
	}
	key, mapped := savedPursuitKey(record, motion)
	if key == 0 || !mapped {
		t.Fatalf("stage zero: key %#x mapped %v", key, mapped)
	}
	savedObjectSetValue(record, "Stage", 1)
	if got, mapped := savedPursuitKey(record, motion); got != key || mapped {
		t.Fatalf("stage one: key %#x mapped %v", got, mapped)
	}
}

// A World holding the motion an original LOAD imports keeps its search through
// SAVE and LOAD, whether a native order superseded the motion or it is still
// current (SAV-1465).
func TestSearchSurvivesSAVEAndLOADOfImportedMotion(t *testing.T) {
	for _, tc := range []struct {
		name     string
		importAt int
		issue    bool
	}{{"order after import", importOrdered, true}, {"motion still current", importAdopted, false}} {
		t.Run(tc.name, func(t *testing.T) {
			f := pursuitMoverFrontImporting(t, tc.importAt)
			w := f.live.world
			if got := len(w.SavedActorMotionIssues()) != 0; got != tc.issue {
				t.Fatalf("set-up: motion issues %v", w.SavedActorMotionIssues())
			}
			want := pursuitMoverActor(t, w, 1).Pursuit
			raw, _, _ := saveCurrentEffect(t, f)
			cold := openCurrentEffectSave(t, f, raw)
			if got := pursuitMoverActor(t, cold.live.world, 1).Pursuit; got != want {
				t.Fatalf("loaded search %+v, want %+v", got, want)
			}
			// The fixture World differs from its LOAD in fields no pursuit
			// reads (script, diary, visitors), so every actor is compared
			// instead of the World hash.
			assertCurrentActorsEqual(t, w, cold.live.world, tc.name)
			for tick := 0; tick < 48; tick++ {
				sim.Step(w, nil)
				sim.Step(cold.live.world, nil)
				assertCurrentActorsEqual(t, w, cold.live.world, tc.name)
			}
		})
	}
}
