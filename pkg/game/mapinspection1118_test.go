package game

import (
	"bytes"
	"encoding/binary"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"againrom/internal/synth"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// Independent physical ALM walk: no model locator, decoded Map or serializer.
func inspectionSectionOffsets(t *testing.T, b []byte) map[uint32]int {
	t.Helper()
	if len(b) < 20 {
		t.Fatal("short fixture")
	}
	result := map[uint32]int{}
	off := 20
	for n := uint32(0); n < binary.LittleEndian.Uint32(b[12:]); n++ {
		if off+20 > len(b) {
			t.Fatal("short record header")
		}
		size := int(binary.LittleEndian.Uint32(b[off+8:]))
		id := binary.LittleEndian.Uint32(b[off+12:])
		if size > len(b)-off-20 {
			t.Fatal("short record payload")
		}
		result[id] = off + 20
		off += 20 + size
	}
	return result
}

func movedBytes1118(t *testing.T, before, after []byte, index int, cell image.Point) {
	t.Helper()
	checkMovedMapBytes(t, before, after, index, cell)
}

func checkMovedMapBytes(t *testing.T, before, after []byte, index int, cell image.Point) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatalf("length changed %d -> %d", len(before), len(after))
	}
	off := inspectionSectionOffsets(t, before)[6] + index*70
	// Byte-by-byte, independent of MoveUnit's DWORD write: low fractional
	// bytes stay; only the next three bytes of each coordinate may change.
	want := append([]byte(nil), before...)
	for i, v := range []int{cell.X, cell.Y} {
		want[off+i*4+1] = byte(v)
		want[off+i*4+2] = byte(v >> 8)
		want[off+i*4+3] = byte(v >> 16)
	}
	for i := range before {
		if after[i] != want[i] {
			t.Fatalf("byte %#x: got %#x want %#x; editable span %#x..%#x", i, after[i], want[i], off, off+8)
		}
	}
}

func inspectionFixtureBytes(t *testing.T) []byte {
	t.Helper()
	b := synth.ALM(synth.ALMOptions{Width: 32, Height: 32, Type7Payload: triggerPayload1093(), Units: []synth.ALMUnit{{X: 11*256 + 128, Y: 12*256 + 255, ClassID: 300}, {X: 15*256 + 3, Y: 16*256 + 5, ClassID: 301}}})
	s := inspectionSectionOffsets(t, b)
	binary.LittleEndian.PutUint16(b[s[6]+0x40:], 2)
	binary.LittleEndian.PutUint32(b[s[6]+0x42:], 5)
	// Both units belong to a roster slot, so the save form leaves them be.
	binary.LittleEndian.PutUint32(b[s[6]+0x14:], 1)
	binary.LittleEndian.PutUint32(b[s[6]+70+0x14:], 1)
	appendSection := func(id uint32, payload []byte) {
		h := make([]byte, 20)
		binary.LittleEndian.PutUint32(h, 7)
		binary.LittleEndian.PutUint32(h[4:], 20)
		binary.LittleEndian.PutUint32(h[8:], uint32(len(payload)))
		binary.LittleEndian.PutUint32(h[12:], id)
		binary.LittleEndian.PutUint32(h[16:], 0xdeadbeef)
		b = append(append(b, h...), payload...)
		binary.LittleEndian.PutUint32(b[12:], binary.LittleEndian.Uint32(b[12:])+1)
	}
	units := append([]byte(nil), b[s[6]:s[6]+140]...)
	// Different overwritten coordinates ensure only the LAST type 6 changes.
	for i := 0; i < 8; i++ {
		b[s[6]+i] = 0x5a
	}
	appendSection(77, []byte("unknown physical payload"))
	appendSection(6, units)
	return append(b, []byte("uncounted trailer")...)
}

func openTestMapEditor(t *testing.T, b []byte) (*MapInspector, *ui.MapEditor, string) {
	t.Helper()
	// The fixture is a raw byte-level case with a script naming records it lacks;
	// it proves the save mechanics, so it reports with no rules.
	x := &MapInspector{tiles: &terrain.Tileset{}, rules: []mapRule{}}
	path := filepath.Join(t.TempDir(), "source.alm")
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	e := x.Editor()
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	e.Layout(1280, 800)
	e.Document().Viewer.SetFlat(true)
	closeMapPanel(t, e)
	return x, e, path
}

func point1118(e *ui.MapEditor, cell image.Point) image.Point {
	return e.CellPoint(cell)
}

func dragInspectionRecord(e *ui.MapEditor, from, to image.Point) {
	now := time.Unix(1, 0)
	clearCells(e, from, to)
	a, b := point1118(e, from), point1118(e, to)
	e.Pointer(ui.Input{CursorX: a.X, CursorY: a.Y, PrimaryDown: true}, now)
	e.Pointer(ui.Input{CursorX: b.X, CursorY: b.Y, PrimaryDown: true}, now)
	e.Pointer(ui.Input{CursorX: b.X, CursorY: b.Y}, now)
}

func TestMapEditor1118LosslessMoveUndoSaveAsFreshOpen(t *testing.T) {
	b := inspectionFixtureBytes(t)
	x, e, source := openTestMapEditor(t, b)
	e.Select(0, true)
	cam := *e.Document().Viewer.Camera()
	oldTrigger := inspectRecord1093(t, e.Document(), "Condition", 2)
	if len(oldTrigger.References) != 1 || oldTrigger.References[0].Targets[0].Cell != image.Pt(11, 12) {
		t.Fatal("fixture lacks Unit ID 2 reference")
	}
	dragInspectionRecord(e, image.Pt(11, 12), image.Pt(13, 14))
	d := e.Document()
	if !e.Dirty() || !d.Edits.CanUndo() || d.Edits.CanRedo() || e.Selected() != 0 || d.Records[0].Cell != image.Pt(13, 14) {
		t.Fatal("pointer move did not retain edited selection/history")
	}
	if !reflect.DeepEqual(cam, *d.Viewer.Camera()) {
		t.Fatal("unit drag panned or replaced camera")
	}
	movedBytes1118(t, b, d.SourceBytes, 0, image.Pt(13, 14))
	if text := inspectText1093(d.Records[0]); !strings.Contains(text, "X (raw): 3456") || !strings.Contains(text, "Y (raw): 3839") || d.Records[0].Warning == "" {
		t.Fatal("raw details or unresolved-art warning stale")
	}
	ref := inspectRecord1093(t, d, "Condition", 2).References[0]
	if ref.Targets[0].Cell != image.Pt(13, 14) {
		t.Fatal("trigger UnitID placement was not refreshed")
	}
	changed := append([]byte(nil), d.SourceBytes...)
	if err := e.Key("undo"); err != nil || e.Dirty() || !bytes.Equal(b, e.Document().SourceBytes) || e.Document().Edits.CanUndo() {
		t.Fatalf("one drag was not exactly one reversible edit: %v", err)
	}
	if err := e.Key("redo"); err != nil || !e.Dirty() || !bytes.Equal(changed, e.Document().SourceBytes) {
		t.Fatalf("redo not byte exact: %v", err)
	}
	before := e.Document()
	if err := e.Open(source); err != nil || e.Document() != before || !e.Dirty() {
		t.Fatal("dirty open silently discarded work")
	}
	_ = e.Key("escape")
	if err := e.Key("close"); err != nil || e.ExitAsked() {
		t.Fatal("native close discarded dirty work")
	}
	_ = e.Key("escape")
	// Save As onto the map's own file overwrites it as Save does.
	if saved, err := e.Document().Edits.SaveAs(source); err != nil || saved != source || e.Dirty() {
		t.Fatalf("Save As over the map's own file: %q %v", saved, err)
	}
	if !e.Document().Edits.CanUndo() {
		t.Fatal("Save As over the map's own file discarded history")
	}
	if got, err := os.ReadFile(source); err != nil || !bytes.Equal(got, savedMap(t, changed)) {
		t.Fatalf("Save As over the map's own file wrote wrong bytes: %v", err)
	}
	// Save writes the map's own file in place.
	target := source
	if err := e.Key("saveas"); err != nil || e.Dirty() {
		t.Fatalf("Save in place failed: %v", err)
	}
	if !e.Document().Edits.CanUndo() || e.Document().Source != target {
		t.Fatal("Save discarded history or retained wrong source")
	}
	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, savedMap(t, changed)) {
		t.Fatalf("saved wrong bytes: %v", err)
	}
	fresh := x.Editor()
	if err := fresh.Open(target); err != nil || fresh.Dirty() || fresh.Document().Edits.CanUndo() || !bytes.Equal(fresh.Document().SourceBytes, savedMap(t, changed)) || fresh.Document().Records[0].Cell != image.Pt(13, 14) {
		t.Fatalf("fresh editor reopen failed: %v", err)
	}
	_ = e.Key("undo")
	if !e.Dirty() {
		t.Fatal("undo after Save failed to become dirty")
	}
	_ = e.Key("redo")
	if e.Dirty() {
		t.Fatal("redo back to saved bytes stayed dirty")
	}
	_ = e.Key("undo")
	dragInspectionRecord(e, image.Pt(11, 12), image.Pt(14, 15))
	if e.Document().Edits.CanRedo() {
		t.Fatal("new edit did not truncate redo branch")
	}
	movedBytes1118(t, b, e.Document().SourceBytes, 0, image.Pt(14, 15))
}

func TestMapEditor1118CancelledAndNoopDragsKeepHistory(t *testing.T) {
	for _, mode := range []string{"click", "same-cell", "escape", "bar", "outside"} {
		t.Run(mode, func(t *testing.T) {
			b := inspectionFixtureBytes(t)
			_, e, _ := openTestMapEditor(t, b)
			e.Select(0, true)
			p := point1118(e, image.Pt(11, 12))
			now := time.Unix(1, 0)
			e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, now)
			switch mode {
			case "same-cell":
				p.X += 6
			case "escape":
				_ = e.Key("escape")
				p = point1118(e, image.Pt(14, 15))
			case "bar":
				p.Y = 2 // over the top bar, off the map
			case "outside":
				p.X = -10
			}
			e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, now)
			e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y}, now)
			if e.Dirty() || e.Document().Edits.CanUndo() || !bytes.Equal(b, e.Document().SourceBytes) {
				t.Fatal("cancel/no-op changed bytes or history")
			}
			// Release clears capture; the next valid drag must work normally.
			dragInspectionRecord(e, image.Pt(11, 12), image.Pt(13, 14))
			movedBytes1118(t, b, e.Document().SourceBytes, 0, image.Pt(13, 14))
		})
	}
}

func TestMapEditor1118MalformedBoundsAndNoopAreAtomic(t *testing.T) {
	b := inspectionFixtureBytes(t)
	_, e, _ := openTestMapEditor(t, b)
	d := e.Document()
	for _, cell := range []image.Point{image.Pt(-1, 4), image.Pt(32, 4), image.Pt(3, 32)} {
		if next, err := d.Edits.Move("Unit", 0, cell); err == nil || next != nil || d.Edits.CanUndo() || !bytes.Equal(b, d.SourceBytes) {
			t.Fatal("out-of-bounds accepted or changed history")
		}
	}
	if _, err := d.Edits.Move("Unit", 999, image.Pt(1, 1)); err == nil {
		t.Fatal("invalid file-order index accepted")
	}
	if next, err := d.Edits.Move("Unit", 0, image.Pt(11, 12)); err != nil || next != nil || d.Edits.CanUndo() {
		t.Fatal("no-op recorded")
	}
	bad := filepath.Join(t.TempDir(), "bad.alm")
	if err := os.WriteFile(bad, []byte("malformed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.Open(bad); err == nil || e.Document() != d {
		t.Fatal("malformed open was not atomic")
	}
}
