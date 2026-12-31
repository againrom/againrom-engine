// Package sprpack indexes drawings for native sprite sheets.
package sprpack

import (
	"fmt"
	"image"
	"image/color"

	"againrom/pkg/formats/spr16"
	"againrom/pkg/formats/spr256"
)

func FrameName(i int) string { return fmt.Sprintf("frame_%03d.png", i) }

type PixelError struct {
	Frame, X, Y int
	R, G, B, A  uint32
	cause       error
}

func (e *PixelError) Error() string {
	return fmt.Sprintf("frame %d pixel (%d,%d): %v", e.Frame, e.X, e.Y, e.cause)
}

type Overflow struct {
	Count, Frame, X, Y int
	Color              spr256.Color
}

func (e *Overflow) Error() string {
	return fmt.Sprintf("frames carry more than 256 distinct colours (no quantising); frame %d pixel (%d,%d) is #%02x%02x%02x (%d colours)", e.Frame, e.X, e.Y, e.Color.R, e.Color.G, e.Color.B, e.Count)
}

// WholePixel is the colour of c in 8 bits a channel and whether it is opaque.
// It refuses partial alpha and an opaque colour of 16 bits a channel that no
// colour of 8 bits equals.
func WholePixel(c color.Color) (color.NRGBA, bool, error) {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	r, g, b, a := c.RGBA()
	switch {
	case a == 0:
		return n, false, nil
	case a != 0xffff && a%0x101 == 0:
		return n, false, fmt.Errorf("alpha %d is neither transparent (0) nor opaque (255)", n.A)
	case a != 0xffff:
		return n, false, fmt.Errorf("16-bit alpha %d is neither transparent (0) nor opaque (65535)", a)
	case r%0x101 != 0 || g%0x101 != 0 || b%0x101 != 0:
		return n, false, fmt.Errorf("16-bit colour (%d,%d,%d) has no equal of 8 bits a channel; save the picture with 8 bits a channel", r, g, b)
	}
	return n, true, nil
}

// OpaquePixel reads one frame pixel, naming a refused one by frame and x,y.
func OpaquePixel(img image.Image, frame, x, y int) (color.NRGBA, bool, error) {
	b := img.Bounds()
	return framePixel(img.At(b.Min.X+x, b.Min.Y+y), frame, x, y)
}

func framePixel(v color.Color, frame, x, y int) (color.NRGBA, bool, error) {
	c, opaque, err := WholePixel(v)
	if err != nil {
		r, g, blue, a := v.RGBA()
		return c, false, &PixelError{frame, x, y, r, g, blue, a, err}
	}
	return c, opaque, nil
}

func coveragePixel(img image.Image, frame, x, y int) (color.NRGBA, error) {
	b := img.Bounds()
	v := img.At(b.Min.X+x, b.Min.Y+y)
	_, _, _, a := v.RGBA()
	if a == 0 {
		return color.NRGBA{}, nil
	}
	switch c := v.(type) {
	case color.NRGBA:
		c.A = spr16.Coverage(a)
		return c, nil
	case color.NRGBA64:
		c.A = 65535
		v = c
	}
	c, _, err := framePixel(v, frame, x, y)
	if err != nil {
		return c, err
	}
	c.A = spr16.Coverage(a)
	return c, nil
}

// Coverage frames carry the number of sixteenths in A until indexing.
func index(imgs []image.Image, coverage bool) ([][]color.NRGBA, spr256.Palette, error) {
	frames := make([][]color.NRGBA, len(imgs))
	for fi, img := range imgs {
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		px := make([]color.NRGBA, w*h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				var c color.NRGBA
				var err error
				if coverage {
					c, err = coveragePixel(img, fi, x, y)
				} else {
					c, _, err = OpaquePixel(img, fi, x, y)
				}
				if err != nil {
					return nil, spr256.Palette{}, err
				}
				px[y*w+x] = c
			}
		}
		frames[fi] = px
	}
	pal, overflow := spr256.BuildPalette(frames, 0, spr256.FirstSeen)
	if overflow != nil {
		for i, pixels := range frames {
			for k, p := range pixels {
				if p.A != 0 && p.R == overflow.R && p.G == overflow.G && p.B == overflow.B {
					w := imgs[i].Bounds().Dx()
					return nil, pal, &Overflow{pal.Colours, i, k % w, k / w, *overflow}
				}
			}
		}
	}
	return frames, pal, nil
}

func Indexed(imgs []image.Image) (*spr256.Sprite, error) {
	frames, pal, err := index(imgs, false)
	if err != nil {
		return nil, err
	}
	out := make([]spr256.Frame, len(imgs))
	for fi, img := range imgs {
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		pixels := make([]spr256.Pixel, w*h)
		for k, p := range frames[fi] {
			if p.A != 0 {
				pixels[k] = spr256.OpaquePixel(pal.Index(p))
			}
		}
		out[fi] = spr256.Frame{Width: w, Height: h, Pixels: pixels}
	}
	return &spr256.Sprite{HasPalette: true, Palette: pal.Entries, Frames: out}, nil
}

func Coverage(imgs []image.Image) (*spr16.SpriteA, error) {
	frames, pal, err := index(imgs, true)
	if err != nil {
		return nil, err
	}
	s := &spr16.SpriteA{Palette: append([]spr16.Color{}, pal.Entries...)}
	for i, img := range imgs {
		size := img.Bounds().Size()
		f := spr16.FrameA{Width: size.X, Height: size.Y, Pixels: make([]spr16.PixelA, len(frames[i]))}
		for j, c := range frames[i] {
			if c.A != 0 {
				f.Pixels[j] = spr16.PixelA{Index: pal.Index(c), Level: c.A - 1, Painted: true}
			}
		}
		s.Frames = append(s.Frames, f)
	}
	return s, nil
}
