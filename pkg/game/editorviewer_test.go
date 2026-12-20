package game

import (
	"reflect"
	"testing"

	"againrom/pkg/render/terrain"
)

// The editor's map view is the game's viewer build over the editor's row: the
// same statics and structures, no block plane. A synthetic map; no install.
func TestEditorViewerIsTheGameViewerWithEditorRow(t *testing.T) {
	raw := forestMap(t)
	e, x := forestEditor(t, raw)
	m, err := MapOpener("")(raw)
	if err != nil {
		t.Fatal(err)
	}
	row, err := newMapViewer(m, x.viewerRow("forest.alm"))
	if err != nil {
		t.Fatal(err)
	}
	play, err := LoadMapViewerFor("", x.table, x.tiles, raw, "forest.alm", Markers{},
		StaticLayer{Set: x.statics, Art: true, AnimGate: terrain.AnimGateTiles}, StructureLayer{Set: x.structures, Art: true})
	if err != nil {
		t.Fatal(err)
	}
	editor := e.Document().Viewer
	if editor.MarginCells() != 0 || row.MarginCells() != 0 {
		t.Fatalf("editor margin %d, editor row margin %d; the editor shows border cells", editor.MarginCells(), row.MarginCells())
	}
	if play.Viewer.MarginCells() == 0 {
		t.Fatal("the game viewer carries no block plane")
	}
	for name, v := range map[string]interface {
		Statics() (int, terrain.StaticCounts)
		Structures() (int, terrain.StructureCounts)
	}{"editor": editor, "game": play.Viewer} {
		gotN, got := v.Statics()
		wantN, want := row.Statics()
		if gotN != wantN || !reflect.DeepEqual(got, want) {
			t.Errorf("%s statics %d %+v, editor row %d %+v", name, gotN, got, wantN, want)
		}
		gotS, gotC := v.Structures()
		wantS, wantC := row.Structures()
		if gotS != wantS || !reflect.DeepEqual(gotC, wantC) {
			t.Errorf("%s structures %d %+v, editor row %d %+v", name, gotS, gotC, wantS, wantC)
		}
	}
	if n, _ := row.Statics(); n == 0 {
		t.Fatal("the editor row draws no statics")
	}
}
