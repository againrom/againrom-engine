package spr256_test

import (
	"testing"

	"againrom/pkg/formats/spr256"
)

// TestEncodeDecodeRoundTrip encodes synthetic frames of mixed sizes — a run
// longer than 63, a wholly transparent grid, an opaque index-0 pixel and an
// empty grid — and checks that Decode returns the same pixels, sizes, palette
// and HasPalette, with and without a palette.
func TestEncodeDecodeRoundTrip(t *testing.T) {
	palette := []spr256.Color{
		{R: 0x03, G: 0x02, B: 0x01},
		{R: 0x33, G: 0x22, B: 0x11},
		{R: 0xff, G: 0x00, B: 0x80},
	}
	wide := make([]spr256.Pixel, 70)
	for i := range wide {
		wide[i] = spr256.Pixel{Index: 9, Opaque: true}
	}
	mixed := []spr256.Pixel{
		{Index: 0, Opaque: true}, {}, {Index: 7, Opaque: true}, {Index: 7, Opaque: true},
		{}, {}, {}, {},
		{Index: 255, Opaque: true}, {Index: 1, Opaque: true}, {Index: 1, Opaque: true}, {Index: 1, Opaque: true},
	}
	frames := []spr256.Frame{
		{Width: 70, Height: 1, Pixels: wide},
		{Width: 3, Height: 5}, // wholly transparent, nil grid
		{Width: 4, Height: 3, Pixels: mixed},
		{Width: 0, Height: 0}, // empty grid
	}

	for _, hasPalette := range []bool{true, false} {
		s := &spr256.Sprite{HasPalette: hasPalette, Frames: frames}
		if hasPalette {
			s.Palette = palette
		}
		data, err := spr256.Encode(s)
		if err != nil {
			t.Fatalf("HasPalette=%t: Encode: %v", hasPalette, err)
		}
		got, err := spr256.Decode(data)
		if err != nil {
			t.Fatalf("HasPalette=%t: Decode: %v", hasPalette, err)
		}
		if got.HasPalette != hasPalette {
			t.Fatalf("HasPalette=%t: decoded HasPalette=%t", hasPalette, got.HasPalette)
		}
		if hasPalette {
			if len(got.Palette) != 256 {
				t.Fatalf("decoded palette has %d entries, want 256", len(got.Palette))
			}
			for i, want := range palette {
				if got.Palette[i] != want {
					t.Fatalf("palette[%d] = %+v, want %+v", i, got.Palette[i], want)
				}
			}
			for i := len(palette); i < 256; i++ {
				if got.Palette[i] != (spr256.Color{}) {
					t.Fatalf("palette[%d] = %+v, want zero", i, got.Palette[i])
				}
			}
		} else if got.Palette != nil {
			t.Fatalf("palette-less decode has palette %v, want nil", got.Palette)
		}
		if len(got.Frames) != len(frames) {
			t.Fatalf("HasPalette=%t: decoded %d frames, want %d", hasPalette, len(got.Frames), len(frames))
		}
		for i, want := range frames {
			f := got.Frames[i]
			if f.Width != want.Width || f.Height != want.Height {
				t.Fatalf("frame %d is %dx%d, want %dx%d", i, f.Width, f.Height, want.Width, want.Height)
			}
			count := want.Width * want.Height
			if len(f.Pixels) != count {
				t.Fatalf("frame %d has %d pixels, want %d", i, len(f.Pixels), count)
			}
			for j := 0; j < count; j++ {
				var wp spr256.Pixel
				if want.Pixels != nil {
					wp = want.Pixels[j]
				}
				if f.Pixels[j] != wp {
					t.Fatalf("frame %d pixel %d = %+v, want %+v", i, j, f.Pixels[j], wp)
				}
			}
		}
	}
}
