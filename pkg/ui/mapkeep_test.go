package ui

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// The editor's map and its marks are drawn again when the map, the camera or
// a view of them changes, and the kept picture of both is drawn whole on an
// idle frame and while the pointer moves.
func TestEditorMapDrawnAgainOnlyWhenItChanges(t *testing.T) {
	e, _ := newModesEditor(t, "plain")
	e.doc.Records[0].Player = 1
	unit := []MapEntity{{ID: uint32(e.doc.Records[0].Index), Cell: e.doc.Records[0].Cell}}
	e.doc.Viewer.SetEntities(unit)
	var in ProbeInput
	ProbeSetInput(e, func() ProbeInput { return in })
	screen := ebiten.NewImage(1024, 768)
	defer screen.Dispose()
	frame := func() {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
		e.drawPoints(screen)
	}
	area := e.mapArea()
	centre := image.Pt((area.Min.X+area.Max.X)/2, (area.Min.Y+area.Max.Y)/2)
	in.Canvas = Input{CursorX: centre.X, CursorY: centre.Y}
	frame()
	frame()
	v := e.doc.Viewer
	// whole counts the frames that drew the kept map and marks as they were.
	expect := func(what string, draws, terrain, whole int, step func()) {
		t.Helper()
		d, g, w := v.mapDraws, v.terrainDraws, v.mapReuses
		step()
		if v.mapDraws-d != draws || v.terrainDraws-g != terrain || v.mapReuses-w != whole {
			t.Fatalf("%s drew the map %d times, its terrain %d times and the kept picture whole %d times, want %d, %d and %d",
				what, v.mapDraws-d, v.terrainDraws-g, v.mapReuses-w, draws, terrain, whole)
		}
	}
	expect("idle frames", 0, 0, 3, func() {
		for range 3 {
			frame()
		}
	})
	expect("a moving pointer", 0, 0, 3, func() {
		for i := range 3 {
			in.Canvas = Input{CursorX: centre.X + 7*i, CursorY: centre.Y - 5*i}
			frame()
		}
	})
	expect("a camera move", 1, 1, 0, func() {
		v.cam.X += 3 * 32
		frame()
	})
	expect("an edit", 1, 0, 0, func() {
		next, err := e.open("edited")
		if err != nil {
			t.Fatal(err)
		}
		next.Records[0].Player = 1
		next.Viewer.SetEntities(append(unit, MapEntity{ID: 99, Cell: image.Pt(12, 12)}))
		if err := e.adoptEdit(next, nil); err != nil {
			t.Fatal(err)
		}
		frame()
	})
	expect("the player colours", 1, 0, 0, func() {
		if err := e.Key("playertint"); err != nil {
			t.Fatal(err)
		}
		frame()
	})
	expect("the grid", 0, 0, 0, func() {
		e.menuAct("grid")
		frame()
	})
	expect("idle frames after", 0, 0, 2, func() {
		frame()
		frame()
	})
}
