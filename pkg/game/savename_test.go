package game

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/savename"
	"againrom/pkg/ui"
)

func TestSaveFolderListsAndLoadsBothExtensions(t *testing.T) {
	dir := t.TempDir()
	raw := labelledSave(3, "both")
	when := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, name := range []string{"a.sav", "b.savx"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	store := SaveStore{Dir: dir}
	list, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range list {
		names = append(names, e.Name)
	}
	if want := []string{"b.savx", "a.sav"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("list %v, want %v", names, want)
	}
	a, err := store.Read("a.sav")
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.Read("b.savx")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("b.savx does not read equal to a.sav")
	}
	if _, err := loadDeletePath(dir, saveDialogDeleteToken("b.savx"), nil); err != nil {
		t.Fatalf("a listed .savx file is not deletable: %v", err)
	}
}

func TestSaveExtensionRule(t *testing.T) {
	if got := saveExtOf(labelledSave(3, "plain")); got != ".sav" {
		t.Fatalf("state without a mod: %q", got)
	}
	if got := savename.For(true); got != ".savx" {
		t.Fatalf("extended state: %q", got)
	}
	// A mod item an original item stands in for fits SAV; a treasure, whose
	// object holds its own code, makes the state SAVX, which LOADs back.
	set := modTestSet(150)
	for _, c := range []struct {
		item mapload.ModItem
		ext  string
	}{
		{mapload.ModItem{Mod: "skill-cap", Key: "x", Code: 0x0e01, StandInCode: 0x0e02}, ".sav"},
		{mapload.ModItem{Mod: "skill-cap", Key: "cup", Code: 0x0e01, StandInCode: 0x0e01, Treasure: true}, ".savx"},
	} {
		f := currentTrainingCity(t)
		f.Table.Mods.Items = []mapload.ModItem{c.item}
		if err := f.SetMods(rules.Default(), set, false); err != nil {
			t.Fatal(err)
		}
		buyTrainingItem(t, f)
		store := SaveStore{Dir: t.TempDir()}
		save, _, _ := f.SaveSeams(store, OriginalStore{}, nil)
		name, err := save(false)
		if err != nil || filepath.Ext(name) != c.ext {
			t.Fatalf("%s: written as %q (%v), want %s", c.item.Key, name, err, c.ext)
		}
		raw, err := os.ReadFile(filepath.Join(store.Dir, name))
		if err != nil || saveExtOf(raw) != c.ext {
			t.Fatalf("%s: the bytes read as %q (%v)", c.item.Key, saveExtOf(raw), err)
		}
		same := modTownFront(t, f, []mapload.ModItem{c.item}, set, rules.Default())
		if _, town, err := same.RestoreOriginal(raw); err != nil || !town || !slices.Contains(modTownCodes(same, "hero"), c.item.Code) {
			t.Fatalf("%s: the LOAD (town %v, %v) holds %v", c.item.Key, town, err, modTownCodes(same, "hero"))
		}
	}
}

// A save over a row whose state no longer fits SAV replaces that row's file,
// and the other save that has the new name already stays as it was.
func TestSaveThatOutgrewSAVReplacesItsOwnRow(t *testing.T) {
	f := currentTrainingCity(t)
	f.Table.Mods.Items = []mapload.ModItem{{Mod: "skill-cap", Key: "cup", Code: 0x0e01, StandInCode: 0x0e01, Treasure: true}}
	if err := f.SetMods(rules.Default(), modTestSet(150), false); err != nil {
		t.Fatal(err)
	}
	buyTrainingItem(t, f)
	dir, other := t.TempDir(), labelledSave(3, "other")
	for name, raw := range map[string][]byte{"game0005.sav": labelledSave(3, "chosen"), "game0005.savx": other} {
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	prepared, err := f.SaveDialogSeams(SaveStore{Dir: dir}, OriginalStore{}).Prepare(ui.SaveRequest{Directory: dir, Name: "game0005.sav", Label: "chosen", Format: ui.SaveSAV})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(dir, "game0005.sav")}; !slices.Equal(prepared.Existing, want) {
		t.Fatalf("the question is about %v, want %v", prepared.Existing, want)
	}
	if _, err := prepared.Commit(false); err == nil {
		t.Fatal("an unconfirmed overwrite committed")
	}
	if _, err := prepared.Commit(true); err != nil {
		t.Fatal(err)
	}
	files, _ := os.ReadDir(dir)
	var names []string
	for _, e := range files {
		names = append(names, e.Name())
	}
	if want := []string{"game0005 2.savx", "game0005.savx"}; !slices.Equal(names, want) {
		t.Fatalf("files %v, want %v", names, want)
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "game0005.savx")); err != nil || !bytes.Equal(raw, other) {
		t.Fatal("the other save changed", err)
	}
	foreign := secondTownSave(t)
	writeScanSave(t, dir, "game0005.sav", foreign, 0)
	dialog := f.SaveDialogSeams(SaveStore{Dir: dir}, OriginalStore{})
	req := ui.SaveRequest{Directory: dir, Name: "game0005.sav", Label: "chosen", Format: ui.SaveSAV}
	if _, err := dialog.Prepare(req); err == nil || err.Error() != f.Words.Engine.Text("load.failure.other_game") {
		t.Fatal("a foreign save could be retired on the switch to SAVX", err)
	}
	writeScanSave(t, dir, req.Name, []byte("broken"), 0)
	prepared, err = dialog.Prepare(req)
	old := filepath.Join(dir, req.Name)
	if err != nil || !slices.Equal(prepared.Existing, []string{old}) {
		t.Fatal("missing confirmation for the broken SAV", prepared.Existing, err)
	}
	if _, err := prepared.Commit(true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("the broken SAV was not retired", err)
	}
}

func TestSaveSlotsFollowTheStateAcrossBothExtensions(t *testing.T) {
	f, _ := cityRosterFixture(t, 3)
	store := SaveStore{Dir: t.TempDir()}
	original := OriginalStore{Dir: t.TempDir()}
	game := f.savedGame()
	kinds := []ownedSlotKind{quickSlots.forGame(game), timedSlots.forGame(game)}
	dialog := f.SaveDialogSeams(store, original)
	name := "Camp.sav"
	for i, gold := range []int{50, 1 << 31, 70} {
		f.Town.gold = gold
		raw := cityProjectionSave(t, f)
		ext := savename.For(i == 1)
		if got := saveExtOf(raw); got != ext {
			t.Fatalf("gold %d: got %s, want %s", gold, got, ext)
		}
		check := func(stem string) {
			t.Helper()
			if !saveFileAt(store.Dir, stem, ext) || saveFileAt(store.Dir, stem, savename.For(i != 1)) {
				t.Fatalf("want only %s%s", stem, ext)
			}
		}
		for _, k := range kinds {
			if i == 1 {
				if err := k.write(store, nil, 0, 2, raw, &failTimedPublish{failAt: 2}, k.scan(store.Dir)[0]); err == nil {
					t.Fatal("owner replacement succeeded despite injected failure")
				}
				if got := k.scan(store.Dir)[0]; got.sequence != 1 || got.ext != ".sav" {
					t.Fatal("failed switch lost the old pair")
				}
			}
			if err := k.write(store, nil, 0, uint64(i+1), raw, nil, k.scan(store.Dir)[0]); err != nil {
				t.Fatal(err)
			}
			check(string(k.slotBase(0)))
			slots := k.scan(store.Dir)
			got, slot, err := newestQuickSave(slots)
			if err != nil || slot != 0 || !bytes.Equal(got, raw) || slots[slot].ext != ext {
				t.Fatalf("%s slot after switch: %d, %v", k.word, slot, err)
			}
		}
		if err := writeRestartSlot(missionStartSlot, game, f.ModSet(), store, original, raw); err != nil {
			t.Fatal(err)
		}
		check(missionStartSlot)
		p, err := dialog.Prepare(ui.SaveRequest{Directory: store.Dir, Name: name, Label: "Camp", Format: ui.SaveSAV})
		if err != nil {
			t.Fatal(err)
		}
		if i > 0 && !slices.Equal(p.Existing, []string{filepath.Join(store.Dir, name)}) {
			t.Fatal("wrong confirmation target", p.Existing)
		}
		paths, err := p.Commit(i > 0)
		name = "Camp" + ext
		if err != nil || !slices.Equal(paths, []string{filepath.Join(store.Dir, name)}) {
			t.Fatal(paths, err)
		}
		check("Camp")
	}
}

func TestWrittenSaveNameKeepsItsExtension(t *testing.T) {
	name, err := (SaveStore{Dir: t.TempDir()}).WriteOriginal("", labelledSave(3, "x"))
	if err != nil {
		t.Fatal(err)
	}
	if name != "game0000.sav" {
		t.Fatalf("written name %q", name)
	}
}
