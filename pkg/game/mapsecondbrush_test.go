package game

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/ui"
)

// secondBrushHost is the second-game fixture map open in its edit host, every
// type-3 byte 7, and the map as loaded.
func secondBrushHost(t *testing.T) (*MapInspector, *mapInspectionEdits, *alm.Map) {
	t.Helper()
	raw := secondFixtureMap()
	plane3 := alm.FileHeaderSize + 4*alm.RecordHeaderSize + 660 + 3*32*32
	copy(raw[plane3:], bytes.Repeat([]byte{7}, 32*32))
	x := secondTestInspector(t)
	x.objectRows = []ui.BrushObject{{Code: 0}, {Code: 3}}
	d, err := x.inspect(raw, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	was, err := alm.OpenFormat(raw, alm.SecondFormat)
	if err != nil {
		t.Fatal(err)
	}
	return x, d.Edits.(*mapInspectionEdits), was
}

// paintedSecond is the host's map through the editor's save, decoded back.
func paintedSecond(t *testing.T, host *mapInspectionEdits) *alm.Map {
	t.Helper()
	target, err := host.SaveAs(filepath.Join(t.TempDir(), "painted.alm"))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	m, err := alm.OpenFormat(saved, alm.SecondFormat)
	if err != nil {
		t.Fatalf("the painted map does not decode: %v", err)
	}
	return m
}

// On a second-game map the height brush writes the type-2 plane, the
// passability brush the type-1 word's bit 0x2000 with the cell's type-3 byte
// cleared, and the object brush clears type-3 bytes; each decodes back from
// the saved map.
func TestSecondMapBrushesPaintHeightsPassabilityAndClearObjects(t *testing.T) {
	_, host, was := secondBrushHost(t)
	strokes := []ui.BrushStroke{
		{Plane: ui.BrushPlaneHeight, Value: 12, Mode: ui.HeightModeStep, Cells: []image.Point{{X: 16, Y: 16}}},
		{Plane: ui.BrushPlanePassability, Value: 1, Cells: []image.Point{{X: 12, Y: 20}}},
		{Plane: ui.BrushPlaneObjects, Value: 0, Cells: []image.Point{{X: 20, Y: 12}}},
	}
	for _, op := range strokes {
		if d, err := host.Paint(op); err != nil || d == nil {
			t.Fatalf("plane %d: stroke refused or wrote nothing: %v", op.Plane, err)
		}
	}
	got := paintedSecond(t, host)
	height, block, object := 16*32+16, 20*32+12, 12*32+20
	if got.Altitudes[height] != 12 || got.Tiles[block] != was.Tiles[block]|alm.TileImpassable || got.Overlay[object] != 0 || got.Overlay[block] != 0 {
		t.Fatalf("saved planes: height %d, word %#x, objects %d, %d", got.Altitudes[height], got.Tiles[block], got.Overlay[object], got.Overlay[block])
	}
	for i := range was.Altitudes {
		if i != height && got.Altitudes[i] != was.Altitudes[i] || i != block && got.Tiles[i] != was.Tiles[i] || i != object && i != block && got.Overlay[i] != was.Overlay[i] {
			t.Fatalf("cell (%d,%d) changed outside the strokes", i%32, i/32)
		}
	}
	if len(got.Units) != len(was.Units) || len(got.Objects) != len(was.Objects) {
		t.Fatal("a stroke moved a record")
	}
}

// A second-game stroke with no cell inside the 8-cell edge ring is refused
// in the editor's words and writes nothing; the marker shows the cells the
// ring leaves.
func TestSecondMapBrushRefusesTheEdgeRing(t *testing.T) {
	x, host, _ := secondBrushHost(t)
	before := host.model.Bytes()
	line := fmt.Sprintf(x.word("editor.err.brushband"), 8)
	for _, plane := range []ui.BrushPlane{ui.BrushPlaneHeight, ui.BrushPlanePassability, ui.BrushPlaneObjects} {
		op := ui.BrushStroke{Plane: plane, Value: 1, Radius: 2, Cells: []image.Point{{X: 3, Y: 28}}}
		if plane == ui.BrushPlaneObjects {
			op.Value = 0
		}
		if _, err := host.Paint(op); err == nil || err.Error() != line {
			t.Fatalf("plane %d: an edge-ring stroke was not refused with its line: %v", plane, err)
		}
		op.Cells = []image.Point{{X: 9, Y: 9}}
		for _, c := range host.BrushCells(op) {
			if c.X < 8 || c.Y < 8 {
				t.Fatalf("plane %d: the marker covers ring cell %v", plane, c)
			}
		}
	}
	if !bytes.Equal(host.model.Bytes(), before) || host.CanUndo() {
		t.Fatal("a refused stroke wrote the map")
	}
}

// The parts no claim reads stay refused in the second game's words: an object
// class the second game's list does not offer, a forest of it, and a bridge
// value other than paint and erase. Random heights write the height plane
// inside the edge ring alone.
func TestSecondMapBrushRefusalsAndRandomHeights(t *testing.T) {
	x, host, was := secondBrushHost(t)
	notClass := fmt.Sprintf(x.word("editor.err.notclass"), 3)
	refusals := []struct {
		op   ui.BrushStroke
		want string
	}{
		{ui.BrushStroke{Plane: ui.BrushPlaneObjects, Value: 3, Cells: []image.Point{{X: 12, Y: 12}}}, notClass},
		{ui.BrushStroke{Plane: ui.BrushPlaneObjects, Value: 0, Forest: ui.BrushForest{Kinds: []int{3}, Share: 50}, Cells: []image.Point{{X: 12, Y: 12}}}, notClass},
		{ui.BrushStroke{Plane: ui.BrushPlaneBridge, Value: 2, Cells: []image.Point{{X: 12, Y: 12}}}, x.word("editor.map.secondbridge")},
	}
	for _, r := range refusals {
		if _, err := host.Paint(r.op); err == nil || err.Error() != r.want {
			t.Fatalf("plane %d: not refused with %q: %v", r.op.Plane, r.want, err)
		}
	}
	if _, ok := ui.Seam[ui.InspectionWholeMap](host); !ok {
		t.Fatal("the whole-map seam is not offered")
	}
	if d, err := host.RandomHeights(host.ReliefDefaults()); err != nil || d == nil {
		t.Fatalf("random heights: %v", err)
	}
	got := paintedSecond(t, host)
	moved := 0
	for i := range was.Altitudes {
		x, y := i%32, i/32
		if got.Altitudes[i] != was.Altitudes[i] {
			moved++
			if x < 8 || y < 8 || x > 23 || y > 23 {
				t.Fatalf("random heights changed ring cell (%d,%d)", x, y)
			}
		}
		if got.Tiles[i] != was.Tiles[i] || got.Overlay[i] != was.Overlay[i] {
			t.Fatalf("random heights changed another plane at (%d,%d)", x, y)
		}
	}
	if moved == 0 {
		t.Fatal("random heights changed no cell")
	}
}

// On a second-game map the bridge brush lays kind 0x21, a building of a by b
// cells from its record's cell (R2-ENGINE-2137, R2-ENGINE-2291): the saved
// records cover the stroke's cells, hold word 0x0c 100 and an id of their
// own, the fixture's bridge out of the stroke's reach keeps its bytes, and the
// right button erases the bridges.
func TestSecondMapBridgeBrushLaysKind33Buildings(t *testing.T) {
	_, host, was := secondBrushHost(t)
	cells := []image.Point{{X: 12, Y: 24}, {X: 14, Y: 24}}
	if _, err := host.Paint(ui.BrushStroke{Plane: ui.BrushPlaneBridge, Value: 1, Cells: cells}); err != nil {
		t.Fatalf("the bridge stroke: %v", err)
	}
	got := paintedSecond(t, host)
	if len(got.Objects) <= len(was.Objects) || fmt.Sprint(got.Objects[:len(was.Objects)]) != fmt.Sprint(was.Objects) {
		t.Fatalf("structures after the stroke %+v, before %+v", got.Objects, was.Objects)
	}
	ids := map[uint16]bool{}
	for _, o := range was.Objects {
		ids[o.Field12] = true
	}
	covered := map[image.Point]bool{}
	for _, o := range got.Objects[len(was.Objects):] {
		w, h, ok := o.VariableExtent()
		if o.Kind != alm.ObjectExtKind || !ok || o.Field0C != 100 || uint16(o.Field0E) != 1 || o.Field12 == 0 || ids[o.Field12] {
			t.Fatalf("bridge record %+v", o)
		}
		ids[o.Field12] = true
		for y := range h {
			for x := range w {
				covered[image.Pt(int(o.X>>8)+x, int(o.Y>>8)+y)] = true
			}
		}
	}
	want := map[image.Point]bool{}
	for y := 24; y < 26; y++ {
		for x := 11; x < 15; x++ {
			want[image.Pt(x, y)] = true
		}
	}
	if fmt.Sprint(covered) != fmt.Sprint(want) {
		t.Fatalf("the bridges cover %v, want %v", covered, want)
	}
	if _, err := host.Paint(ui.BrushStroke{Plane: ui.BrushPlaneBridge, Value: 0, Cells: cells}); err != nil {
		t.Fatalf("the erasing stroke: %v", err)
	}
	if erased := paintedSecond(t, host); len(erased.Objects) != len(was.Objects) {
		t.Fatalf("%d structures after the erase, want %d", len(erased.Objects), len(was.Objects))
	}
}

// A kind dword with bit 24 is read as kind 0x21 (R2-ENGINE-1288): the bridge
// brush joins a stroke beside the fixture's 0x1000021 bridge at 16,16, 4 by 5,
// to that record, and erasing its middle rows leaves the top 4 by 2. The record
// keeps its kind dword.
func TestSecondMapBridgeBrushTakesABit24Bridge(t *testing.T) {
	bridge := func(t *testing.T, host *mapInspectionEdits, count int) (int, int, int, int) {
		t.Helper()
		m := paintedSecond(t, host)
		if len(m.Objects) != count {
			t.Fatalf("%d structures, want %d: %+v", len(m.Objects), count, m.Objects)
		}
		o := m.Objects[1]
		w, h, ok := o.VariableExtent()
		if o.Kind != 0x1000021 || !ok {
			t.Fatalf("the bit-24 bridge is %+v", o)
		}
		return int(o.X >> 8), int(o.Y >> 8), w, h
	}
	_, host, was := secondBrushHost(t)
	if x, y, w, h := bridge(t, host, len(was.Objects)); x != 16 || y != 16 || w != 4 || h != 5 {
		t.Fatalf("the fixture's bridge is at %d,%d, %d by %d", x, y, w, h)
	}
	join := []image.Point{{X: 21, Y: 16}, {X: 21, Y: 18}, {X: 21, Y: 19}}
	if _, err := host.Paint(ui.BrushStroke{Plane: ui.BrushPlaneBridge, Value: 1, Cells: join}); err != nil {
		t.Fatalf("the joining stroke: %v", err)
	}
	if x, y, w, h := bridge(t, host, len(was.Objects)); x != 16 || y != 16 || w != 6 || h != 5 {
		t.Fatalf("after the joining stroke the bridge is at %d,%d, %d by %d, want 16,16, 6 by 5", x, y, w, h)
	}
	_, host, _ = secondBrushHost(t)
	erase := []image.Point{{X: 17, Y: 18}, {X: 18, Y: 18}}
	if _, err := host.Paint(ui.BrushStroke{Plane: ui.BrushPlaneBridge, Value: 0, Cells: erase}); err != nil {
		t.Fatalf("the erasing stroke: %v", err)
	}
	if x, y, w, h := bridge(t, host, len(was.Objects)); x != 16 || y != 16 || w != 4 || h != 2 {
		t.Fatalf("after the erase the bridge is at %d,%d, %d by %d, want 16,16, 4 by 2", x, y, w, h)
	}
}
