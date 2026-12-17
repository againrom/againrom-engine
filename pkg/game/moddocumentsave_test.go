package game

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// The fixture mod's two registers cross a SAVE and LOAD: a won mission's
// World holds both folders' registers and a register whose entry stands
// with no folder in the world; the win hands them to the town, the town
// SAVE writes them into the mod mark as SAVX and the LOAD gives the town
// them back; the mission's script program carries the live registers; a
// town without registers saves SAV.
func TestModDocumentRegistersSaveAndLoad(t *testing.T) {
	const modID = "skill-cap"
	won := []sim.DocumentRegister{
		{ID: 1, Code: 0x0e40, Declared: []int32{1, 2}, Held: []int32{1, 2}, Read: []int32{1}, Opened: 2},
		{ID: 2, Code: 0x0e41, Declared: []int32{1, 2}, Held: []int32{2}},
		{ID: 3, Code: 0x0e42, Declared: []int32{1}, Held: []int32{1}},
	}
	w, err := sim.NewStockedWorld(1, sim.Bounds{Width: 10, Height: 10}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{{ID: 1, X: 1, Y: 1, HP: 5, MaxHP: 5}}, nil, sim.Relations{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.SeatDocumentRegisters(won); err != nil {
		t.Fatal(err)
	}

	// The mission's script program carries the live registers.
	raw, err := json.Marshal(captureCurrentScriptProgram(w))
	if err != nil {
		t.Fatal(err)
	}
	var program currentScriptProgram
	if err := json.Unmarshal(raw, &program); err != nil || !reflect.DeepEqual(program.Registers, won) {
		t.Fatalf("the program carries %+v (%v), want %+v", program.Registers, err, won)
	}

	// The win hands the registers to the town's store, kept with their state.
	town := &Town{}
	if err := registerKind.carry(carrierTown{t: town, w: w, won: &mod.Mission{Mod: modID}}); err != nil {
		t.Fatal(err)
	}
	want := modRegisterStore{modID: {
		{ID: 1, Held: []int32{1, 2}, Read: []int32{1}, Opened: 2},
		{ID: 2, Held: []int32{2}},
		{ID: 3, Held: []int32{1}},
	}}
	if !reflect.DeepEqual(town.registers, want) {
		t.Fatalf("the town keeps %+v, want %+v", town.registers, want)
	}

	set := modTestSet(150)
	for _, c := range []struct {
		store modRegisterStore
		ext   string
	}{{nil, ".sav"}, {want, ".savx"}} {
		f := currentTrainingCity(t)
		if err := f.SetMods(rules.Default(), set, false); err != nil {
			t.Fatal(err)
		}
		f.Town.registers = c.store
		store := SaveStore{Dir: t.TempDir()}
		save, _, _ := f.SaveSeams(store, OriginalStore{}, nil)
		name, err := save(false)
		if err != nil || filepath.Ext(name) != c.ext {
			t.Fatalf("a town with registers %v was written as %q (%v), want %s", c.store, name, err, c.ext)
		}
		saved, err := os.ReadFile(filepath.Join(store.Dir, name))
		if err != nil || saveExtOf(saved) != c.ext {
			t.Fatalf("the bytes read as %q (%v), want %s", saveExtOf(saved), err, c.ext)
		}
		cold := modTownFront(t, f, []mapload.ModItem{}, set, rules.Default())
		if _, isTown, err := cold.RestoreOriginal(saved); err != nil || !isTown || !reflect.DeepEqual(cold.Town.registers, c.store) {
			t.Fatalf("the LOAD (town %v, %v) keeps %+v, want %+v", isTown, err, cold.Town.registers, c.store)
		}
	}
}
