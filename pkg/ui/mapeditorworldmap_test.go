package ui

import (
	"image"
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
