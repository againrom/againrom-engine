package ui

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/terrain"
)

// HeadlessMapFrame composes a w by h map window centred on cell on the CPU:
// the production terrain triangles with their corner scales, then the
// production art and numeral submissions source-over with their colour scales, nearest
// sampling at pixel centres. Shroud, HUD, diagnostics and GPU blend modes are
// not composed. The camera is restored afterwards. The art submissions are
// returned with the frame.
func (v *Viewer) HeadlessMapFrame(cell image.Point, w, h int) (*image.RGBA, []HeadlessArtDraw, error) {
	saved := *v.cam
	defer func() { *v.cam = saved }()
	v.HeadlessCentreOn(cell, w, h)
	pix, draws, err := v.headlessMapLayers()
	if err != nil {
		return nil, nil, err
	}
	for _, p := range v.numeralPlacements() {
		draw.Draw(pix, p.Pic.Bounds().Add(p.At), p.Pic, p.Pic.Bounds().Min, draw.Over)
	}
	return pix, draws, nil
}

type headlessTerrainTarget struct {
	v       *Viewer
	pix     *image.RGBA
	sources map[*ebiten.Image]*image.RGBA
	err     error
}

func (r *headlessTerrainTarget) source(texture *ebiten.Image) *image.RGBA {
	if src := r.sources[texture]; src != nil {
		return src
	}
	for key, cached := range r.v.cache {
		if cached.img != texture {
			continue
		}
		src := r.v.set.Slot(key.slot).SubCell(key.sub)
		if src == nil {
			return nil
		}
		var dirt *image.Paletted
		if key.dirt != 0 {
			dirt = r.v.set.Dirt.SubCell(int(key.dirt) - 1)
		}
		pixels := paddedCellPixels(scorchedCellPixels(src, dirt, key.tint))
		r.sources[texture] = pixels
		return pixels
	}
	for key, cached := range r.v.denseCells {
		if cached.img == texture {
			r.sources[texture] = r.v.denseCellPixels(key)
			return r.sources[texture]
		}
	}
	return nil
}

func (r *headlessTerrainTarget) DrawTriangles(vertices []ebiten.Vertex, indices []uint16, texture *ebiten.Image, op *ebiten.DrawTrianglesOptions) {
	r.fill(vertices, indices, texture, op.Filter, [3]uint8{})
}

// drawGroundLayer draws the pixels of the ground layer img with draw, for the
// quads that read it.
func (r *headlessTerrainTarget) drawGroundLayer(img *ebiten.Image, draw func(triangleTarget)) {
	layer := &headlessTerrainTarget{v: r.v, pix: image.NewRGBA(img.Bounds()), sources: r.sources}
	draw(layer)
	r.sources[img] = layer.pix
	if layer.err != nil {
		r.err = layer.err
	}
}

// DrawTrianglesShader draws a dense ground cell by denseGroundShader's rule.
func (r *headlessTerrainTarget) DrawTrianglesShader(vertices []ebiten.Vertex, indices []uint16, _ *ebiten.Shader, op *ebiten.DrawTrianglesShaderOptions) {
	var tint [3]uint8
	for i, t := range op.Uniforms["Tint"].([]float32) {
		tint[i] = uint8(t)
	}
	r.fill(vertices, indices, op.Images[0], ebiten.FilterNearest, tint)
}

func (r *headlessTerrainTarget) fill(vertices []ebiten.Vertex, indices []uint16, texture *ebiten.Image, filter ebiten.Filter, tint [3]uint8) {
	src := r.source(texture)
	if src == nil {
		r.err = errors.New("headless map: unidentified terrain texture")
		return
	}
	for i := 0; i+2 < len(indices); i += 3 {
		a, b, c := vertices[indices[i]], vertices[indices[i+1]], vertices[indices[i+2]]
		ax, ay, bx, by, cx, cy := float64(a.DstX), float64(a.DstY), float64(b.DstX), float64(b.DstY), float64(c.DstX), float64(c.DstY)
		den := (by-cy)*(ax-cx) + (cx-bx)*(ay-cy)
		if den == 0 {
			continue
		}
		box := image.Rect(int(math.Floor(min(ax, bx, cx))), int(math.Floor(min(ay, by, cy))),
			int(math.Ceil(max(ax, bx, cx))), int(math.Ceil(max(ay, by, cy)))).Intersect(r.pix.Bounds())
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				px, py := float64(x)+0.5, float64(y)+0.5
				wa := ((by-cy)*(px-cx) + (cx-bx)*(py-cy)) / den
				wb := ((cy-ay)*(px-cx) + (ax-cx)*(py-cy)) / den
				wc := 1 - wa - wb
				if wa < -1e-9 || wb < -1e-9 || wc < -1e-9 {
					continue
				}
				at := func(a, b, c float32) float64 { return wa*float64(a) + wb*float64(b) + wc*float64(c) }
				s := samplePicture(src, at(a.SrcX, b.SrcX, c.SrcX), at(a.SrcY, b.SrcY, c.SrcY), filter)
				scale := func(i int, a, b, c float32) uint8 {
					ch := s[i]
					if tint[i] != 0 {
						ch = float64(terrain.TintChannel(uint8(ch), tint[i]))
					}
					return uint8(math.Round(min(255, max(0, ch*at(a, b, c)))))
				}
				r.pix.SetRGBA(x, y, color.RGBA{scale(0, a.ColorR, b.ColorR, c.ColorR), scale(1, a.ColorG, b.ColorG, c.ColorG),
					scale(2, a.ColorB, b.ColorB, c.ColorB), 255})
			}
		}
	}
}

// samplePicture is src at (x, y): the texel there, or, for FilterLinear, the
// mean of the four nearest by distance, src's edge texels repeated past it.
func samplePicture(src *image.RGBA, x, y float64, filter ebiten.Filter) [4]float64 {
	texel := func(x, y float64) [4]float64 {
		b := src.Rect
		c := src.RGBAAt(max(b.Min.X, min(b.Max.X-1, b.Min.X+int(math.Floor(x)))), max(b.Min.Y, min(b.Max.Y-1, b.Min.Y+int(math.Floor(y)))))
		return [4]float64{float64(c.R), float64(c.G), float64(c.B), float64(c.A)}
	}
	if filter != ebiten.FilterLinear {
		return texel(x, y)
	}
	x0, y0 := math.Floor(x-0.5), math.Floor(y-0.5)
	fx, fy := x-0.5-x0, y-0.5-y0
	var out [4]float64
	for _, p := range [4][3]float64{{0, 0, (1 - fx) * (1 - fy)}, {1, 0, fx * (1 - fy)}, {0, 1, (1 - fx) * fy}, {1, 1, fx * fy}} {
		for i, c := range texel(x0+p[0], y0+p[1]) {
			out[i] += c * p[2]
		}
	}
	return out
}

// compositeHeadlessArt draws one art submission source-over through its
// geometry's inverse and its colour scale. Above density 1 a picture that is
// not smoothed is read at the centre of each world pixel's block.
func compositeHeadlessArt(dst *image.RGBA, d HeadlessArtDraw) {
	inv := d.Geometry
	if !inv.IsInvertible() {
		return
	}
	inv.Invert()
	sb := d.Pixels.Bounds()
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range [4][2]float64{{0, 0}, {float64(sb.Dx()), 0}, {0, float64(sb.Dy())}, {float64(sb.Dx()), float64(sb.Dy())}} {
		x, y := d.Geometry.Apply(p[0], p[1])
		minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
	}
	block := 1
	if d.Filter != ebiten.FilterLinear {
		block = max(d.Density, 1)
	}
	centre := func(at int) float64 { return (math.Floor(float64(at)/float64(block)) + 0.5) * float64(block) }
	box := image.Rect(int(math.Floor(minX)), int(math.Floor(minY)), int(math.Ceil(maxX)), int(math.Ceil(maxY))).Inset(1 - block).Intersect(dst.Bounds())
	cs := [4]float64{float64(d.ColorScale.R()), float64(d.ColorScale.G()), float64(d.ColorScale.B()), float64(d.ColorScale.A())}
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			sx, sy := inv.Apply(centre(x), centre(y))
			if sx < 0 || sy < 0 || sx >= float64(sb.Dx()) || sy >= float64(sb.Dy()) {
				continue
			}
			src := samplePicture(d.Pixels, sx, sy, d.Filter)
			if src[3] == 0 {
				continue
			}
			for i := range src {
				src[i] *= cs[i]
			}
			o := dst.RGBAAt(x, y)
			keep := 1 - min(src[3], 255)/255
			mix := func(sc float64, dc uint8) uint8 { return uint8(math.Round(min(255, max(0, sc+float64(dc)*keep)))) }
			dst.SetRGBA(x, y, color.RGBA{mix(src[0], o.R), mix(src[1], o.G), mix(src[2], o.B), 255})
		}
	}
}

// HeadlessCentreOn puts a w by h zoom-1 camera on cell, as HeadlessMapFrame
// does, and leaves it there so HeadlessShroudMask and the art witnesses read
// the same view.
func (v *Viewer) HeadlessCentreOn(cell image.Point, w, h int) {
	v.cam.ViewW, v.cam.ViewH = w, h
	v.cam.SetZoom(1)
	v.cam.CenterOn(v.cellWorldCentre(cell))
	v.refreshHoverLighting()
}
