package game

import (
	"encoding/json"
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// currentRuntimeSavedWords maps each bound actor to the runtime id its written
// record holds.
func currentRuntimeSavedWords(t *testing.T, raw []byte) map[sim.EntityID]uint32 {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	actions, err := readCurrentActions(&doc)
	if err != nil || actions == nil {
		t.Fatal(err)
	}
	out := map[sim.EntityID]uint32{}
	for _, b := range actions.Bindings {
		if b.Structure || b.Missing {
			continue
		}
		wire, err := savedStructureValue(&doc.Objects[b.Object-1], "RuntimeID")
		if err != nil {
			t.Fatal(err)
		}
		out[b.ID] = wire
	}
	return out
}

// savedRuntimeOrphans is the orphan list a written file states, nil for none.
func savedRuntimeOrphans(t *testing.T, raw []byte) *[]uint16 {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	actions, err := readCurrentActions(&doc)
	if err != nil || actions == nil {
		t.Fatal("no current actions", err)
	}
	return actions.RuntimeOrphans
}

// LOAD leaves the allocator as the file's own replay gives it (SAV-1371): the
// fixture's Sack constructor takes a bit no object carries, so the lowest
// clear bit is the replay's, not the owners'. Its SAVE states no orphans and
// loads to the same bits. With the Sack taken the constructor's bit stays while
// the file's replay lacks it, so that SAVE states the orphans.
func TestCurrentRuntimeLoadReplaysTheSavedIDs(t *testing.T) {
	f, _, doc := sackObjectsOpen(t, nil)
	raw, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	records, err := runtimeIDFileRecords(mustOpenSAV(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	marks, next := runtimeIDFileReplay(records)
	w := f.live.world
	if got := w.RuntimeIDMarks(); !slices.Equal(got, marks) || w.NextRuntimeID() != next {
		t.Fatalf("LOAD marks %v next %d, the file's replay %v next %d", got, w.NextRuntimeID(), marks, next)
	}
	owned := map[uint16]bool{0: true}
	for _, r := range records {
		if runtimeIDOwnerClasses[r.class] {
			owned[uint16(r.id)] = true
		}
	}
	if len(owned) == len(marks) {
		t.Fatal("the fixture's replay marks no bit beyond its owners")
	}
	saved := currentRuntimeSave(t, f)
	if stated := savedRuntimeOrphans(t, saved); stated != nil {
		t.Fatalf("SAVE states RuntimeOrphans %v beside a replay that gives them", *stated)
	}
	cold, err := loadOriginalFront(cellStateFront(t), saved)
	if err != nil {
		t.Fatal(err)
	}
	if got := cold.live.world.RuntimeIDMarks(); !slices.Equal(got, marks) || cold.live.world.NextRuntimeID() != next {
		t.Fatalf("cold LOAD marks %v, want %v", got, marks)
	}
	f.live.tick()
	if err := w.TakeSack(newGroupActors(t, w)[newGroupA].ID, 15, 16); err != nil || len(w.Sacks()) != 0 {
		t.Fatalf("the Sack is not taken: %v", err)
	}
	saved, orphans := currentRuntimeSave(t, f), w.RuntimeOrphans()
	if stated := savedRuntimeOrphans(t, saved); stated == nil || len(orphans) == 0 || !slices.Equal(*stated, orphans) {
		t.Fatalf("SAVE without the Sack states RuntimeOrphans %v, want %v", stated, orphans)
	}
	cold, err = loadOriginalFront(cellStateFront(t), saved)
	if err != nil {
		t.Fatal(err)
	}
	if got := cold.live.world.RuntimeIDMarks(); !slices.Equal(got, w.RuntimeIDMarks()) || cold.live.world.NextRuntimeID() != w.NextRuntimeID() {
		t.Fatalf("cold LOAD without the Sack marks %v, want %v", got, w.RuntimeIDMarks())
	}
}

// A vanished body carries no runtime id, and its Sack's constructor would take
// the freed one at LOAD, so the save states the World's empty orphan list and
// loading continues with the same hash and next runtime id; a file without the
// field still opens.
func TestAGameGoesOnTheSameAfterABodyHasVanished(t *testing.T) {
	r := livePractice(t)
	front := func() *FrontEnd { return livePracticeFront(t, r) }
	f := front()
	party := f.ChargenParty(ui.ChargenResult{Name: "First", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
	second := f.ChargenParty(ui.ChargenResult{Name: "Second", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
	second[0].ID = "second"
	party = append(party, second...)
	if err := f.App("vanished body").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
		t.Fatal(err)
	}
	w := f.live.world
	ids := f.live.mission.ids
	if len(ids) < 2 {
		t.Fatalf("mission opened with ids %v", ids)
	}
	body, ok := w.Entity(ids[1])
	if !ok {
		t.Fatalf("second hero %d missing", ids[1])
	}
	vanished := body.SourceBinding.RuntimeID
	if vanished == 0 {
		t.Fatalf("second hero %d carries no runtime id", ids[1])
	}
	sim.Step(w, []sim.Command{sim.Damage(ids[1], body.HP+60)})
	steps := 0
	for ; steps < 20000; steps++ {
		if _, ok := w.Entity(ids[1]); !ok {
			break
		}
		sim.Step(w, nil)
	}
	if _, ok := w.Entity(ids[1]); ok {
		t.Fatalf("body %d still stands after %d steps; RuntimeOrphans %v, vanished body %d", ids[1], steps, w.RuntimeOrphans(), vanished)
	}
	raw, doc, _ := saveCurrentEffect(t, f)
	if len(doc.DeadActors) == 0 {
		t.Fatalf("SAVE wrote no dead body record; RuntimeID absent, vanished body %d", vanished)
	}
	for _, index := range doc.DeadActors {
		id, err := savedStructureValue(&doc.Objects[index-1], "RuntimeID")
		if err != nil || id != 0 {
			t.Fatalf("dead body record %d RuntimeID reads %d (%v), want 0; vanished body %d", index, id, err, vanished)
		}
	}
	cold := front()
	open, town, err := cold.RestoreOriginal(raw)
	if err != nil || town {
		t.Fatalf("LOAD: town=%v err=%v; RuntimeOrphans %v, vanished body %d", town, err, w.RuntimeOrphans(), vanished)
	}
	if err := cold.App("Load").OpenMission(open); err != nil {
		t.Fatalf("loaded mission: %v; RuntimeOrphans %v, vanished body %d", err, w.RuntimeOrphans(), vanished)
	}
	loaded := cold.live.world
	if w.Hash() != loaded.Hash() {
		t.Fatalf("after LOAD: hashes %#x against %#x; RuntimeOrphans %v against %v, vanished body %d", w.Hash(), loaded.Hash(), w.RuntimeOrphans(), loaded.RuntimeOrphans(), vanished)
	}
	if w.NextRuntimeID() != loaded.NextRuntimeID() {
		t.Fatalf("after LOAD: next runtime ids %d against %d; RuntimeOrphans %v against %v, vanished body %d", w.NextRuntimeID(), loaded.NextRuntimeID(), w.RuntimeOrphans(), loaded.RuntimeOrphans(), vanished)
	}
	for range 64 {
		sim.Step(w, nil)
		sim.Step(loaded, nil)
	}
	if w.Hash() != loaded.Hash() {
		t.Fatalf("after 64 steps: hashes %#x against %#x; RuntimeOrphans %v against %v, vanished body %d", w.Hash(), loaded.Hash(), w.RuntimeOrphans(), loaded.RuntimeOrphans(), vanished)
	}
	actions, err := readCurrentActions(&doc)
	if err != nil || actions == nil {
		t.Fatalf("read saved RuntimeOrphans: %v, vanished body %d", err, vanished)
	}
	if actions.RuntimeOrphans == nil {
		t.Fatalf("SAVE stated no RuntimeOrphans; %d Sacks, vanished body %d", len(w.Sacks()), vanished)
	}
	actions.RuntimeOrphans = nil
	payload, err := json.Marshal(actions)
	if err != nil {
		t.Fatal(err)
	}
	if err := sav.SetNativeActions(&doc.State, payload); err != nil {
		t.Fatal(err)
	}
	without, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	older := front()
	open, town, err = older.RestoreOriginal(without)
	if err != nil || town {
		t.Fatalf("older save without RuntimeOrphans: town=%v err=%v, vanished body %d", town, err, vanished)
	}
	if err := older.App("Load older").OpenMission(open); err != nil {
		t.Fatalf("older save without RuntimeOrphans did not open: %v, vanished body %d", err, vanished)
	}
}

// The word a SAVE writes for an actor is the id its World object carries: a
// live change of that id moves the word, and ids the World repeats are
// written repeated, not renumbered (SAV-1371, DIV-2504).
func TestCurrentRuntimeSaveWritesTheWorldID(t *testing.T) {
	for _, test := range []struct {
		name   string
		loaded [3]uint32
		live   []sim.ActorRuntimeIDLoad
	}{
		{"repeated as loaded", [3]uint32{77, 77, 77}, nil},
		{"live change", [3]uint32{71, 72, 73}, []sim.ActorRuntimeIDLoad{{Entity: 1, Saved: 60123}}},
		{"live repeat", [3]uint32{71, 72, 73}, []sim.ActorRuntimeIDLoad{{Entity: 1, Saved: 73}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := currentRuntimeFront(t, test.loaded)
			f.live.world.RestoreActorRuntimeIDs(test.live)
			words := currentRuntimeSavedWords(t, currentRuntimeSave(t, f))
			if len(words) == 0 {
				t.Fatal("SAVE bound no actor")
			}
			for id, word := range words {
				e, live := f.live.world.Entity(id)
				if !live || word != e.SourceBinding.RuntimeID {
					t.Fatalf("actor %d written %d, World %d", id, word, e.SourceBinding.RuntimeID)
				}
			}
			for _, change := range test.live {
				if words[change.Entity] != change.Saved {
					t.Fatalf("actor %d written %d after the World took %d", change.Entity, words[change.Entity], change.Saved)
				}
			}
		})
	}
}
