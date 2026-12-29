package ui

import (
	"image"
	"testing"
	"time"
)

// A person window dragged past any edge still draws, face and doll cut, at
// every step of the way out: the press is held once and the window moved one
// drag of seven pixels at a time, drawn at each of the forty places it
// reaches.
func TestEditorPersonWindowDragPastEveryEdgeStillDraws(t *testing.T) {
	for _, d := range []image.Point{{0, 7}, {-7, 0}, {7, -7}} {
		t.Run(d.String(), func(t *testing.T) {
			e, host := popupEditor(t)
			_ = e.Open("popups")
			e.doc.Edits = &personPortraitProbe{&personSettingsProbe{&settingsPreviewProbe{popupHost: host}}}
			e.Layout(800, 600)
			selectUnitFull(e, 0, false)
			if _, _, ok := e.objectSpec(); !ok || !e.nativeUnitWindow() {
				t.Fatal("the person window is not open")
			}
			before, ok := e.FindControl(ControlQuery{Role: ControlTitle})
			if !ok {
				t.Fatal("no popup")
			}
			p := before.Min.Add(image.Pt(10, popupTopBand+2))
			at := func(k int) image.Point { return p.Add(d.Mul(k)) }
			now := time.Time{}
			e.Pointer(Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, now)
			for i := 1; i <= 40; i++ {
				q := at(i)
				e.Pointer(Input{CursorX: q.X, CursorY: q.Y, PrimaryDown: true}, now)
				if pic := e.ChromeImage(); pic == nil {
					t.Fatal("no picture at step", i)
				}
			}
			q := at(40)
			e.Pointer(Input{CursorX: q.X, CursorY: q.Y}, now)
			if r, ok := e.FindControl(ControlQuery{Role: ControlTitle}); !ok || !r.Overlaps(e.popupBounds()) {
				t.Fatalf("title row %v left the editor %v", r, e.popupBounds())
			}
		})
	}
}
