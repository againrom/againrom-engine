package game

import (
	"bytes"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/ui"
)

// On a second-game map the object brush lists one row besides clearing,
// named blocking with no number, and paints and clears it; a type-3 byte
// reads as blocking with no number, moves with its own byte and deletes;
// each decodes back from the saved map (R2-ENGINE-2291, DIV-5752).
func TestSecondMapBlockingBrushAndRecord(t *testing.T) {
	const side = 32
	raw := secondFixtureMap()
	plane3 := alm.FileHeaderSize + 4*alm.RecordHeaderSize + 660 + 3*side*side
	held, moved, painted := 15*side+15, 15*side+17, 20*side+12
	raw[plane3+held] = 52
	x := secondTestInspector(t)
	d, err := x.inspect(raw, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	name := x.inspectionUTF8(x.word("editor.second.scenery"))
	rows := host.BrushObjects()
	if len(rows) != 2 || rows[0].Code != 0 || rows[1].Code == 0 || rows[1].Name != name || strings.ContainsAny(name, "0123456789") {
		t.Fatalf("the object rows are %+v, want the clear row and %q", rows, name)
	}
	if host.BrushObjectIcon(rows[1].Code) != nil {
		t.Fatal("the blocking row shows an object class picture")
	}
	detail := x.inspectionUTF8(x.word("editor.second.scenery.detail"))
	if r := recordByKind(t, d, ui.KindScenery, held); r.Label != name || !slices.Equal(r.Details, []string{detail}) {
		t.Fatalf("the type-3 record reads %q %q", r.Label, r.Details)
	}
	if d, err = host.Move(ui.KindScenery, held, image.Pt(17, 15)); err != nil {
		t.Fatalf("the blocking record does not move: %v", err)
	}
	if d, err = host.Paint(ui.BrushStroke{Plane: ui.BrushPlaneObjects, Value: rows[1].Code, Cells: []image.Point{{X: 12, Y: 20}}}); err != nil {
		t.Fatalf("the blocking brush does not paint: %v", err)
	}
	if r := recordByKind(t, d, ui.KindScenery, painted); r.Label != name {
		t.Fatalf("the painted cell reads %q", r.Label)
	}
	got := paintedSecond(t, host)
	if got.Overlay[held] != 0 || got.Overlay[moved] != 52 || got.Overlay[painted] != byte(rows[1].Code) {
		t.Fatalf("saved bytes: held %d, moved %d, painted %d", got.Overlay[held], got.Overlay[moved], got.Overlay[painted])
	}
	if _, err := host.Paint(ui.BrushStroke{Plane: ui.BrushPlaneObjects, Value: 0, Cells: []image.Point{{X: 12, Y: 20}}}); err != nil {
		t.Fatalf("the brush does not clear: %v", err)
	}
	if _, err := host.Delete(ui.KindScenery, moved); err != nil {
		t.Fatalf("the blocking record does not delete: %v", err)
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
