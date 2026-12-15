package ui

import (
	"againrom/internal/witness"
	"bytes"
	"image"
	"image/color"
	"testing"
)

// The saved crop is the frame's pixels scaled to exactly the size the kind
// takes: a 400x400 picture, red left of x 200 and blue from it, cut at a frame
// that spans the edge, keeps the edge where the scale puts it.
func TestPictureCropWritesTheFrameAtTheTargetSize(t *testing.T) {
	pic := image.NewRGBA(image.Rect(0, 0, 400, 400))
	for y := range 400 {
		for x := range 400 {
			if x < 200 {
				pic.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
			} else {
				pic.SetRGBA(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}
	want := image.Pt(72, 96)
	frame := image.Rect(100, 100, 244, 292)
	saved, err := cropPNG(pic, frame, want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := witness.Decode(bytes.NewReader(saved))
	if err != nil || got.Bounds().Size() != want {
		t.Fatalf("the crop is %v, %v; want a PNG of %v", got, err, want)
	}
	for _, c := range []struct {
		at   image.Point
		want color.RGBA
	}{{image.Pt(5, 5), color.RGBA{R: 255, A: 255}}, {image.Pt(40, 90), color.RGBA{R: 255, A: 255}}, {image.Pt(60, 5), color.RGBA{B: 255, A: 255}}, {image.Pt(70, 94), color.RGBA{B: 255, A: 255}}} {
		r, g, b, a := got.At(c.at.X, c.at.Y).RGBA()
		if have := (color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}); have != c.want {
			t.Errorf("pixel %v is %v, want %v", c.at, got.At(c.at.X, c.at.Y), c.want)
		}
	}
}

// The frame keeps the shape of the size the kind takes and stays inside the
// picture, whether it is dragged or sized past an edge.
func TestPictureCropFrameKeepsItsShapeInsideThePicture(t *testing.T) {
	pic := image.Rect(0, 0, 400, 300)
	unit := cropUnit(image.Pt(72, 96))
	if unit != image.Pt(3, 4) {
		t.Fatalf("the unit of 72x96 is %v, want 3x4", unit)
	}
	frame := cropStart(pic, unit)
	if frame != image.Rect(87, 0, 87+225, 300) {
		t.Fatalf("the first frame is %v", frame)
	}
	shape := func(f image.Rectangle) {
		t.Helper()
		if f.Dx()*unit.Y != f.Dy()*unit.X || f.Dx()%unit.X != 0 || !f.In(pic) || f.Empty() {
			t.Fatalf("the frame %v lost its shape or left the picture", f)
		}
	}
	shape(frame)
	small := image.Rect(100, 100, 148, 164)
	for _, d := range []image.Point{{-900, 0}, {900, 900}, {-3, -50}, {7, 0}} {
		moved := cropMove(small, pic, d)
		shape(moved)
		if moved.Size() != small.Size() {
			t.Fatalf("a move by %v changed the size to %v", d, moved.Size())
		}
	}
	for corner := range 4 {
		for _, to := range []image.Point{{-500, -500}, {900, 900}, {120, 130}, {101, 101}} {
			shape(cropResize(small, pic, unit, corner, to))
		}
	}
	if got := cropResize(small, pic, unit, 3, image.Pt(900, 900)); got.Min != small.Min {
		t.Fatalf("sizing the lower right corner moved the upper left to %v", got.Min)
	}
}
