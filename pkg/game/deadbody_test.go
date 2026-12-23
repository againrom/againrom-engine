package game

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// deadGraph is a dead actor's record with the objects it owns in place of
// their document indices.
type deadGraph struct {
	Record sav.DocumentRecordData
	Owned  map[string][]deadGraph
}

func deadGraphOf(doc *sav.DocumentData, object uint16) deadGraph {
	g := deadGraph{Record: doc.Objects[object-1], Owned: map[string][]deadGraph{}}
	for _, refs := range g.Record.RefSlots {
		if !slices.Contains([]string{"Effects", "Inventory", "HeldWeapon", "HeldShield", "Worn", "Spells", "WeaponSpell"}, refs.Name) {
			continue
		}
		for _, ref := range refs.Objects {
			if ref == 0 {
				g.Owned[refs.Name] = append(g.Owned[refs.Name], deadGraph{})
			} else {
				g.Owned[refs.Name] = append(g.Owned[refs.Name], deadGraphOf(doc, ref))
			}
		}
	}
	g.Record.RefSlots = nil
	g.Record.Values = slices.Clone(g.Record.Values)
	slices.SortFunc(g.Record.Values, func(a, b sav.DocumentValueData) int { return cmp.Compare(a.Name, b.Name) })
	return g
}

func deadBodySave(t *testing.T, f *FrontEnd) ([]byte, sav.DocumentData) {
	t.Helper()
	snapshot, label, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(snapshot, label)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	return raw, doc
}

// A person, a summoned creature and a Unit with one held weapon die in play
// with a running effect. SAVE writes the record of each with his state, his
// ended effect and the items on the body; LOAD gives the same World and the
// next SAVE the same records and bytes.
func TestDeadActorsCrossSAVEWhole(t *testing.T) {
	f := raiseSAVFront(t)
	w := f.live.world
	template := sim.Entity{HP: 30, MaxHP: 50, Class: 35, TypeID: 0x41, Owner: 3, Speed: 10, TokenSize: 1, DyingTime: 4, Capacity: data.UnitCapacity()}
	person := template
	person.Humanoid, person.TypeID = true, 3
	f.Table.Humans = actorRegistryTable().Humans
	weapon := sim.PlainItem(0x0101)
	weapon.WeightPresent, weapon.Weight = true, 7
	weapon.SourceEquipment = sim.SourceEquipment{Class: sim.SourceWeapon, DefinitionRow: 1, Definition: sim.SourceWeaponDefinition{Present: true, Hands: 1}}
	var ids []sim.EntityID
	for i, actor := range []sim.Entity{person, template, template} {
		var worn [sim.EquipSlots]sim.ItemInstance
		if i == 2 {
			worn[0] = weapon
		}
		id, err := w.CheatSummon(actor, nil, worn, int32(16+2*i), 16)
		if err != nil {
			t.Fatal(err)
		}
		if !w.RestorePotionEffect(id, sim.ActiveEffect{Target: id, Kind: sim.EffectHealthRegeneration, Mode: sim.EffectDuration, Magnitude: 5, Remaining: 60000}) {
			t.Fatal("fixture effect was refused")
		}
		if err := w.HeadlessKill(id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	given := false
	for n := 0; len(w.CurrentTerminalActors()) < len(ids); n++ {
		if e, ok := w.Entity(ids[0]); ok && !given && e.Decay >= sim.DecayBones {
			given = w.CheatAddItem(ids[0], sim.PlainStack(0x0e01, 3))
		}
		if n > 60000 {
			t.Fatal("the bodies did not leave the field")
		}
		sim.Step(w, nil)
	}
	if !given || len(w.ActiveEffects()) != 0 {
		t.Fatal("fixture body took no item or kept a running effect", given, w.ActiveEffects())
	}
	_, doc := deadBodySave(t, f)
	a, err := readCurrentActions(&doc)
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range ids {
		object, _, err := currentTerminalActionObject(&SnapshotSAVDocument{Document: &doc}, a, id)
		if err != nil || object == 0 {
			t.Fatalf("dead actor %d has no record: %v", id, err)
		}
		r := &doc.Objects[object-1]
		stage, _ := savedStructureValue(r, "Stage")
		body := deadRecordReader{doc: &doc}.body(id, object, everyBodyEffect)
		if stage != 5 || len(body.Effects) != 1 || body.Effects[0].Value.Mode != uint8(sim.EffectDuration)|sim.EffectEnded || body.Effects[0].Value.Operand>>16 != 0 {
			t.Fatalf("dead actor %d: stage %d, effects %+v", id, stage, body.Effects)
		}
		if held, packed := body.Worn[0].Code == 0x0101, len(body.Carried) == 1 && body.Carried[0].Count == 3; held != (i == 2) || packed != (i == 0) {
			t.Fatalf("dead actor %d: items %+v %+v", id, body.Worn[0], body.Carried)
		}
	}
	cold := raiseSAVCold(t, f, "three dead")
	if got, want := cold.live.world.DeadBodies(), w.DeadBodies(); len(got) != 3 || !reflect.DeepEqual(got, want) {
		t.Fatalf("LOAD gave bodies %+v, want %+v", got, want)
	}
	// A first LOAD also seats the session's own view state, so the whole files
	// are compared from the second SAVE on.
	second, again := deadBodySave(t, cold)
	if !reflect.DeepEqual(again.Objects, doc.Objects) || !reflect.DeepEqual(again.DeadActors, doc.DeadActors) {
		t.Fatal("second SAVE changed the records")
	}
	third, _ := deadBodySave(t, raiseSAVCold(t, cold, "three dead again"))
	if !bytes.Equal(third, second) {
		t.Fatalf("third SAVE differs: %d bytes, second %d", len(third), len(second))
	}
}

// An original save keeps the record of each dead actor, his items and his
// effects through LOAD and SAVE, on the field or gone from it; after play only
// decayingFields differ. A second SAVE after LOAD writes the same dead again,
// those that died in play too, and LOAD gives the World the same dead.
func TestReleaseOriginalDeadRecordsStayWhole(t *testing.T) {
	root := os.Getenv("AGAINROM_SAVE_CORPUS")
	if root == "" {
		t.Skip("no AGAINROM_SAVE_CORPUS")
	}
	name := os.Getenv("AGAINROM_DEAD_SAVE")
	if name == "" {
		name = "2026-10-07/original-game0011-after-beforekargallas.sav"
	}
	raw, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Skip(err)
	}
	source, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	f := releaseFront(t)
	app, _ := openOriginalSAVApp(t, f, raw, "original-dead.sav")
	helpCloseNotices(t, f, app)
	saved, doc := deadBodySave(t, f)
	t.Logf("%s: SAVE %d bytes, original %d", name, len(saved), len(raw))
	compareDeadRecords(t, "original to SAVE", &doc, &source, nil)

	w := f.live.world
	var killed []sim.EntityID
	for _, e := range w.Entities() {
		if len(killed) < 6 && e.Alive() && !e.Humanoid && e.MapUnitID != 0 && w.HeadlessKill(e.ID) == nil {
			killed = append(killed, e.ID)
		}
	}
	falling := func(id sim.EntityID) bool { e, held := w.Entity(id); return held && e.Decay < sim.DecayBones }
	for n := 0; slices.ContainsFunc(killed, falling); n++ {
		if n > 20000 {
			t.Fatal("a killed creature did not fall")
		}
		sim.Step(w, nil)
	}
	saved, doc = deadBodySave(t, f)
	cold := releaseFront(t)
	app, _ = openOriginalSAVApp(t, cold, saved, "own-dead.sav")
	helpCloseNotices(t, cold, app)
	for _, dead := range []struct {
		name      string
		got, want any
	}{
		{"DeadBodies", cold.live.world.DeadBodies(), w.DeadBodies()},
		{"OriginalDeadActors", cold.live.world.OriginalDeadActors(), w.OriginalDeadActors()},
		{"DeadList", cold.live.world.DeadList(), w.DeadList()},
	} {
		if !reflect.DeepEqual(dead.got, dead.want) {
			currentValueDiagnostics(t, dead.name, reflect.ValueOf(dead.want), reflect.ValueOf(dead.got))
			t.Errorf("LOAD changed %s", dead.name)
		}
	}
	_, again := deadBodySave(t, cold)
	compareDeadRecords(t, "original to SAVE after play", &doc, &source, decayingFields)
	t.Logf("%d creatures killed in play", len(killed))
	compareDeadRecords(t, "SAVE to SAVE after LOAD", &again, &doc, nil)
}

// decayingFields are the fields of a dead record the World itself moves while
// it runs, and why.
var decayingFields = map[string]string{
	"Health":    "a body on the ground loses one health each decay period",
	"Stage":     "the stage is read off that health",
	"RuntimeID": "a body that leaves the field gives its key back",
}

// compareDeadRecords reports each field that differs between the dead records
// of two documents in one line: in how many records, and the first of them.
// moves names the fields that may differ; with it, got may hold more dead.
func compareDeadRecords(t *testing.T, step string, got, want *sav.DocumentData, moves map[string]string) {
	t.Helper()
	written := map[uint32]uint16{}
	for _, object := range got.DeadActors {
		key, _ := savedStructureValue(&got.Objects[object-1], "Identity")
		written[key] = object
	}
	items, effects, records := 0, 0, 0
	fields, samples := map[string]int{}, map[string]string{}
	for _, object := range want.DeadActors {
		graph := deadGraphOf(want, object)
		key, _ := savedStructureValue(&want.Objects[object-1], "Identity")
		if written[key] == 0 {
			t.Errorf("%s: dead record %#x is gone", step, key)
			continue
		}
		items += len(graph.Owned["Inventory"]) + len(graph.Owned["HeldWeapon"])
		effects += len(graph.Owned["Effects"])
		moved := map[string]string{}
		deadGraphMoves(deadGraphOf(got, written[key]), graph, "", moved)
		if len(moved) != 0 {
			records++
		}
		for field, sample := range moved {
			if fields[field]++; samples[field] == "" {
				samples[field] = fmt.Sprintf("%s %#x: %s", graph.Record.Class, key, sample)
			}
		}
	}
	if len(got.DeadActors) != len(want.DeadActors) && (moves == nil || len(got.DeadActors) < len(want.DeadActors)) {
		t.Errorf("%s: %d dead records, want %d", step, len(got.DeadActors), len(want.DeadActors))
	}
	for _, field := range slices.Sorted(maps.Keys(fields)) {
		if why := moves[field]; why != "" {
			t.Logf("%s: %s moved in %d records (%s), first %s", step, field, fields[field], why, samples[field])
			continue
		}
		t.Errorf("%s: %s moved in %d records, first %s", step, field, fields[field], samples[field])
	}
	t.Logf("%s: %d dead records of %d, %d moved, %d item places, %d effects", step, len(want.DeadActors), len(got.DeadActors), records, items, effects)
}

// deadGraphMoves puts in moved a sample of each field that differs between two
// records and the objects they own, by its path from the actor.
func deadGraphMoves(got, want deadGraph, path string, moved map[string]string) {
	differ := func(name, format string, args ...any) {
		if moved[path+name] == "" {
			moved[path+name] = fmt.Sprintf(format, args...)
		}
	}
	if got.Record.Class != want.Record.Class {
		differ("class", "%q want %q", got.Record.Class, want.Record.Class)
	}
	have := map[string]uint32{}
	for _, v := range got.Record.Values {
		have[v.Name] = v.Value
	}
	for _, v := range want.Record.Values {
		if value, ok := have[v.Name]; !ok {
			differ(v.Name, "missing, want %#x", v.Value)
		} else if value != v.Value {
			differ(v.Name, "%#x want %#x", value, v.Value)
		}
		delete(have, v.Name)
	}
	for name, value := range have {
		differ(name, "%#x added", value)
	}
	blocks := map[string][]byte{}
	for _, v := range got.Record.Raw {
		blocks[v.Name] = v.Bytes
	}
	for _, v := range want.Record.Raw {
		if block, ok := blocks[v.Name]; !ok {
			differ(v.Name, "missing")
		} else if !bytes.Equal(block, v.Bytes) {
			differ(v.Name, "%x want %x", block, v.Bytes)
		}
		delete(blocks, v.Name)
	}
	for name := range blocks {
		differ(name, "added")
	}
	if !reflect.DeepEqual(got.Record.Counts, want.Record.Counts) {
		differ("counts", "%v want %v", got.Record.Counts, want.Record.Counts)
	}
	if !reflect.DeepEqual(got.Record.Texts, want.Record.Texts) {
		differ("texts", "%q want %q", got.Record.Texts, want.Record.Texts)
	}
	for _, name := range []string{"Effects", "Inventory", "HeldWeapon", "HeldShield", "Worn", "Spells", "WeaponSpell"} {
		have, wanted := got.Owned[name], want.Owned[name]
		if len(have) != len(wanted) {
			differ(name, "%d objects want %d", len(have), len(wanted))
			continue
		}
		for i, child := range wanted {
			deadGraphMoves(have[i], child, path+name+".", moved)
		}
	}
	// What the lines above do not name still counts as moved.
	if len(moved) == 0 && !reflect.DeepEqual(got, want) {
		differ("record", "%+v want %+v", got.Record, want.Record)
	}
}
