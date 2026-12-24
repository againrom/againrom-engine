package ui

import (
	"bytes"
	"image"
	"reflect"
	"testing"
	"time"
)

// stampedHost is a workspace host of two pages that names what it shows.
type stampedHost struct {
	*modesWorkspace
}

func (h *stampedHost) WorkspaceFields(scope string) []InspectionField {
	if scope == ModGlobalsScope {
		return []InspectionField{{Key: "gold", Label: "Gold", Text: true, TextValue: "10"}}
	}
	return h.modesWorkspace.WorkspaceFields(scope)
}

func (h *stampedHost) ListStamp(bool) any { return h.dirty }

func newStampedEditor(t *testing.T) *MapEditor {
	t.Helper()
	e, _ := newModesEditor(t, "workspace")
	h := &stampedHost{e.doc.Edits.(*modesWorkspace)}
	h.self, e.doc.Edits = h, h
	e.Layout(1280, 800)
	return e
}

// An idle frame and a pointer move build no description and no layout of
// the mod window and never compose the whole chrome, the windows drawn again
// alone are the ones a whole composition draws, and an edit has the window
// and the list of the mod beside it built once each.
func TestKeptWindowIsBuiltOnceUntilAnEdit(t *testing.T) {
	e := newStampedEditor(t)
	if err := e.Key("package"); err != nil {
		t.Fatal(err)
	}
	frame := func(p image.Point) *laidWindow {
		e.Pointer(Input{CursorX: p.X, CursorY: p.Y}, time.Unix(0, 0))
		e.windowCursor()
		e.chromePicture()
		s, _, ok := e.objectSpec()
		if !ok {
			t.Fatal("the mod window is shut")
		}
		return s.laid
	}
	r, _ := e.PopupRect()
	frame(r.Min)
	kept, builds := frame(r.Min), e.windows.builds
	composed, parts := e.chromeComposes, e.chromePartFrames
	s, _, _ := e.objectSpec()
	buttons := center(layoutPopup(s, e.font, e.bodyFont()).Buttons[0]).Y
	for i := range 60 {
		p := r.Min
		if i >= 30 {
			p = image.Pt(r.Min.X+r.Dx()*(i-30)/30, buttons)
		}
		if got := frame(p); got != kept || e.windows.builds != builds {
			t.Fatalf("frame %d at %v built %d descriptions", i, p, e.windows.builds-builds)
		}
	}
	if e.chromeComposes != composed || e.chromePartFrames == parts {
		t.Fatalf("the pointer composed the chrome %d times and redrew a window in %d frames", e.chromeComposes-composed, e.chromePartFrames-parts)
	}
	if !bytes.Equal(e.chromeSettled.pic.Pix, e.ChromeImage().Pix) {
		t.Fatal("the windows drawn again alone differ from a whole composition")
	}
	if _, err := e.doc.Edits.(*stampedHost).SetWorkspaceField("package", "title", "Lake"); err != nil {
		t.Fatal(err)
	}
	e.refreshModFields()
	if got := frame(r.Min); got == kept || e.windows.builds != builds+2 {
		t.Fatalf("an edit had the two windows built %d times, want 2", e.windows.builds-builds)
	}
}

// An open menu over other windows, the rows the pointer lights in it, a tip
// and the menu shut again each draw their own rectangle, and the chrome is
// the one a whole composition draws.
func TestChromeDrawsTheRectangleThatChanged(t *testing.T) {
	e := newStampedEditor(t)
	if err := e.Key("package"); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(0, 0)
	step := func(what string, in Input) {
		t.Helper()
		now = now.Add(time.Second)
		e.Pointer(in, now)
		e.chromePicture()
		if !bytes.Equal(e.chromeSettled.pic.Pix, e.ChromeImage().Pix) {
			t.Fatalf("%s: the chrome differs from a whole composition", what)
		}
	}
	step("open", Input{})
	r, ok := e.FindControl(ControlQuery{Role: ControlBar, Key: "file"})
	if !ok {
		t.Fatal("no file menu")
	}
	at := r.Min.Add(r.Size().Div(2))
	step("press", Input{CursorX: at.X, CursorY: at.Y, PrimaryDown: true})
	step("release", Input{CursorX: at.X, CursorY: at.Y})
	if _, open := e.openMenuEntry(); !open {
		t.Fatal("the menu did not open")
	}
	composed, parts := e.chromeComposes, e.chromePartFrames
	for i := range 12 {
		p := at.Add(image.Pt(0, 15*i))
		e.Pointer(Input{CursorX: p.X, CursorY: p.Y}, now)
		e.chromePicture()
	}
	if e.chromeComposes != composed || e.chromePartFrames == parts {
		t.Fatalf("the pointer in the menu composed the chrome %d times and drew a part in %d frames", e.chromeComposes-composed, e.chromePartFrames-parts)
	}
	step("menu row", Input{CursorX: at.X, CursorY: at.Y + 60})
	if err := e.Key("escape"); err != nil {
		t.Fatal(err)
	}
	step("shut", Input{CursorX: at.X, CursorY: at.Y + 60})
	w, _ := e.PopupRect()
	for i := range 40 {
		p := w.Min.Add(image.Pt(w.Dx()*(i%8)/8, w.Dy()*(i/8)/5))
		step("tip", Input{CursorX: p.X, CursorY: p.Y})
		step("tip", Input{CursorX: p.X, CursorY: p.Y})
	}
}

// After every kind of change a kept window is the one built afresh.
func TestKeptWindowEqualsAFreshOne(t *testing.T) {
	for name := range stateOutside {
		if _, ok := reflect.TypeFor[MapEditor]().FieldByName(name); !ok {
			t.Errorf("stateOutside names %q, no field of the editor", name)
		}
	}
	var none, first chromeDigest
	if none.sum(popupSpec{}) == first.sum(popupSpec{ButtonFocus: new(int)}) {
		t.Error("a focus on the first button leaves the digest as it was")
	}
	e := newStampedEditor(t)
	var last uint64
	check := func(what string, changes bool) {
		t.Helper()
		var d chromeDigest
		s, links, ok := e.objectSpec()
		kept := d.sum(bareSpec(s), links, ok)
		s, links, ok = e.objectSpecBuilt()
		if fresh := d.sum(bareSpec(s), links, ok); kept != fresh {
			t.Errorf("%s: the kept window differs from a fresh one", what)
		}
		if changes && kept == last {
			t.Errorf("%s: the window did not change", what)
		}
		last = kept
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	e.Select(0, true)
	check("a unit", true)
	e.obj.note = "refused"
	check("a note written in place", true)
	must(e.adoptEdit(e.doc.Edits.SetField(KindUnit, 0, "hp", 7)))
	check("an edit", true)
	must(e.Key("undo"))
	check("an undo", false)
	e.Select(1, true)
	check("another record", true)
	must(e.Key("package"))
	check("the mod window", true)
	e.obj.buf[0] = "elsewhere"
	check("a value typed in place", true)
	e.obj.fields[1].Label = "Renamed"
	check("a field written in place", true)
	e.turnModPage(-1)
	check("a page turn", true)
	h := e.doc.Edits.(*stampedHost)
	h.dirty = !h.dirty
	check("a change of the host", true)

	e = newStampedEditor(t)
	e.doc.Edits.(*stampedHost).graph = modesGraph()
	must(e.Key("package"))
	turnTo(t, e, modPageGraph)
	s, _, _ := e.objectSpec()
	if s.Canvas == nil {
		t.Fatal("the graph page has no canvas")
	}
	check("the graph", true)
	builds := e.windows.builds
	e.graphAt = s.Canvas.Sheet.Div(3)
	s, _, _ = e.objectSpec()
	if s.Canvas.At != e.graphAt || e.windows.builds != builds {
		t.Errorf("a scrolled graph stands at %v, want %v, and was built %d times", s.Canvas.At, e.graphAt, e.windows.builds-builds)
	}
	at := layoutPopup(s, e.font, e.bodyFont())
	s.laid = nil
	if fresh := layoutPopup(s, e.font, e.bodyFont()); at.CanvasAt != fresh.CanvasAt || !reflect.DeepEqual(at.CanvasBoxes, fresh.CanvasBoxes) {
		t.Error("the scrolled graph's boxes stand elsewhere than a fresh layout's")
	}
	check("a scrolled graph", true)
}
