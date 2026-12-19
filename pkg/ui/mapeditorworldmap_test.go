package ui

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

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
