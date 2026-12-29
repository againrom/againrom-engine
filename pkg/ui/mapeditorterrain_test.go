package ui

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"againrom/pkg/render/terrain"

	"github.com/hajimehoshi/ebiten/v2"
)

// terrainHost is a full host that also takes the whole-map commands and the
// area copy. Its height plane is alt; RandomHeights sets every height to the
// cells per hill modulo 128, so a test can name what the numbers then show. Its object
// plane is objects, none when nil.
type terrainHost struct {
	modesFull
	alt     []uint8
	objects []uint8
}

func (p *terrainHost) RandomTerrain() (*InspectionDocument, error) {
	return p.next("RandomTerrain")
}

func (p *terrainHost) RandomHeights(r Relief) (*InspectionDocument, error) {
	for i := range p.alt {
		p.alt[i] = uint8(r.Cells % 128)
	}
	return p.next("RandomHeights %d %d", r.Cells, r.Hollows)
}

func (p *terrainHost) ReliefDefaults() Relief   { return Relief{Cells: 64, Hollows: 50} }
func (p *terrainHost) CheckRelief(Relief) error { return nil }

func (p *terrainHost) ResizeMap(r MapResize) (MapResizeReport, *InspectionDocument, error) {
	d, err := p.next("ResizeMap %d %d", r.Width, r.Height)
	return MapResizeReport{}, d, err
}

// areaClip is the terrain host's area copy.
type areaClip struct {
	refs []RecordRef
	box  image.Rectangle
}

func (c areaClip) Len() int           { return len(c.refs) + 1 }
func (c areaClip) Patch() image.Point { return c.box.Size() }

func (p *terrainHost) CopyArea(refs []RecordRef, box image.Rectangle) (InspectionClip, string, error) {
	p.calls.add("CopyArea %v %v", refs, box)
	return areaClip{refs, box}, "area copied", nil
}

const terrainSide = 50

// terrainEditor opens a 50 x 50 map whose height at cell (x, y) is (3x+y)
// modulo 128 in a 1280 x 800 window, and returns the sources it was asked to
// open.
func terrainEditor(t *testing.T) (*MapEditor, *terrainHost, *[]string) {
	t.Helper()
	h := &terrainHost{alt: make([]uint8, terrainSide*terrainSide)}
	for i := range h.alt {
		h.alt[i] = uint8((3*(i%terrainSide) + i/terrainSide) % 128)
	}
	h.calls, h.self = &modesCalls{}, h
	h.doc = func(edits InspectionEdits) *InspectionDocument {
		g := terrain.Grid{Width: terrainSide, Height: terrainSide, Tiles: make([]uint16, terrainSide*terrainSide), Altitudes: slices.Clone(h.alt), Overlay: slices.Clone(h.objects)}
		v, err := NewViewer("terrain", g, &terrain.Tileset{})
		if err != nil {
			t.Fatal(err)
		}
		d := &InspectionDocument{Viewer: v, Source: "scenario/10.alm", Width: terrainSide, Height: terrainSide, SourceBytes: []byte("map"), Edits: edits}
		d.Records = []InspectionRecord{
			{Key: 1, Kind: "Unit", Index: 0, Section: 6, Cell: image.Pt(10, 10), Spatial: true, Size: image.Pt(1, 1)},
			{Key: 2, Kind: "Unit", Index: 1, Section: 6, Cell: image.Pt(30, 30), Spatial: true, Size: image.Pt(1, 1)},
		}
		for i, b := range h.objects {
			if b != 0 {
				d.Records = append(d.Records, InspectionRecord{Key: uint64(i + 100), Kind: "Scenery", Section: 3, Index: i, Cell: image.Pt(i%terrainSide, i/terrainSide), Spatial: true, Size: image.Pt(1, 1)})
			}
		}
		return d
	}
	var opened []string
	open := func(source string) (*InspectionDocument, error) {
		opened = append(opened, source)
		return h.doc(h), nil
	}
	e := NewMapEditor(panelFont(), nil, open)
	if err := e.Open("scenario/10.alm"); err != nil {
		t.Fatal(err)
	}
	e.Layout(1280, 800)
	return e, h, &opened
}

// Ctrl+E runs at once and says how to undo; Ctrl+Shift+R and its menu row
// open the settings window, which Apply leaves open and Cancel closes; a
// field that is not a number runs nothing and the window says why.
func TestRandomCommandsRunAtOnceAndThroughTheWindow(t *testing.T) {
	e, h, _ := terrainEditor(t)
	if err := e.Key("randomterrain"); err != nil || e.prompt.open() {
		t.Fatalf("random terrain left prompt %d (%v)", e.prompt.kind, err)
	}
	if s := e.statusText(); !strings.Contains(s, e.word("editor.random.terraindone")) {
		t.Fatalf("status %q", s)
	}
	_ = e.Key("randomheights")
	if e.prompt.kind != promptRelief || e.prompt.path != "64" {
		t.Fatalf("the window opened as prompt %d holding %q", e.prompt.kind, e.prompt.path)
	}
	_ = e.Key("clear")
	e.TextInput("-")
	_ = e.Key("enter")
	if e.prompt.kind != promptRelief || e.prompt.relief.note == "" {
		t.Fatalf("a field that is not a number: prompt %d, note %q", e.prompt.kind, e.prompt.relief.note)
	}
	_ = e.Key("clear")
	e.TextInput("20")
	_ = e.Key("tab")
	if e.prompt.field != 1 || e.prompt.relief.text[0] != "20" {
		t.Fatalf("tab moved to field %d keeping %q", e.prompt.field, e.prompt.relief.text[0])
	}
	_ = e.Key("enter")
	want := []string{"RandomTerrain", "RandomHeights 20 50"}
	if !slices.Equal(h.calls.lines, want) || e.prompt.kind != promptRelief {
		t.Fatalf("calls %q with prompt %d, want %q and the window", h.calls.lines, e.prompt.kind, want)
	}
	_ = e.Key("escape")
	if e.prompt.open() {
		t.Fatal("Escape left the window open")
	}
	var keys []string
	for _, it := range e.menuItems("tools") { // Owner item 3.
		keys = append(keys, it.key)
	}
	if !slices.Contains(keys, "randomterrain") || !slices.Contains(keys, "randomheights") {
		t.Fatalf("the Map menu holds %q", keys)
	}
	e.menuAct("randomheights")
	if e.prompt.kind != promptRelief || e.prompt.path != "20" {
		t.Fatalf("the Generate row opened prompt %d %q", e.prompt.kind, e.prompt.path)
	}
}

// boxDrag drags a plain selection box on the map from cell a to cell b.
func boxDrag(e *MapEditor, a, b image.Point) {
	now := time.Unix(1, 0)
	pa, pb := e.CellPoint(a), e.CellPoint(b)
	e.Pointer(Input{CursorX: pa.X, CursorY: pa.Y, PrimaryDown: true}, now)
	e.Pointer(Input{CursorX: pb.X, CursorY: pb.Y, PrimaryDown: true}, now)
	e.Pointer(Input{CursorX: pb.X, CursorY: pb.Y}, now)
}

// Ctrl+C after a selection box copies the box's terrain with its records,
// even when the box holds none, and the box stays outlined until the
// selection changes; with no box Ctrl+C copies the records alone.
func TestBoxCopyTakesTheTerrainUnderTheBox(t *testing.T) {
	e, h, _ := terrainEditor(t)
	e.ShowCell(image.Pt(10, 10))
	boxDrag(e, image.Pt(8, 8), image.Pt(12, 11))
	if e.selection.box != image.Rect(8, 8, 13, 12) || len(e.marqueeLines()) == 0 {
		t.Fatalf("the box is %v with %d outline lines", e.selection.box, len(e.marqueeLines()))
	}
	_ = e.Key("copy")
	_ = e.Key("enter")
	boxDrag(e, image.Pt(14, 14), image.Pt(15, 15))
	_ = e.Key("copy")
	_ = e.Key("enter")
	want := []string{"CopyArea [{Unit 0}] (8,8)-(13,12)", "CopyArea [] (14,14)-(16,16)"}
	if !slices.Equal(h.calls.lines, want) {
		t.Fatalf("calls %q, want %q", h.calls.lines, want)
	}
	e.ShowCell(image.Pt(40, 40))
	p := e.CellPoint(image.Pt(40, 40))
	e.Pointer(Input{CursorX: p.X, CursorY: p.Y}, time.Unix(1, 0))
	_ = e.Key("paste")
	e.Pointer(Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, time.Unix(1, 0))
	e.Pointer(Input{CursorX: p.X, CursorY: p.Y}, time.Unix(1, 0))
	if last := h.calls.lines[len(h.calls.lines)-1]; !strings.HasPrefix(last, "PasteRecords") {
		t.Fatalf("an area clip with no records did not paste: %q", h.calls.lines)
	}
	e.clearSelection()
	if !e.selection.box.Empty() || len(e.marqueeLines()) != 0 {
		t.Fatal("clearing the selection kept the box")
	}
	e.setSelection([]RecordRef{{"Unit", 1}})
	_ = e.Key("copy")
	if last := h.calls.lines[len(h.calls.lines)-1]; last != "CopyRecords [{Unit 1}]" {
		t.Fatalf("a copy with no box called %q", last)
	}
}

// heightAt is the number the cell corner at window point p shows: the
// stored height of the vertex whose corner is p, minus 64.
func heightAt(e *MapEditor, alt []uint8, p image.Point) (string, bool) {
	ox, oy := e.mapOrigin()
	for r := range terrainSide {
		for c := range terrainSide {
			x, y := e.corner(image.Pt(c, r))
			if image.Pt(int(float64(x)+ox)+1, int(float64(y)+oy)+1) == p {
				return strconv.Itoa(int(alt[r*terrainSide+c]) - 64), true
			}
		}
	}
	return "", false
}

// The height numbers are off by default; V turns them on, and each stands at
// its vertex's corner showing the stored height minus 64; zoomed out until a
// cell is narrower than a number, none is drawn; after a height edit they
// show the new heights; V turns them off.
func TestHeightNumbersShowTheVertexHeightMinus64(t *testing.T) {
	e, h, _ := terrainEditor(t)
	if rects, _ := e.HeightLabels(); len(rects) != 0 {
		t.Fatalf("%d numbers with the switch off", len(rects))
	}
	_ = e.Key("heightlabels")
	e.doc.Viewer.cam.Zoom = 2
	e.doc.Viewer.cam.Clamp()
	rects, texts := e.HeightLabels()
	if len(rects) < 50 {
		t.Fatalf("%d numbers at zoom 2", len(rects))
	}
	seen := map[string]bool{}
	for i, r := range rects {
		want, ok := heightAt(e, h.alt, r.Min)
		if !ok || texts[i] != want {
			t.Fatalf("number %d at %v shows %q; the vertex there shows %q (found %v)", i, r.Min, texts[i], want, ok)
		}
		seen[texts[i]] = true
	}
	if !seen["-64"] && !seen["-1"] && len(seen) < 10 {
		t.Fatalf("the numbers show %d values", len(seen))
	}
	e.doc.Viewer.cam.Zoom = 0.25
	rects, texts = e.HeightLabels()
	if len(rects) == 0 {
		t.Fatal("no numbers zoomed out")
	}
	k := vertexSpacing(t, e, rects)
	if k < 2 || k&(k-1) != 0 {
		t.Fatalf("zoomed out the numbers stand %d vertices apart, want a power of two above 1", k)
	}
	for i, r := range rects {
		if want, ok := heightAt(e, h.alt, r.Min); !ok || texts[i] != want {
			t.Fatalf("zoomed out, number %d shows %q; its vertex shows %q", i, texts[i], want)
		}
	}
	e.doc.Viewer.cam.Zoom = 2
	_ = e.Key("randomheights")
	_ = e.Key("clear")
	e.TextInput("90")
	_ = e.Key("enter")
	_ = e.Key("escape")
	e.doc.Viewer.cam.Zoom = 2
	e.doc.Viewer.cam.Clamp()
	_, texts = e.HeightLabels()
	if len(texts) == 0 {
		t.Fatal("no numbers after the height edit")
	}
	for _, s := range texts {
		if s != "26" {
			t.Fatalf("after setting every height to 90 a number shows %q", s)
		}
	}
	e.menuAct("heightlabels")
	if rects, _ := e.HeightLabels(); len(rects) != 0 {
		t.Fatal("the height numbers switch did not turn the numbers off")
	}
}

// The new-map question holds the starting height 64; Enter and the mode
// buttons open the new map at the typed height, the default leaving the
// source as it was; a height outside 0..126 keeps the question open and
// says why.
func TestNewMapQuestionTakesTheStartingHeight(t *testing.T) {
	e, _, opened := terrainEditor(t)
	ask := func(typed string) {
		t.Helper()
		e.askNewMode("new/80x80")
		if e.prompt.kind != promptNewMode || e.prompt.path != "64" {
			t.Fatalf("the question holds %q", e.prompt.path)
		}
		if typed != "" {
			_ = e.Key("clear")
			e.TextInput(typed)
		}
	}
	ask("")
	_ = e.Key("enter")
	ask("0")
	_ = e.newModeOpen(true)
	ask("126")
	_ = e.Key("enter")
	want := []string{"scenario/10.alm", "new/80x80", "new/80x80/altitude0/multiplayer", "new/80x80/altitude126"}
	if !slices.Equal(*opened, want) {
		t.Fatalf("opened %q, want %q", *opened, want)
	}
	for _, bad := range []string{"127", "-1", "high"} {
		ask(bad)
		_ = e.Key("enter")
		if e.prompt.kind != promptNewMode || !strings.Contains(e.message, bad) {
			t.Fatalf("height %q: prompt %d message %q", bad, e.prompt.kind, e.message)
		}
		s, _ := e.promptSpec()
		if !slices.Contains(s.Notes, e.message) {
			t.Fatalf("height %q: the question does not show %q", bad, e.message)
		}
		e.cancelPopup()
		e.message = ""
	}
	if len(*opened) != len(want) {
		t.Fatalf("a refused height opened a map: %q", *opened)
	}
	ask("40")
	s, _ := e.promptSpec()
	if len(s.Rows) != 1 || s.Rows[0].Value != "40" || s.Rows[0].Label != e.word("editor.newmap.height") {
		t.Fatalf("the question's rows %+v", s.Rows)
	}
}

// A record picked by a click or from the records list after a selection box
// is the selection now, not the box: Ctrl+C copies that record as at base,
// with no terrain; a box that is still the selection keeps copying its terrain.
func TestRecordPickedAfterABoxCopiesAsRecords(t *testing.T) {
	pick := map[string]func(e *MapEditor){
		"click": func(e *MapEditor) {
			e.ShowCell(image.Pt(30, 30))
			standAside(t, e)
			now := time.Unix(2, 0)
			p := e.CellPoint(image.Pt(30, 30))
			e.Pointer(Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, now)
			e.Pointer(Input{CursorX: p.X, CursorY: p.Y}, now)
		},
		"list": func(e *MapEditor) {
			if !e.Select(1, true) {
				t.Fatal("the list pick selected nothing")
			}
		},
	}
	for name, do := range pick {
		t.Run(name, func(t *testing.T) {
			e, h, _ := terrainEditor(t)
			e.ShowCell(image.Pt(10, 10))
			boxDrag(e, image.Pt(8, 8), image.Pt(12, 11))
			if e.selection.box.Empty() {
				t.Fatal("the box drag made no box")
			}
			do(e)
			if !e.selection.box.Empty() || len(e.marqueeLines()) != 0 {
				t.Fatalf("the box %v outlived the pick", e.selection.box)
			}
			_ = e.Key("copy")
			if last := h.calls.lines[len(h.calls.lines)-1]; last != "CopyRecords [{Unit 1}]" {
				t.Fatalf("copy after the pick called %q", last)
			}
		})
	}
}

// vertexSpacing is the largest power of two that divides the column and the
// row of every vertex a number in rects stands at, and fails when the numbers
// do not stand on every such vertex of the drawn area's rows and columns.
func vertexSpacing(t *testing.T, e *MapEditor, rects []image.Rectangle) int {
	t.Helper()
	ox, oy := e.doc.Viewer.place.Origin()
	at := map[image.Point]bool{}
	for _, r := range rects {
		at[r.Min] = true
	}
	k := 1 << 12
	for r := range terrainSide {
		for c := range terrainSide {
			x, y := e.corner(image.Pt(c, r))
			if !at[image.Pt(int(float64(x)+ox)+1, int(float64(y)+oy)+1)] {
				continue
			}
			for c%k != 0 || r%k != 0 {
				k /= 2
			}
		}
	}
	return k
}

// resizeDragHost records the MapResize of the one builder and answers a
// document of the requested sides.
type resizeDragHost struct {
	modesFull
	got  []MapResize
	w, h int
	// outside is what a smaller side leaves off the map.
	outside []MapResizeRecord
	// flagged, when set, is how many script nodes a cut leaves, removing none.
	flagged int
}

func (p *resizeDragHost) RandomTerrain() (*InspectionDocument, error) {
	return p.next("RandomTerrain")
}

func (p *resizeDragHost) RandomHeights(Relief) (*InspectionDocument, error) {
	return p.next("RandomHeights")
}

func (p *resizeDragHost) ReliefDefaults() Relief   { return Relief{} }
func (p *resizeDragHost) CheckRelief(Relief) error { return nil }

func (p *resizeDragHost) ResizeMap(r MapResize) (MapResizeReport, *InspectionDocument, error) {
	if r.Dry {
		if r.Crop && p.flagged > 0 {
			return MapResizeReport{Stays: p.outside, Flagged: p.flagged}, nil, nil
		}
		if r.Crop {
			return MapResizeReport{Removed: p.outside}, nil, nil
		}
		return MapResizeReport{Outside: p.outside}, nil, nil
	}
	p.got = append(p.got, r)
	p.w, p.h = r.Width, r.Height
	return MapResizeReport{}, p.doc(p.self), nil
}

func editorEdgeResizeHost(t *testing.T) (*MapEditor, *resizeDragHost) {
	t.Helper()
	h := &resizeDragHost{w: terrainSide, h: terrainSide}
	h.calls, h.self = &modesCalls{}, h
	h.doc = func(edits InspectionEdits) *InspectionDocument {
		v, err := NewViewer("resize", terrain.Grid{Width: h.w, Height: h.h, Tiles: make([]uint16, h.w*h.h)}, &terrain.Tileset{})
		if err != nil {
			t.Fatal(err)
		}
		return &InspectionDocument{Viewer: v, Source: "resize", Width: h.w, Height: h.h, SourceBytes: []byte("map"), Edits: edits}
	}
	e := NewMapEditor(panelFont(), nil, func(string) (*InspectionDocument, error) { return h.doc(h), nil })
	if err := e.Open("resize"); err != nil {
		t.Fatal(err)
	}
	e.Layout(1280, 800)
	return e, h
}

func editorEdgeWindowPoint(e *MapEditor, c, r int) image.Point {
	x, y := e.doc.Viewer.cellScreenCorner(c, r)
	ox, oy := e.mapOrigin()
	return image.Pt(int(x+ox), int(y+oy))
}

// A drag of the map's right edge by one cell grows the width with anchor X 0,
// and a drag of the top edge by one cell upward grows the height with anchor
// Y 2: both show the new size while dragging and pass the size and anchor
// through the one builder on release as one edit.
func TestMapEdgeDragResizesThroughTheOneBuilder(t *testing.T) {
	e, h := editorEdgeResizeHost(t)
	now := time.Unix(2, 0)
	step := int(terrain.CellSize*e.doc.Viewer.cam.Zoom + 0.5)
	if step < 1 {
		step = 1
	}
	pointer := func(p image.Point, down bool) {
		e.Pointer(Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: down}, now)
	}
	right := editorEdgeWindowPoint(e, e.doc.Width, e.doc.Height/2)
	pointer(right, true)
	if e.mapResizeDrag == nil {
		t.Fatal("a press on the right border grabbed nothing")
	}
	pointer(right.Add(image.Pt(step, 0)), true)
	if len(e.mapResizeLines()) == 0 {
		t.Fatal("the drag draws no outline of the new border")
	}
	if labels := e.mapLabelsOf(labelResize); len(labels) != 1 || labels[0].text != "51 x 50" {
		t.Fatalf("the drag labels %+v, want 51 x 50", labels)
	}
	if len(h.got) != 0 {
		t.Fatalf("the drag resized before release: %+v", h.got)
	}
	pointer(right.Add(image.Pt(step, 0)), false)
	if len(h.got) != 1 || h.got[0].Width != 51 || h.got[0].Height != 50 || h.got[0].Anchor != image.Pt(0, 0) {
		t.Fatalf("the right edge drag resized with %+v", h.got)
	}
	if e.doc.Width != 51 || e.doc.Height != 50 {
		t.Fatalf("after the right drag the map is %d x %d", e.doc.Width, e.doc.Height)
	}
	top := editorEdgeWindowPoint(e, e.doc.Width/2, 0)
	pointer(top, true)
	pointer(top.Add(image.Pt(0, -step)), true)
	if e.mapResizeDrag == nil || e.mapResizeDrag.width != 51 || e.mapResizeDrag.height != 51 {
		t.Fatalf("the top drag shows %+v", e.mapResizeDrag)
	}
	pointer(top.Add(image.Pt(0, -step)), false)
	if len(h.got) != 2 || h.got[1].Width != 51 || h.got[1].Height != 51 || h.got[1].Anchor != image.Pt(0, 2) {
		t.Fatalf("the top edge drag resized with %+v", h.got)
	}
	if e.doc.Width != 51 || e.doc.Height != 51 {
		t.Fatalf("after the top drag the map is %d x %d", e.doc.Width, e.doc.Height)
	}
	// A press on a record inside the border grab zone selects the record, not
	// the map edge: the click takes no resize and no resize drag starts.
	e.doc.Records = append(e.doc.Records, InspectionRecord{Kind: KindUnit, Index: 0, Spatial: true, Cell: image.Pt(e.doc.Width-1, e.doc.Height/2), Size: image.Pt(1, 1)})
	record := editorEdgeWindowPoint(e, e.doc.Width, e.doc.Height/2).Add(image.Pt(-3, step/2))
	pointer(record, true)
	if e.mapResizeDrag != nil {
		t.Fatalf("a press on the record near the border grabbed the map edge: %+v", e.mapResizeDrag)
	}
	pointer(record, false)
	if e.selected != len(e.doc.Records)-1 || len(h.got) != 2 {
		t.Fatalf("the press on the record near the border selected %d and resized with %+v", e.selected, h.got)
	}
}

// At the least zoom a map of the largest side stands with free room on all
// four sides. The top border shows the up-down pointer and, pulled in, previews the cut at
// the top. With a record outside, the release asks and changes nothing until
// the answer; the cut then leaves the bottom border where it stood on screen.
// Where the cut removes nothing and leaves script nodes, the question and the
// notice after it count them.
func TestMapEdgeCutAsksAndKeepsTheOtherSides(t *testing.T) {
	was := setEditorCursorShape
	setEditorCursorShape = func(ebiten.CursorShapeType) {}
	t.Cleanup(func() { setEditorCursorShape = was })
	e, h := editorEdgeResizeHost(t)
	h.w, h.h = 256, 256
	_ = e.adoptDocument(h.doc(h), nil, true)
	cam := e.doc.Viewer.cam
	cam.SetZoom(0.001)
	x0, y0 := e.doc.Viewer.cellScreenCorner(0, 0)
	x1, y1 := e.doc.Viewer.cellScreenCorner(h.w, h.h)
	if room := min(x0, y0, float64(cam.ViewW)-x1, float64(cam.ViewH)-y1); room < 16 {
		t.Fatalf("the least zoom leaves %v pixels of room around the map", room)
	}
	h.w, h.h = terrainSide, terrainSide
	_ = e.adoptDocument(h.doc(h), nil, true)
	e.Fit()
	h.outside = []MapResizeRecord{{Kind: KindUnit, Index: 7, Cellless: true}, {Kind: KindSack, From: image.Pt(12, 1)},
		{Kind: KindTrigger, Cellless: true}, {Kind: KindStock, Index: 1, Cellless: true},
		{Kind: KindStructure, From: image.Pt(3, 1)}, {Kind: KindShopStock, Cellless: true},
		{Kind: KindEnchantment, From: image.Pt(4, 1)}, {Kind: KindEnchantment, Index: 1, Cellless: true},
		{Kind: KindInnOffer, Cellless: true}, {Kind: KindScenery, Index: 52, From: image.Pt(2, 1)}, {Kind: KindScenery, Index: 53, From: image.Pt(3, 1)}}
	pointer := func(p image.Point, down bool) {
		e.Pointer(Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: down}, time.Unix(2, 0))
		e.windowCursor()
	}
	step := int(terrain.CellSize*e.doc.Viewer.cam.Zoom + 0.5)
	top := editorEdgeWindowPoint(e, e.doc.Width/2, 0)
	bottom := editorEdgeWindowPoint(e, 0, e.doc.Height)
	pointer(top, false)
	if e.cursorShape != ebiten.CursorShapeNSResize {
		t.Fatalf("the pointer over the top border is %v", e.cursorShape)
	}
	down := top.Add(image.Pt(0, 2*step))
	drag := func() {
		e.doc.Records = []InspectionRecord{{Kind: KindSack}, {Kind: KindTrigger}, {Kind: KindStock, Index: 1, HostID: 5},
			{Kind: KindUnit, Index: 7, Name: "Orc", ScriptID: 5},
			{Kind: KindStructure, ScriptID: 9, Label: "House"}, {Kind: KindShopStock, HostID: 9, Label: "shop 9"},
			{Kind: KindEnchantment, Spatial: true, Label: "Trap"}, {Kind: KindEnchantment, Index: 1, Label: "item recipe 2 / tag 0"},
			{Kind: KindInnOffer, HostID: 9}}
		e.doc.Script = &InspectionScriptModel{Triggers: []InspectionTrigger{{Record: 1, Name: "Deploy"}}}
		pointer(top, true)
		pointer(down, true)
		if e.mapResizeDrag == nil || e.cursorShape != ebiten.CursorShapeNSResize || e.mapResizeRect(e.mapResizeDrag) != image.Rect(0, 2, 50, 50) {
			t.Fatalf("the top drag shows %+v with pointer %v", e.mapResizeDrag, e.cursorShape)
		}
		pointer(down, false)
		if e.prompt.kind != promptResizeCrop || len(h.got) != 0 {
			t.Fatalf("the cut did not ask: prompt %v, resizes %+v", e.prompt.kind, h.got)
		}
	}
	drag()
	notes := e.prompt.resize.notes
	for i, want := range []string{": 1 (Orc)", ": 1 (cell 12,1)", "Deploy)", ": 1 (Orc)",
		": 1 (Structure 9: House)", ": 1 (Structure 9: House)", ": 2 (Trap, item recipe 2)",
		"Inn offers: 1 (Structure 9: House)", "Trees and other scenery: 2 (cell 2,1, cell 3,1)"} {
		if len(notes) != 11 || !strings.HasSuffix(notes[i+1], want) {
			t.Fatalf("the question says %q", notes)
		}
	}
	e.leave(leavePrompt)
	if len(h.got) != 0 || e.doc.Height != 50 {
		t.Fatalf("the refused cut resized %+v", h.got)
	}
	h.flagged = 2
	drag()
	left := fmt.Sprintf(e.word("editor.cropask.nodes"), 2, e.word("editor.tool.report"))
	if notes := e.prompt.resize.notes; len(notes) != 3 || notes[0] != fmt.Sprintf(e.word("editor.cropask.size"), 50, 48) || notes[1] != left {
		t.Fatalf("the question about script nodes alone says %q", notes)
	}
	e.resizeCropGo()
	if e.message != left {
		t.Fatalf("after the cut the editor says %q", e.message)
	}
	if len(h.got) != 1 || !h.got[0].Crop || h.got[0].Height != 48 || h.got[0].Anchor != image.Pt(0, 2) {
		t.Fatalf("the accepted cut resized with %+v", h.got)
	}
	if after := editorEdgeWindowPoint(e, 0, e.doc.Height); after.Sub(bottom).X != 0 || max(after.Y-bottom.Y, bottom.Y-after.Y) > 1 {
		t.Fatalf("the bottom border moved on screen from %v to %v", bottom, after)
	}
}
