package game

import (
	"bytes"
	"encoding/binary"
	"maps"
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// secondHeroSlot is the hero's entry in secondActorKeys.
const secondHeroSlot = ^uint32(0)

// secondActorKeys is each Unit and Human record of doc with a +8, and the
// hero, by its +8, with its +4 and whether the hero's Player owns it.
func secondActorKeys(t *testing.T, doc sav.DocumentData) (keys map[uint32]uint32, heroOwned map[uint32]bool) {
	t.Helper()
	hero, err := secondTownHeroRecord(doc)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := savedStructureValue(&doc.Objects[hero-1], "Reference")
	if err != nil {
		t.Fatal(err)
	}
	keys, heroOwned = map[uint32]uint32{}, map[uint32]bool{}
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if r.Class != "Unit" && r.Class != "Human" {
			continue
		}
		id, _ := savedStructureValue(r, "T08")
		key, err := savedStructureValue(r, "RuntimeID")
		if err != nil {
			t.Fatal(err)
		}
		ref, _ := savedStructureValue(r, "Reference")
		if archiveIndex(i+1) == hero {
			id = secondHeroSlot
		} else if id == 0 {
			continue
		}
		keys[id], heroOwned[id] = key, ref == owner
	}
	return keys, heroOwned
}

// checkSecondMapActorKeys: every actor of raw's records that the map placed,
// whoever owns it, holds +4 = 0x6000 plus its map id, and the hero holds a
// key below 0x6000.
func checkSecondMapActorKeys(t *testing.T, name string, raw []byte, placed []uint16) {
	t.Helper()
	keys, heroOwned := secondActorKeys(t, checkSecondMissionFile(t, raw, 10))
	if key := keys[secondHeroSlot]; key == 0 || key >= 0x6000 || !heroOwned[secondHeroSlot] {
		t.Fatalf("%s: the hero holds +4 = %d", name, key)
	}
	for _, id := range placed {
		if got := keys[uint32(id)]; got != 0x6000+uint32(id) {
			t.Errorf("%s: the actor of map id %d holds +4 = %d, want %d", name, id, got, 0x6000+uint32(id))
		}
	}
}

// secondPlacedKeys is the World's key of each actor the map placed.
func secondPlacedKeys(w *sim.World) map[uint16]uint32 {
	out := map[uint16]uint32{}
	for _, e := range w.Entities() {
		if e.MapUnitID != 0 {
			out[e.MapUnitID] = e.SourceBinding.RuntimeID
		}
	}
	return out
}

// olderSecondMissionFile is raw as an older engine wrote it: its engine
// document holds an allocator's id where a map-placed object holds its map
// id's, 100 for ours, and names the object by that id in the selection. It
// answers the file, the older engine document and the document LOAD makes of
// it, in which the hero's Player's actor ours keeps his 100.
func olderSecondMissionFile(t *testing.T, raw []byte, ours uint16, selected ...uint32) (file, older, current []byte) {
	t.Helper()
	pack := func(doc sav.DocumentData, selection []uint32) []byte {
		t.Helper()
		var leaf []byte
		for _, id := range selection {
			leaf = binary.LittleEndian.AppendUint32(leaf, id)
		}
		n, err := patchStateLeaf(doc.State.RootKind, doc.State.DirectoryRecords, doc.State.ValueRecords, "/Objects/Selection", func(v *sav.CityStateValueData) error {
			v.Bytes = leaf
			return nil
		})
		if err != nil || n != 1 {
			t.Fatalf("the engine document holds %d selections: %v", n, err)
		}
		a, err := readCurrentActions(&doc)
		if err != nil {
			t.Fatal(err)
		}
		if err := anchorGeneratedRecords(&doc, a); err != nil {
			t.Fatal(err)
		}
		out, err := sav.EncodeDocumentData(doc)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	lowered := engineSaveDocument(t, raw)
	for i := range lowered.Objects {
		if id, err := savedStructureValue(&lowered.Objects[i], "RuntimeID"); err == nil && id == 0x6000+uint32(ours) {
			mustSetValue(&lowered.Objects[i], "RuntimeID", 100)
		}
	}
	current = pack(lowered, selected)
	doc, next, was := engineSaveDocument(t, raw), uint32(100), map[uint32]uint32{}
	for i := range doc.Objects {
		r := &doc.Objects[i]
		id, err := savedStructureValue(r, "RuntimeID")
		if err != nil || id < 0x6000 || id > 0xffff {
			continue
		}
		next++
		was[id] = next
		if id == 0x6000+uint32(ours) {
			was[id] = 100
		}
		if err := savedStructureSetValue(r, "RuntimeID", was[id]); err != nil {
			t.Fatal(err)
		}
	}
	if len(was) == 0 {
		t.Fatal("the engine document holds no map-placed object")
	}
	old := slices.Clone(selected)
	for i, id := range old {
		if to, found := was[id]; found {
			old[i] = to
		}
	}
	older = pack(doc, old)
	native, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	if native, err = sav.StoreEngineDocument(native, older); err != nil {
		t.Fatal(err)
	}
	if file, err = sav.EncodeDocumentData(asOlderBuild(native)); err != nil {
		t.Fatal(err)
	}
	return file, older, current
}

// A second-game mission gives each creature and person the map placed 0x6000
// plus its map id, whoever owns it, and keeps the low ids for the hero and
// for what is made later (R2-ENGINE-950). The World, the SAVE's records, its
// engine document and the LOAD hold one id, and a LOAD of the records alone
// the same. An older engine's file, whose objects hold the allocator's ids,
// LOADs with the map's, and its selection still names them. An Outpost's
// returned unit takes its map id's again. Fails while a map-placed actor or
// a returned one takes the allocator's id.
func TestSecondMissionKeysMapActorsByMapIDFromEntryThroughSaveAndLoad(t *testing.T) {
	c := secondMageMission()
	ours := uint16(secondMagePlain)
	for i := range c.units {
		if c.units[i].UnitID == ours {
			c.units[i].Owner = sim.SelfSlot
		}
	}
	f, app, screen, _ := secondBagFrontOf(t, nil, c)
	secondMageItems(f)
	secondBagEnter(t, f, app, screen)
	before := secondPlacedKeys(f.live.world)
	placed := slices.Sorted(maps.Keys(before))
	if len(placed) != 6 {
		t.Fatalf("the World holds placed actors %v, want the two knights and four creatures", placed)
	}
	for id, key := range before {
		if key != 0x6000+uint32(id) {
			t.Errorf("the World's actor of map id %d holds %d, want %d", id, key, 0x6000+uint32(id))
		}
	}
	want := uint32(len(f.live.mission.ids)) + 1
	if next := f.live.world.NextRuntimeID(); next != want {
		t.Fatalf("the next created unit takes id %d, want %d behind the party", next, want)
	}
	raw := secondPageSave(t, f, app)
	checkSecondMapActorKeys(t, "the SAVE", raw, placed)
	engine, heroOwned := secondActorKeys(t, engineSaveDocument(t, raw))
	if engine[secondHeroSlot] != 1 || !heroOwned[uint32(ours)] {
		t.Fatalf("the hero holds %d; his Player owns the actor of map id %d: %v", engine[secondHeroSlot], ours, heroOwned[uint32(ours)])
	}
	check := func(name string, raw []byte, before map[uint16]uint32) {
		t.Helper()
		loaded, loadedApp := secondMageLoad(t, raw)
		if got := secondPlacedKeys(loaded.live.world); !maps.Equal(got, before) {
			t.Fatalf("%s holds ids %v, want %v", name, got, before)
		}
		if next := loaded.live.world.NextRuntimeID(); next != want {
			t.Fatalf("%s gives the next created unit id %d, want %d", name, next, want)
		}
		saved, _ := secondActorKeys(t, checkSecondMissionFile(t, secondPageSave(t, loaded, loadedApp), 10))
		for id, key := range before {
			if saved[uint32(id)] != key {
				t.Errorf("%s's SAVE holds %d for map id %d, want %d", name, saved[uint32(id)], id, key)
			}
		}
	}
	check("the LOAD", raw, before)
	check("the records' LOAD", secondRecordsAlone(t, raw), before)

	file, older, current := olderSecondMissionFile(t, raw, ours, 1, 0x6000+secondMageNecro)
	if got, err := repairLoadedEquipmentRows(older, 0x6000, nil, false); err != nil || !bytes.Equal(got, current) {
		t.Fatalf("the older document is not the current one after LOAD's ids: %v", err)
	}
	if got, err := repairLoadedEquipmentRows(current, 0x6000, nil, false); err != nil || !bytes.Equal(got, current) {
		t.Fatalf("LOAD changes a current document: %v", err)
	}
	if got, err := repairLoadedEquipmentRows(older, 0, nil, false); err != nil || !bytes.Equal(got, older) {
		t.Fatalf("a game without map ids changes a document: %v", err)
	}
	aged := maps.Clone(before)
	aged[ours] = 100
	check("the older file's LOAD", file, aged)

	// A companion given to another Player keeps his low id: the file holds
	// other units under their map ids.
	given := engineSaveDocument(t, raw)
	for i := range given.Objects {
		if id, err := savedStructureValue(&given.Objects[i], "RuntimeID"); err == nil && id == 0x6000+secondMageUrd {
			mustSetValue(&given.Objects[i], "RuntimeID", 2)
		}
	}
	companion, err := sav.EncodeDocumentData(given)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := repairLoadedEquipmentRows(companion, 0x6000, nil, false); err != nil || !bytes.Equal(got, companion) {
		t.Fatalf("LOAD changes a given-away companion's id: %v", err)
	}

	// The knights' Outpost brings them back under the ids of their map ids
	// (R2-ENGINE-5051).
	w := f.live.world
	w.DeclareOutposts(sim.OutpostMap{Runs: true, Entries: []sim.OutpostEntry{{Group: 5, Percent: 1}}})
	knights := map[sim.EntityID]uint16{}
	for _, e := range w.Entities() {
		if e.MapUnitID == 7 || e.MapUnitID == 8 {
			knights[e.ID] = e.MapUnitID
			if err := w.HeadlessKill(e.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	back := 0
	for step := 0; step < 20000 && back != len(knights); step++ {
		sim.Step(w, nil)
		back = 0
		for id := range knights {
			if e, ok := w.Entity(id); ok && e.Alive() {
				back++
			}
		}
	}
	if len(knights) != 2 || back != 2 {
		t.Fatalf("%d of %d knights came back", back, len(knights))
	}
	for id, mapID := range knights {
		if e, _ := w.Entity(id); e.MapUnitID != mapID || e.SourceBinding.RuntimeID != 0x6000+uint32(mapID) {
			t.Errorf("the returned knight of map id %d holds map id %d and id %d", mapID, e.MapUnitID, e.SourceBinding.RuntimeID)
		}
	}
}
