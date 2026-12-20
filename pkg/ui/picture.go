package ui

import (
	"image"
	"image/color"
	"image/draw"
)

// pictureBlend is how drawPicture combines a source pixel with the
// destination pixel under it.
type pictureBlend uint8

const (
	// pictureSrc replaces the destination with the source, alpha included.
	pictureSrc pictureBlend = iota
	// pictureOver is image/draw's source-over.
	pictureOver
	// pictureOverBytes is source-over on premultiplied 8-bit channels: a clear
	// source pixel is skipped, an opaque one is copied, and a translucent one
	// adds source + destination*(255-alpha)/255 per channel, with no divide
	// and no unpremultiply: pkg/game resolves a .16a's coverage into the
	// colour at load, a .256 arrives opaque, and Go's RGBA is premultiplied.
	// Composed figures and speaker faces are mostly transparent canvas, so
	// they composite over the ground rather than copy it. Its rounding
	// differs from pictureOver's 16-bit arithmetic.
	pictureOverBytes
	// pictureKeyBlack copies every source pixel except pure RGB black, the
	// source screens' one transparency convention; rectangular backgrounds
	// stay native artwork.
	pictureKeyBlack
	// pictureKeyAlpha copies every source pixel whose alpha is not zero,
	// unblended.
	pictureKeyAlpha
)

// drawPicture is the one picture copy: src with its top-left corner at at,
// keeping only what lands inside clip and dst, combined by blend. A caller
// that wants a window of a picture places the whole picture so the window
// lands where it should and clips to the window.
func drawPicture(dst *image.RGBA, src image.Image, at image.Point, clip image.Rectangle, blend pictureBlend) {
	if dst == nil || src == nil {
		return
	}
	pic, isRGBA := src.(*image.RGBA)
	if isRGBA && pic == nil {
		return
	}
	b := src.Bounds()
	r := image.Rectangle{Min: at, Max: at.Add(b.Size())}.Intersect(clip).Intersect(dst.Bounds())
	if r.Empty() {
		return
	}
	sp := b.Min.Add(r.Min.Sub(at))
	switch blend {
	case pictureSrc:
		draw.Draw(dst, r, src, sp, draw.Src)
		return
	case pictureOver:
		draw.Draw(dst, r, src, sp, draw.Over)
		return
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		sy := sp.Y + y - r.Min.Y
		for x := r.Min.X; x < r.Max.X; x++ {
			sx := sp.X + x - r.Min.X
			if blend == pictureKeyBlack {
				c := src.At(sx, sy)
				if cr, cg, cb, _ := c.RGBA(); cr|cg|cb != 0 {
					dst.Set(x, y, c)
				}
				continue
			}
			var c color.RGBA
			if pic != nil {
				c = pic.RGBAAt(sx, sy)
			} else {
				c = color.RGBAModel.Convert(src.At(sx, sy)).(color.RGBA)
			}
			switch {
			case c.A == 0:
			case c.A == 0xff || blend == pictureKeyAlpha:
				dst.SetRGBA(x, y, c)
			default:
				d, inv := dst.RGBAAt(x, y), uint32(0xff-c.A)
				dst.SetRGBA(x, y, color.RGBA{
					R: c.R + uint8(uint32(d.R)*inv/0xff),
					G: c.G + uint8(uint32(d.G)*inv/0xff),
					B: c.B + uint8(uint32(d.B)*inv/0xff),
					A: c.A + uint8(uint32(d.A)*inv/0xff),
				})
			}
		}
	}
}
