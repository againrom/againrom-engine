package ui

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

// tileSheetSide is the side in pixels of the picture tileBatch copies the
// drawn pictures into, tileSheetMax the side it may grow to; tileSheetGap
// keeps one empty pixel between two of them.
const (
	tileSheetSide = 2048
	tileSheetMax  = 4096
	tileSheetGap  = 1
)

// The corner orders of a gathered quad: a cell's corners split as
// quadIndices splits them, a picture's as DrawImage splits it.
var (
	cellSplit    = [6]uint32{0, 1, 3, 0, 3, 2}
	pictureSplit = [6]uint32{0, 1, 2, 1, 2, 3}
)

// tileBatch is the map editor's draw target for cells, sprites and lines. It
// copies each picture once into one sheet and gathers the quads into one
// vertex list, drawn in the order they came: a frame of 65,536 cells is one
// draw instead of one per cell. Each quad keeps its own corners, colours and
// texels; only the picture it samples is the sheet, where the texels stand
// at a whole-pixel offset. A cell draw it cannot gather (another option set,
// a picture larger than the sheet) is drawn as it came, after what was
// gathered before it. Vertex colours are premultiplied.
type tileBatch struct {
	dst   *ebiten.Image
	sheet *ebiten.Image
	slots map[*ebiten.Image]image.Point
	at    image.Point
	row   int
	side  int
	gen   int // changes when the sheet is cleared and older slots end
	verts []ebiten.Vertex
	index []uint32
	blend ebiten.Blend
	plain *ebiten.DrawTrianglesOptions
}

// gather opens a pass onto dst.
func (b *tileBatch) gather(dst *ebiten.Image) {
	b.dst, b.plain, b.blend = dst, nil, ebiten.Blend{}
	b.verts, b.index = b.verts[:0], b.index[:0]
}

// DrawTriangles gathers one tile's draw.
func (b *tileBatch) DrawTriangles(vertices []ebiten.Vertex, indices []uint16, img *ebiten.Image, options *ebiten.DrawTrianglesOptions) {
	var shift image.Point
	ok := b.plainNearest(options)
	if ok {
		shift, ok = b.slot(img)
	}
	if !ok {
		b.flush()
		b.dst.DrawTriangles(vertices, indices, img, options)
		return
	}
	b.under(ebiten.Blend{})
	base := uint32(len(b.verts))
	for _, v := range vertices {
		v.ColorR *= v.ColorA
		v.ColorG *= v.ColorA
		v.ColorB *= v.ColorA
		v.SrcX += float32(shift.X)
		v.SrcY += float32(shift.Y)
		b.verts = append(b.verts, v)
	}
	for _, i := range indices {
		b.index = append(b.index, base+uint32(i))
	}
}

// plainNearest reports the options the sheet's draw uses: the pixel filter
// and every other option at its zero value. The colour matrix is read once
// per options value of a pass.
func (b *tileBatch) plainNearest(o *ebiten.DrawTrianglesOptions) bool {
	if o == nil || o.Filter != ebiten.FilterNearest || o.Address != 0 || o.CompositeMode != 0 ||
		o.Blend != (ebiten.Blend{}) || o.ColorScaleMode != 0 || o.FillRule != 0 || o.AntiAlias || o.DisableMipmaps {
		return false
	}
	if o != b.plain {
		var identity ebiten.ColorM
		if o.ColorM.String() != identity.String() {
			return false
		}
		b.plain = o
	}
	return true
}

// under draws what was gathered under another blend and gathers under blend.
func (b *tileBatch) under(blend ebiten.Blend) {
	if b.blend != blend {
		b.flush()
		b.blend = blend
	}
}

// corners joins the last n quads' vertices into triangles.
func (b *tileBatch) corners(n int, order [6]uint32) {
	for base := uint32(len(b.verts) - 4*n); base < uint32(len(b.verts)); base += 4 {
		b.index = append(b.index, base+order[0], base+order[1], base+order[2], base+order[3], base+order[4], base+order[5])
	}
}

// picture gathers DrawImage of the src part of the sheet under g and the
// colour scale ink, with DrawImage's own corners.
func (b *tileBatch) picture(src image.Rectangle, g *ebiten.GeoM, ink [4]float32, blend ebiten.Blend) {
	ma, md := float32(g.Element(0, 0)-1)+1, float32(g.Element(1, 1)-1)+1
	mb, mc := float32(g.Element(0, 1)), float32(g.Element(1, 0))
	tx, ty := float32(g.Element(0, 2)), float32(g.Element(1, 2))
	if ma*md-mb*mc == 0 {
		return
	}
	b.under(blend)
	w, h := float32(src.Dx()), float32(src.Dy())
	ax, by, cx, dy := ma*w, mb*h, mc*w, md*h
	u0, v0, u1, v1 := float32(src.Min.X), float32(src.Min.Y), float32(src.Max.X), float32(src.Max.Y)
	b.verts = append(b.verts,
		ebiten.Vertex{DstX: pixelThird(tx), DstY: pixelThird(ty), SrcX: u0, SrcY: v0, ColorR: ink[0], ColorG: ink[1], ColorB: ink[2], ColorA: ink[3]},
		ebiten.Vertex{DstX: pixelThird(ax + tx), DstY: pixelThird(cx + ty), SrcX: u1, SrcY: v0, ColorR: ink[0], ColorG: ink[1], ColorB: ink[2], ColorA: ink[3]},
		ebiten.Vertex{DstX: pixelThird(by + tx), DstY: pixelThird(dy + ty), SrcX: u0, SrcY: v1, ColorR: ink[0], ColorG: ink[1], ColorB: ink[2], ColorA: ink[3]},
		ebiten.Vertex{DstX: pixelThird(ax + by + tx), DstY: pixelThird(cx + dy + ty), SrcX: u1, SrcY: v1, ColorR: ink[0], ColorG: ink[1], ColorB: ink[2], ColorA: ink[3]})
	b.corners(1, pictureSplit)
}

// put gathers DrawImage of img with its corner at the whole pixel at.
func (b *tileBatch) put(img *ebiten.Image, at image.Point) {
	var g ebiten.GeoM
	g.Translate(float64(at.X), float64(at.Y))
	shift, ok := b.slot(img)
	if !ok {
		b.flush()
		b.dst.DrawImage(img, &ebiten.DrawImageOptions{GeoM: g})
		return
	}
	b.picture(img.Bounds().Add(shift), &g, [4]float32{1, 1, 1, 1}, ebiten.Blend{})
}

// pixelThird is where DrawImage puts a corner: off the pixel centre, on
// about a third of a pixel. A gathered picture must land on the same pixels.
func pixelThird(x float32) float32 {
	ix := float32(int(x))
	if x < 0 && x != ix {
		ix--
	}
	switch frac := x - ix; {
	case frac < 3.0/16:
		return ix
	case frac < 8.0/16:
		return ix + 5.0/16
	case frac < 13.0/16:
		return ix + 11.0/16
	}
	return ix + 1
}

// stroke gathers vector.StrokeLine's one-pixel line without antialiasing;
// ink is a white pixel.
func (b *tileBatch) stroke(ink *ebiten.Image, s editorLine) {
	shift, ok := b.slot(ink)
	if !ok {
		return
	}
	var g ebiten.GeoM
	g.Scale(math.Hypot(float64(s.x1-s.x0), float64(s.y1-s.y0)), 1)
	g.Translate(0, -0.5)
	g.Rotate(math.Atan2(float64(s.y1-s.y0), float64(s.x1-s.x0)))
	g.Translate(float64(s.x0), float64(s.y0))
	var c ebiten.ColorScale
	c.ScaleWithColor(s.color)
	at := image.Rectangle{Max: image.Pt(1, 1)}.Add(shift)
	b.under(ebiten.Blend{})
	n := len(b.verts)
	b.picture(at, &g, [4]float32{c.R(), c.G(), c.B(), c.A()}, ebiten.Blend{})
	for i := n; i < len(b.verts); i++ {
		b.verts[i].SrcX, b.verts[i].SrcY = float32(at.Min.X)+0.5, float32(at.Min.Y)+0.5
	}
}

// flush draws what was gathered.
func (b *tileBatch) flush() {
	if len(b.index) > 0 {
		b.dst.DrawTriangles32(b.verts, b.index, b.sheet, &ebiten.DrawTrianglesOptions{
			Filter: ebiten.FilterNearest, ColorScaleMode: ebiten.ColorScaleModePremultipliedAlpha, Blend: b.blend})
	}
	b.verts, b.index = b.verts[:0], b.index[:0]
}

// slot is the offset from img's texels to the same texels in the sheet,
// copying img there the first time. A full sheet grows once, then is drawn
// from, cleared and filled again; false when img cannot stand in the sheet.
func (b *tileBatch) slot(img *ebiten.Image) (image.Point, bool) {
	if img == nil {
		return image.Point{}, false
	}
	r := img.Bounds()
	if at, ok := b.slots[img]; ok {
		return at.Sub(r.Min), true
	}
	w, h := r.Dx(), r.Dy()
	if w <= 0 || h <= 0 || w > tileSheetSide || h > tileSheetSide {
		return image.Point{}, false
	}
	b.ready()
	if b.at.X+w > b.side {
		b.at = image.Pt(0, b.at.Y+b.row+tileSheetGap)
		b.row = 0
	}
	if b.at.Y+h > b.side {
		b.flush()
		if old := b.sheet; b.side < tileSheetMax {
			b.side = tileSheetMax
			b.sheet = ebiten.NewImage(b.side, b.side)
			b.sheet.DrawImage(old, nil)
			old.Deallocate()
		} else {
			b.sheet.Clear()
			b.reset()
		}
	}
	at := b.at
	var op ebiten.DrawImageOptions
	op.GeoM.Translate(float64(at.X), float64(at.Y))
	b.sheet.DrawImage(img, &op)
	b.slots[img] = at
	b.at.X += w + tileSheetGap
	b.row = max(b.row, h)
	return at.Sub(r.Min), true
}

// ready makes the sheet when there is none.
func (b *tileBatch) ready() {
	if b.sheet == nil {
		b.side = tileSheetSide
		b.sheet = ebiten.NewImage(b.side, b.side)
		b.reset()
	}
}

// reset forgets every slot.
func (b *tileBatch) reset() {
	b.slots, b.at, b.row = map[*ebiten.Image]image.Point{}, image.Point{}, 0
	b.gen++
}

// drop releases the sheet.
func (b *tileBatch) drop() {
	dropLayerImage(&b.sheet)
	b.reset()
	b.side, b.dst = 0, nil
}
