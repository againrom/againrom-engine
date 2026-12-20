package game

import (
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

func TestChoiceListDedupIsTheRowValue(t *testing.T) {
	rows := func(x *MapInspector, emit func(int64, string)) {
		emit(3, "c")
		emit(1, "a")
		emit(3, "again")
		emit(2, "")
	}
	labels := func(cat choiceCatalog) []string {
		var out []string
		for _, c := range (&MapInspector{}).buildChoiceList(cat) {
			out = append(out, c.Label)
		}
		return out
	}
	kept := labels(choiceCatalog{cache: "kept", dedup: true, rows: rows})
	want := []string{"1: a", "2: raw kept 2", "3: c"}
	if len(kept) != len(want) {
		t.Fatalf("deduplicated list %q, want %q", kept, want)
	}
	for i := range want {
		if kept[i] != want[i] {
			t.Fatalf("deduplicated list %q, want %q", kept, want)
		}
	}
	if all := labels(choiceCatalog{cache: "all", rows: rows}); len(all) != 4 {
		t.Fatalf("list without dedup %q, want four rows", all)
	}
}

func TestRecordCatalogRowsAreNamedOnce(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range recordCatalogRows {
		if seen[c.cache] {
			t.Errorf("record catalog %q listed twice", c.cache)
		}
		seen[c.cache] = true
	}
	for _, name := range []string{"class", "item", "spell", "effect", "head"} {
		if !seen[name] {
			t.Errorf("record catalog %q missing", name)
		}
	}
	if (&MapInspector{}).recordCatalog("no such catalog") != nil {
		t.Error("an unknown catalog lists rows")
	}
}

func TestUnitDefinitionRowWithoutFlagsAnswersEveryUnit(t *testing.T) {
	cat := choiceCatalog{cache: "any"}
	got, ok := unitDefinitionCatalog([]unitDefinitionRow{{catalog: cat}}, nil, fieldChoiceAsk{index: -1})
	if !ok || got.cache != "any" {
		t.Fatalf("catalog %q, %v; want the row without flags", got.cache, ok)
	}
	if _, ok := unitDefinitionCatalog(nil, nil, fieldChoiceAsk{}); ok {
		t.Fatal("no rows answered a catalog")
	}
}

func TestMapSourceReadsLooseAndRefusesAMissingFilesystem(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Tomb.ALM"), []byte("map"), 0o644); err != nil {
		t.Fatal(err)
	}
	loose, err := vfs.Open(nil, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	list, err := DirMaps(dir, loose)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Tomb.ALM", "tomb.alm"} {
		viaList, err1 := list.Read(name)
		viaSource, err2 := readMapSource(nil, loose, ui.MapSource{Kind: ui.SourceLoose, Path: name})
		if err1 != nil || err2 != nil || string(viaList) != "map" || string(viaSource) != "map" {
			t.Errorf("%s: list %q %v, source %q %v", name, viaList, err1, viaSource, err2)
		}
	}
	if _, err := readMapSource(nil, loose, ui.MapSource{Kind: ui.SourceScenario, Path: "1.alm"}); err == nil {
		t.Error("a scenario map read without a container filesystem")
	}
	if got, want := ui.MapSourceKey(ui.SourceScenario, "1.alm"), scenarioPrefix+"1.alm"; got != want {
		t.Errorf("scenario source %q, want %q", got, want)
	}
}
