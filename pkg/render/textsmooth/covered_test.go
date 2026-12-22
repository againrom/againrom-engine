package textsmooth

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"againrom/pkg/render/text"
)

// Text a window covers leaves nothing on the window, at any scale, though the
// window's own text is painted over the same cells and its edge has the covered
// text's colour; the part of a glyph outside the window stays.
func TestCoveredTextLeavesNothingOnTheWindow(t *testing.T) {
	ink, ground := color.RGBA{200, 180, 90, 255}, color.RGBA{40, 40, 40, 255}
	window := image.Rect(5, 2, 24, 12)
	font := barFont()
	picture := func(below bool) (*image.RGBA, []text.DrawCall) {
		frame := image.NewRGBA(image.Rect(0, 0, 30, 16))
		draw.Draw(frame, frame.Rect, &image.Uniform{C: ground}, image.Point{}, draw.Src)
		return frame, text.RecordStream(func() {
			for y := 0; below && y < 14; y += 3 {
				font.Draw(frame, "AAAAAAAAA", 1, y, ink)
			}
			draw.Draw(frame, window, &image.Uniform{C: ink}, image.Point{}, draw.Src)
			draw.Draw(frame, window.Inset(1), &image.Uniform{C: ground}, image.Point{}, draw.Src)
			text.Cover(frame, window, nil, window.Min)
			font.Draw(frame, "AAAA", 7, 4, ink)
		})
	}
	for _, scale := range []float64{1, 1.5, 2} {
		var out [2]*image.RGBA
		for i, below := range []bool{true, false} {
			frame, calls := picture(below)
			kept := Settle(frame, calls)
			if whole := len(calls) - 1; below && (len(kept) <= 4 || len(kept) >= whole) {
				t.Fatalf("%d of %d glyphs kept, want the window's and those standing outside it", len(kept), whole)
			}
			out[i] = image.NewRGBA(image.Rect(0, 0, int(30*scale), int(16*scale)))
			for y := range out[i].Rect.Max.Y {
				for x := range out[i].Rect.Max.X {
					out[i].SetRGBA(x, y, frame.RGBAAt(int((float64(x)+0.5)/scale), int((float64(y)+0.5)/scale)))
				}
			}
			Composite(out[i], kept, scale, 0, 0)
		}
		for y := range out[0].Rect.Max.Y {
			for x := range out[0].Rect.Max.X {
				at := image.Pt(int((float64(x)+0.5)/scale), int((float64(y)+0.5)/scale))
				if got, want := out[0].RGBAAt(x, y), out[1].RGBAAt(x, y); at.In(window) && got != want {
					t.Fatalf("scale %v: the window holds %v at %v, %v with no text below it", scale, got, at, want)
				}
			}
		}
	}
}
