package sim

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func init() {
	worldMethods = append(worldMethods, "CommandRange", "HoldsFormation", "ImportPlayerFormation", "ImportSavedCommands", "ImportSavedPlayerTables", "SavedCommands", "SavedPlayerTables")
	slices.Sort(worldMethods)
	worldWriters = append(worldWriters, "ImportPlayerFormation", "ImportSavedCommands", "ImportSavedPlayerTables")
	worldArgReaders["CommandRange"] = []reflect.Value{reflect.ValueOf(EntityID(1))}
	worldArgReaders["HoldsFormation"] = []reflect.Value{reflect.ValueOf(uint32(SelfSlot))}
}

func savedCommandWorld(t *testing.T) *World {
	t.Helper()
	w := leashWorld(t, cell{5, 5}, []cell{{20, 20}, {22, 20}}, nil)
	block := make([]byte, SavedCommandLen)
	block[0x14], block[0xb7] = 4, 9
	if err := w.ImportSavedCommands([]SavedCommand{
		{Entity: 3, Bytes: block, Refs: []SavedCommandRef{{Slot: 0, Entity: 2}, {Slot: 4, Spell: 7}}},
		{Entity: 2, Bytes: block},
	}); err != nil {
		t.Fatal(err)
	}
	preference := make([]byte, SavedPlayerPreferenceLen)
	preference[35] = 8
	if err := w.ImportSavedPlayerTables([]SavedPlayerTable{
		{Slot: 2, Nth: 1, Preference: preference},
		{Slot: 2, Preference: preference, Grades: [][2]uint16{{0, 3}, {2559, 255}}},
	}); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestSavedCommandsAndPlayerTablesSurviveBothForms(t *testing.T) {
	w := savedCommandWorld(t)
	w.noteCommandOrder(2)
	w.latchPost(indexOfEntity(w.entities, 3))
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var binary World
	if err := binary.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(w.CurrentPolicy())
	if err != nil {
		t.Fatal(err)
	}
	var policy CurrentWorldPolicy
	if err := json.Unmarshal(encoded, &policy); err != nil {
		t.Fatal(err)
	}
	cold := leashWorld(t, cell{5, 5}, []cell{{20, 20}, {22, 20}}, nil)
	if err := cold.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]*World{"binary": &binary, "policy": cold} {
		if !reflect.DeepEqual(got.SavedCommands(), w.SavedCommands()) || !reflect.DeepEqual(got.SavedPlayerTables(), w.SavedPlayerTables()) {
			t.Fatalf("%s: %+v %+v", name, got.SavedCommands(), got.SavedPlayerTables())
		}
	}
	if rows := w.SavedCommands(); !rows[0].Ordered || rows[0].Posted || rows[1].Ordered || !rows[1].Posted {
		t.Fatalf("rows %+v", rows)
	}
	for at := len(raw) - 1; at > len(raw)-200; at-- {
		if err := new(World).UnmarshalBinary(raw[:at]); err == nil {
			t.Fatalf("a form cut to %d bytes is read", at)
		}
	}
	plain := leashWorld(t, cell{5, 5}, []cell{{20, 20}, {22, 20}}, nil)
	form, err := plain.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if err := binary.UnmarshalBinary(form); err != nil || len(binary.SavedCommands()) != 0 || len(binary.SavedPlayerTables()) != 0 {
		t.Fatalf("a form with no rows keeps %d: %v", len(binary.SavedCommands()), err)
	}
}

func TestSavedCommandsRefuseMalformedRows(t *testing.T) {
	w := savedCommandWorld(t)
	block := make([]byte, SavedCommandLen)
	for name, rows := range map[string][]SavedCommand{
		"a short block":     {{Entity: 2, Bytes: block[1:]}},
		"an unknown actor":  {{Entity: 99, Bytes: block}},
		"a doubled actor":   {{Entity: 2, Bytes: block}, {Entity: 2, Bytes: block}},
		"a slot past seven": {{Entity: 2, Bytes: block, Refs: []SavedCommandRef{{Slot: 7, Entity: 3}}}},
	} {
		if w.ImportSavedCommands(rows) == nil {
			t.Fatalf("%s is taken", name)
		}
	}
	preference := make([]byte, SavedPlayerPreferenceLen)
	for name, row := range map[string]SavedPlayerTable{
		"short preferences": {Preference: preference[1:]},
		"a grade past 2559": {Preference: preference, Grades: [][2]uint16{{2560, 1}}},
		"a zero grade":      {Preference: preference, Grades: [][2]uint16{{5, 0}}},
	} {
		if w.ImportSavedPlayerTables([]SavedPlayerTable{row}) == nil {
			t.Fatalf("%s is taken", name)
		}
	}
	if len(w.SavedCommands()) != 2 || len(w.SavedPlayerTables()) != 2 {
		t.Fatal("a refused import changed the rows")
	}
}

// A removed actor's command goes and a slot that names it keeps the loaded
// key alone (R2-ENGINE-2392).
func TestSavedCommandsForgetARemovedActor(t *testing.T) {
	w := savedCommandWorld(t)
	w.dropSavedCommand(2)
	rows := w.SavedCommands()
	if len(rows) != 1 || rows[0].Entity != 3 || len(rows[0].Refs) != 1 || rows[0].Refs[0].Spell != 7 {
		t.Fatalf("rows %+v", rows)
	}
}

func TestCommandRangeIsTheReachOrTheAutoSpells(t *testing.T) {
	w := acsWorld(t, acEnemies(t), AutoCastMaximum|AutoCastOwn, acsMask(1, 23), 1, acsUnit(3, 2, 5, 100))
	i := indexOfEntity(w.entities, 1)
	w.entities[i].Reach, w.entities[i].AutoSpells = 1, AutoSpells{}
	if got, ok := w.CommandRange(1); !ok || got != 1 {
		t.Fatalf("range %d %v, want the reach 1", got, ok)
	}
	w.entities[i].AutoSpells, w.entities[i].Mana = AutoSpellsOf(1), 1000
	w.autoCastSetting[SelfSlot] = 0
	if got, _ := w.CommandRange(1); got <= 1 {
		t.Fatalf("range %d with a spell the mana covers", got)
	}
	w.entities[i].Mana = 0
	if got, _ := w.CommandRange(1); got != 1 {
		t.Fatalf("range %d with no mana, want the reach 1", got)
	}
}

func TestBuildingCasterTailSurvivesTheWorldForm(t *testing.T) {
	list := []BuildingCaster{{X: 1, Y: 2, Spell: 3, Power: 4, Reach: 5, Owner: 1, Cell: 6}, {X: 7, Spell: 8, Cell: 9, Tail: 0xa55a}}
	w := leashWorld(t, cell{5, 5}, []cell{{20, 20}}, nil)
	w.DeclareBuildingCasters(list)
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var got World
	if err := got.UnmarshalBinary(raw); err != nil || !reflect.DeepEqual(got.BuildingCasters(), list) {
		t.Fatalf("%+v %v", got.BuildingCasters(), err)
	}
	if err := new(World).UnmarshalBinary(raw[:len(raw)-1]); err == nil {
		t.Fatal("a cut tail is read")
	}
}
