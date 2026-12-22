package game

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// On a second-game map the object brush lists the host's named object classes
// and its clear row, shows each class picture, and names a type-3 byte by its
// class's name; a byte with no named class reads with the row's scenery word.
// A type-3 byte moves with its own value and deletes to 0; each decodes back
// from the saved map (R2-ENGINE-5587, R2-ENGINE-2291, DIV-5752).
func TestSecondMapBlockingBrushAndRecord(t *testing.T) {
	const side = 32
	raw := secondFixtureMap()
	plane3 := alm.FileHeaderSize + 4*alm.RecordHeaderSize + 660 + 3*side*side
	held, moved, painted, unnamed := 15*side+15, 15*side+17, 20*side+12, 15*side+18
	raw[plane3+held], raw[plane3+unnamed] = 52, 209
	x := secondTestInspector(t)
	x.objectRows = []ui.BrushObject{{Code: 0}, {Code: 5}, {Code: 52, Name: "Oak"}, {Code: 60, Name: "Stone"}}
	x.statics = &terrain.StaticSet{}
	x.statics.Classes[52] = &terrain.StaticClass{Frame: structurePreviewFrame(color.RGBA{G: 120, A: 255})}
	d, err := x.inspect(raw, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	rows := host.BrushObjects()
	if len(rows) != 3 || rows[0].Code != 0 || rows[1].Code != 52 || rows[2].Code != 60 {
		t.Fatalf("the object rows are %+v, want codes 0, 52 and 60", rows)
	}
	if host.BrushObjectIcon(52) == nil {
		t.Fatal("the class 52 row shows no object class picture")
	}
	detail := plainText(x.word("editor.second.scenery.detail"))
	if r := recordByKind(t, d, ui.KindScenery, held); r.Label != "Oak" || !slices.Equal(r.Details, []string{detail}) {
		t.Fatalf("the type-3 record of 52 reads %q %q", r.Label, r.Details)
	}
	scenery := plainText(x.word("editor.second.scenery"))
	if r := recordByKind(t, d, ui.KindScenery, unnamed); r.Label != scenery || !slices.Equal(r.Details, []string{detail}) {
		t.Fatalf("the type-3 record of 209 reads %q %q", r.Label, r.Details)
	}
	if d, err = host.Move(ui.KindScenery, held, image.Pt(17, 15)); err != nil {
		t.Fatalf("the type-3 record does not move: %v", err)
	}
	if d, err = host.Paint(ui.BrushStroke{Plane: ui.BrushPlaneObjects, Value: 60, Cells: []image.Point{{X: 12, Y: 20}}}); err != nil {
		t.Fatalf("the object brush does not paint: %v", err)
	}
	if r := recordByKind(t, d, ui.KindScenery, painted); r.Label != "Stone" {
		t.Fatalf("the painted cell reads %q", r.Label)
	}
	got := paintedSecond(t, host)
	if got.Overlay[held] != 0 || got.Overlay[moved] != 52 || got.Overlay[painted] != 60 || got.Overlay[unnamed] != 209 {
		t.Fatalf("saved bytes: held %d, moved %d, painted %d, unnamed %d", got.Overlay[held], got.Overlay[moved], got.Overlay[painted], got.Overlay[unnamed])
	}
	if _, err := host.Paint(ui.BrushStroke{Plane: ui.BrushPlaneObjects, Value: 0, Cells: []image.Point{{X: 12, Y: 20}, {X: 18, Y: 15}}}); err != nil {
		t.Fatalf("the brush does not clear: %v", err)
	}
	if _, err := host.Delete(ui.KindScenery, moved); err != nil {
		t.Fatalf("the type-3 record does not delete: %v", err)
	}
	for i, b := range paintedSecond(t, host).Overlay {
		if b != 0 {
			t.Fatalf("cell (%d,%d) holds type-3 byte %d after the clear and the delete", i%side, i/side, b)
		}
	}
}

func TestSecondMapBlockingRefusesTheEdgeRing(t *testing.T) {
	const side = 32
	raw := secondFixtureMap()
	plane3 := alm.FileHeaderSize + 4*alm.RecordHeaderSize + 660 + 3*side*side
	ring, inner := 2*side+2, 15*side+15
	raw[plane3+ring], raw[plane3+inner] = 52, 53
	x := secondTestInspector(t)
	d, err := x.inspect(raw, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	before := host.model.Bytes()
	line := fmt.Sprintf(x.word("editor.err.brushband"), 8)
	for name, do := range map[string]func() error{
		"move from the ring": func() error { _, err := host.Move(ui.KindScenery, ring, image.Pt(16, 16)); return err },
		"move into the ring": func() error { _, err := host.Move(ui.KindScenery, inner, image.Pt(3, 3)); return err },
		"delete in the ring": func() error { _, err := host.Delete(ui.KindScenery, ring); return err },
	} {
		want := line
		if strings.HasPrefix(name, "move") {
			want = fmt.Sprintf(x.word("editor.selection.refused"), host.recordName(ui.RecordRef{Kind: ui.KindScenery, Index: map[bool]int{true: ring, false: inner}[name == "move from the ring"]}), line)
		}
		if err := do(); err == nil || err.Error() != want {
			t.Fatalf("%s: not refused with the ring line: %v", name, err)
		}
	}
	if !bytes.Equal(host.model.Bytes(), before) || host.CanUndo() {
		t.Fatal("a refused edit wrote the map")
	}
}

// On a second-game map the picture draws object bytes only from the cells the
// client copies, columns 8..W-9 and rows 8..H-5; the bytes outside stay in
// the map and the first game draws every cell (R2-ENGINE-1667, R2-ENGINE-5587).
func TestSecondMapDrawsObjectsOfTheCopiedCellsAlone(t *testing.T) {
	const side = 32
	overlay := make([]uint8, side*side)
	for i := range overlay {
		overlay[i] = 52
	}
	m := &alm.Map{Width: side, Height: side, Overlay: overlay}
	x := secondTestInspector(t)
	g := mapGrid(m, nil, x.table)
	for y := 0; y < side; y++ {
		for col := 0; col < side; col++ {
			want := uint8(0)
			if col >= 8 && col < side-8 && y >= 8 && y < side-4 {
				want = 52
			}
			if got := g.Overlay[y*side+col]; got != want {
				t.Fatalf("cell (%d,%d) draws object byte %d, want %d", col, y, got, want)
			}
		}
	}
	for i, b := range m.Overlay {
		if b != 52 {
			t.Fatalf("the map's own byte at %d changed to %d", i, b)
		}
	}
	for i, b := range mapGrid(m, nil, nil).Overlay {
		if b != 52 {
			t.Fatalf("the first game's cell %d holds %d", i, b)
		}
	}
}
