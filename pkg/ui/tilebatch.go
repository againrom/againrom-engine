package ui

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
)

// tileSheetSide is the side in pixels of the picture tileBatch copies the
// cell pictures into; tileSheetGap keeps one empty pixel between two of them.
const (
	tileSheetSide = 2048
	tileSheetGap  = 1
)

// tileBatch is the map editor's triangleTarget for the terrain pass. It
// copies each cell picture once into one sheet and gathers the tiles' quads
// into one vertex list, drawn in the order the tiles came: a frame of 65,536
// cells is one draw instead of one per cell. Each quad keeps its own corners,
// colours and texels; only the picture it samples is the sheet, where the
// texels stand at a whole-pixel offset. A call it cannot gather (another
// option set, a picture larger than the sheet) is drawn as it came, after
// what was gathered before it.
type tileBatch struct {
	dst    *ebiten.Image
	sheet  *ebiten.Image
	slots  map[*ebiten.Image]image.Point
	at     image.Point
	row    int
	verts  []ebiten.Vertex
	index  []uint32
	drawOp ebiten.DrawTrianglesOptions
	plain  *ebiten.DrawTrianglesOptions
}

// gather opens a pass onto dst.
func (b *tileBatch) gather(dst *ebiten.Image) {
	b.dst, b.plain = dst, nil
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
	base := uint32(len(b.verts))
	for _, v := range vertices {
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

// flush draws what was gathered.
func (b *tileBatch) flush() {
	if len(b.index) > 0 {
		b.drawOp = ebiten.DrawTrianglesOptions{Filter: ebiten.FilterNearest}
		b.dst.DrawTriangles32(b.verts, b.index, b.sheet, &b.drawOp)
	}
	b.verts, b.index = b.verts[:0], b.index[:0]
}

// slot is the offset from img's texels to the same texels in the sheet,
// copying img there the first time. A full sheet is drawn from, cleared and
// filled again; false when img cannot stand in the sheet.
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
	if b.at.X+w > tileSheetSide {
		b.at = image.Pt(0, b.at.Y+b.row+tileSheetGap)
		b.row = 0
	}
	if b.sheet == nil || b.at.Y+h > tileSheetSide {
		b.flush()
		if b.sheet == nil {
			b.sheet = ebiten.NewImage(tileSheetSide, tileSheetSide)
		} else {
			b.sheet.Clear()
		}
		b.slots, b.at, b.row = map[*ebiten.Image]image.Point{}, image.Point{}, 0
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

// drop releases the sheet.
func (b *tileBatch) drop() {
	dropLayerImage(&b.sheet)
	b.slots, b.at, b.row, b.dst = nil, image.Point{}, 0, nil
}
