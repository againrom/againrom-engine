package terrain

import (
	"image/color"
	"testing"
)

// A sheet with its own palette takes the light's tint before the doubling; a
// frame of the shared table takes none, and a hole stays a hole (SPR256-205).
func TestOwnPaletteEffectFrameTakesTheTint(t *testing.T) {
	raw := color.RGBA{R: 10, G: 200, B: 30, A: 255}
	at0 := []color.RGBA{{R: 20, G: 255, B: 60, A: 255}, {}}
	own := &EffectFrame{Width: 2, Height: 1, Pixels: at0, Own: []color.RGBA{raw, {}}}
	shared := &EffectFrame{Width: 2, Height: 1, Pixels: at0}
	tint := [3]uint8{5, 0, 40}
	got := own.Tinted(tint)
	if want := (color.RGBA{R: 30, G: 255, B: 140, A: 255}); got.RGBAAt(0, 0) != want || got.RGBAAt(1, 0) != (color.RGBA{}) {
		t.Fatalf("own %v %v, want %v and a hole", got.RGBAAt(0, 0), got.RGBAAt(1, 0), want)
	}
	if c := shared.Tinted(tint).RGBAAt(0, 0); c != at0[0] {
		t.Fatalf("shared %v, want %v", c, at0[0])
	}
}
