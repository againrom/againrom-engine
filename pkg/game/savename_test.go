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

func TestWrittenSaveNameKeepsItsExtension(t *testing.T) {
	name, err := (SaveStore{Dir: t.TempDir()}).WriteOriginal("", labelledSave(3, "x"))
	if err != nil {
		t.Fatal(err)
	}
	if name != "game0000.sav" {
		t.Fatalf("written name %q", name)
	}
}
