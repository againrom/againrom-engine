package ui

import (
	"bytes"
	"image"
	"image/color"
	"strings"
	"testing"
)

type worldMapFillHost struct {
	*modesWorkspace
	world *InspectionWorldMap
}

func (h *worldMapFillHost) WorkspaceFields(scope string) []InspectionField {
	if scope != ModWorldMapScope {
		return h.modesWorkspace.WorkspaceFields(scope)
	}
	line := func(kind NoteKind, key, text string) InspectionField {
		return InspectionField{Key: key, ReadOnly: true, Text: true, TextValue: text, Note: kind,
			Lines: []InspectionLine{{Text: text}}}
	}
	return []InspectionField{
		{Key: "mission", Label: "Mission", Value: 20, Choices: []InspectionChoice{{Value: 20, Label: "20 Crossing"}}},
		{Key: "clear", Label: "Clear point", Action: true},
		line(NoteInfo, "party", "Party: 20 Crossing"),
		{Key: "passage", Label: "Passage", Value: 0, Choices: []InspectionChoice{{Value: 0, Label: "Default"}}},
		line(NoteInfo, "road", "The mission opens from the win of 19 Crossing, and the party walks from the town to the mission point."),
		{Key: "play", Label: "Test path", Action: true},
		{Key: "map", Label: "Map", Text: true, TextValue: "20 10,10", WorldMap: h.world},
	}
}

// The world map page's picture is the largest of its aspect the canvas view
// holds, and a mark stands at its map point scaled with it.
func TestWorldMapPageFillsItsView(t *testing.T) {
	e := modesWordsEditor(t, "workspace", "en", image.Pt(1920, 1080))
	picture := image.NewRGBA(image.Rect(0, 0, 640, 480))
	world := &InspectionWorldMap{Picture: picture, Marks: []WorldMapMark{
		{Number: 20, Label: "20", At: image.Pt(320, 240), Placed: true},
		{Town: 4, Label: "Lantern", At: image.Pt(100, 100), Placed: true},
		{Town: 2, Label: "Kaarg", At: image.Pt(500, 100), Placed: true, Fixed: true},
	}}
	host := &worldMapFillHost{modesWorkspace: e.doc.Edits.(*modesWorkspace), world: world}
	e.doc.Edits = host
	if err := e.Key("package"); err != nil {
		t.Fatal(err)
	}
	turnTo(t, e, modPageWorldMap)
	s, _, ok := e.modSpec()
	if !ok {
		t.Fatal("no spec")
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	f, _ := e.modWorldMapField()
	frame := worldMapFrameOf(s, f)
	if frame.Rect.Dy() != l.Canvas.Dy() && frame.Rect.Dx() != l.Canvas.Dx() {
		t.Fatalf("map %v fills neither the height nor the width of its view %v", frame.Rect, l.Canvas)
	}
	at := frame.Sheet(image.Pt(320, 240)).Add(l.Canvas.Min).Sub(l.CanvasAt)
	if part, _ := l.hit(at); part != popupCanvasBox && part != popupCanvasGround {
		t.Fatalf("a press on the mark at %v was not taken", at)
	}
	e.windowPress(popObject, at, false)
	if lantern, kaarg := s.carries(popupCanvasBox, 1), s.carries(popupCanvasBox, 2); !lantern || kaarg {
		t.Fatalf("can drag Lantern %t and Kaarg %t, want true and false", lantern, kaarg)
	}
	before := len(host.calls.lines)
	e.worldMapDrop(s, f, popupCarry{index: 1, at: at})
	got := host.calls.lines[before:]
	want := ` map "move town 4 `
	if len(got) != 1 || !strings.Contains(got[0], want) {
		t.Fatalf("drop logged %q, want one call holding %q", got, want)
	}
}

// The map picture is scaled once for a size and reused by every later
// composition; a new size scales it again.
func TestWorldMapPictureScaledOncePerSize(t *testing.T) {
	e := NewMapEditor(nil, nil, nil)
	m := &InspectionWorldMap{Picture: image.NewRGBA(image.Rect(0, 0, 640, 480))}
	room := image.Pt(1280, 960)
	first, _ := e.modWorldMap(m, room, true)
	second, _ := e.modWorldMap(m, room, true)
	if e.worldMapScaled.built != 1 || first.Picture != second.Picture {
		t.Fatalf("scaled %d times, want 1 and the same picture", e.worldMapScaled.built)
	}
	e.modWorldMap(m, image.Pt(960, 720), true)
	if e.worldMapScaled.built != 2 {
		t.Fatalf("scaled %d times after a new size, want 2", e.worldMapScaled.built)
	}
}

// A path preview composes a new picture each paint: the page redraws only what
// changed, and the result is the whole redraw, pixel for pixel.
func TestWorldMapPictureChangedPartMatchesWholeRedraw(t *testing.T) {
	a, b := image.NewRGBA(image.Rect(0, 0, 640, 480)), image.NewRGBA(image.Rect(0, 0, 640, 480))
	for i := range a.Pix {
		a.Pix[i] = byte(i * 7)
	}
	copy(b.Pix, a.Pix)
	b.Set(300, 200, color.RGBA{R: 255, A: 255})
	b.Set(310, 210, color.RGBA{G: 255, A: 255})
	rect := image.Rect(10, 20, 10+1000, 20+750)
	var w, whole worldMapScaled
	w.get(a, rect)
	got := w.get(b, rect)
	if w.built != 1 {
		t.Fatalf("the changed picture was scaled whole again: %d", w.built)
	}
	if want := whole.get(b, rect); !bytes.Equal(got.Pix, want.Pix) {
		t.Fatal("the patched picture differs from the whole redraw")
	}
}
