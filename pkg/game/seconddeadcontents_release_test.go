package game

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// An original second-game save whose decaying corpse still holds its weapon
// loads, runs, and writes that weapon back.
func TestReleaseSecondOriginalCorpseKeepsItsWeaponThroughSaveAndLoad(t *testing.T) {
	const body = 0x13164798
	root := os.Getenv("AGAINROM_SAVE_CORPUS")
	if root == "" {
		t.Skip("no AGAINROM_SAVE_CORPUS")
	}
	f := secondGameFront(t)
	raw, err := os.ReadFile(filepath.Join(root, "2026-11-09", "rom2-urded-original", "game0055.sav"))
	if err != nil {
		t.Skip(err)
	}
	f.Options = OptionsStore{}
	load := func(f *FrontEnd, raw []byte) *sim.World {
		open, town, err := f.RestoreOriginal(raw)
		if err != nil || town {
			t.Fatalf("LOAD town=%t: %v", town, err)
		}
		app := f.App("corpse contents")
		app.Layout(1024, 768)
		if err := app.OpenMission(open); err != nil {
			t.Fatal(err)
		}
		helpCloseNotices(t, f, app)
		w, ok := f.LiveWorld()
		if !ok {
			t.Fatal("no live world")
		}
		return w
	}
	held := func(raw []byte) {
		doc, err := sav.DecodeDocumentData(raw)
		if err != nil {
			t.Fatal(err)
		}
		for _, root := range doc.DeadActors {
			r := &doc.Objects[root-1]
			if key, _ := savedStructureValue(r, "Identity"); key == body {
				if refs, _ := savedObjectRefs(r, sav.HeldWeaponField); len(refs) != 1 || refs[0] == 0 {
					t.Fatalf("corpse weapon references = %v", refs)
				}
				return
			}
		}
		t.Fatalf("no dead record %#x", body)
	}
	held(raw)
	w := load(f, raw)
	if len(w.PassiveBodies()) == 0 {
		t.Fatal("no passive contents after LOAD")
	}
	for range 200 {
		sim.Step(w, nil)
	}
	save := func(f *FrontEnd) []byte {
		snapshot, label, err := f.Snapshot(true)
		if err != nil {
			t.Fatal(err)
		}
		out, err := f.ExportCurrentSave(snapshot, label)
		if err != nil {
			t.Fatal(err)
		}
		held(out)
		return out
	}
	reload := func(out []byte) (*FrontEnd, *sim.World) {
		cold := secondGameFront(t)
		cold.Options = OptionsStore{}
		return cold, load(cold, out)
	}
	// The first LOAD of an engine save settles fields the original file never
	// held, so the digest is compared across the next SAVE and LOAD.
	second, again := reload(save(f))
	_, third := reload(save(second))
	if len(again.PassiveBodies()) != len(w.PassiveBodies()) || !reflect.DeepEqual(third.PassiveBodies(), again.PassiveBodies()) {
		t.Fatalf("passive contents after LOAD = %+v, want %+v", third.PassiveBodies(), w.PassiveBodies())
	}
	if third.Hash() != again.Hash() {
		t.Fatalf("digest after LOAD = %#x, want %#x", third.Hash(), again.Hash())
	}
}
