package game

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

func instantSlots(w *sim.World) []int32 {
	var out []int32
	for _, in := range w.Script().Instants() {
		out = append(out, in.Slot)
	}
	return out
}

// An extended second-game script keeps each instant's slot as the plain
// compile numbers it, so a Pointer naming slot 1 runs the second action; a
// mission SAVE of it writes the slot section and a cold LOAD reads it back
// with the same slots, script state and World hash.
func TestExtendedSecondGameScriptKeepsItsPointerSlots(t *testing.T) {
	pf, papp, pscreen, _ := secondBagFrontOf(t, nil, pointerSaveMission())
	secondBagEnter(t, pf, papp, pscreen)
	want := instantSlots(pf.live.world)
	if !reflect.DeepEqual(want, []int32{0, 1}) {
		t.Fatalf("plain slots %v, want [0 1]", want)
	}

	c := pointerSaveMission()
	c.extended = &alm.ScriptRecord{Variables: 100, Triggers: []alm.ScriptTrigger{{Name: "Idle", Once: 1}}}
	f, app, screen, _ := secondBagFrontOf(t, nil, c)
	secondBagEnter(t, f, app, screen)
	w := f.live.world
	if !w.Script().Extended() {
		t.Fatal("the mission holds no extended script")
	}
	if got := instantSlots(w); !reflect.DeepEqual(got, want) {
		t.Fatalf("extended slots %v, want the plain compile's %v", got, want)
	}
	sign := pointerSaveSign(t, w)
	if sign.UseAmount != 1 {
		t.Fatalf("Pointer %+v, want slot 1", sign)
	}
	// runStructureAction runs the instant whose slot is the Pointer's.
	var ran *sim.ScriptInstant
	for _, in := range w.Script().Instants() {
		if in.Slot == sign.UseAmount {
			ran = &in
			break
		}
	}
	if ran == nil || ran.Args[0] != 19 {
		t.Fatalf("the instant of slot %d is %+v, want the one raising event 19", sign.UseAmount, ran)
	}

	raw := secondPageSave(t, f, app)
	saveDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(saveDir, "game0001.sav"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	g, gapp, _, _ := secondBagFrontOf(t, nil, c)
	save, list, load := g.SaveSeams(SaveStore{Dir: saveDir}, OriginalStore{}, nil)
	gapp.SetSaveSeams(save, list, load)
	groundAppLoad(t, gapp, list, "game0001.sav")
	if g.live == nil || g.live.world == nil {
		t.Fatalf("cold LOAD refused: %s", gapp.HeadlessMessage())
	}
	lw := g.live.world
	if got := instantSlots(lw); !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded slots %v, want %v", got, want)
	}
	if !reflect.DeepEqual(lw.ScriptExtendedState(), w.ScriptExtendedState()) || !sim.EqualTriggers(lw.Script().Triggers(), w.Script().Triggers()) {
		t.Fatal("the loaded script state differs from the saved")
	}
}
