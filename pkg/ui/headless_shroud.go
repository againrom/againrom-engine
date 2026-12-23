package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	"againrom/pkg/render/backdrop"
	"againrom/pkg/render/terrain"

	"github.com/hajimehoshi/ebiten/v2"
)

// headlessShroudTarget runs the shroud pass on the CPU: each covered pixel
// takes black at alpha level*255/16, the level being terrain.ShroudLevel of
// the quad the vertices carry (shroudVertices). With shade set it takes
// shade's colour for the pixel instead.
type headlessShroudTarget struct {
	pixels *image.RGBA
	shade  func(x, y, level int) color.RGBA
	err    error
}

func (r *headlessShroudTarget) Fill(c color.Color) {
	draw.Draw(r.pixels, r.pixels.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
}

func (r *headlessShroudTarget) DrawTrianglesShader(vertices []ebiten.Vertex, indices []uint16, _ *ebiten.Shader, _ *ebiten.DrawTrianglesShaderOptions) {
	if r.err != nil {
		return
	}
	if len(indices)%3 != 0 || len(vertices) == 0 {
		r.err = fmt.Errorf("headless shroud: unsupported triangle indices")
		return
	}
	for _, v := range vertices {
		if math.IsNaN(float64(v.DstX)) || math.IsNaN(float64(v.DstY)) || math.IsInf(float64(v.DstX), 0) || math.IsInf(float64(v.DstY), 0) {
			r.err = fmt.Errorf("headless shroud: nonfinite triangle position")
			return
		}
	}
	q := vertices[0]
	lv := [4]uint8{uint8(math.Round(float64(q.ColorR) * 16)), uint8(math.Round(float64(q.ColorG) * 16)),
		uint8(math.Round(float64(q.ColorB) * 16)), uint8(math.Round(float64(q.ColorA) * 16))}
	yTR, p := int(math.Round(float64(q.Custom2))), int(math.Round(float64(q.Custom3)))
	yBL, yBR := p%1024-512, p/1024-512
	for i := 0; i < len(indices); i += 3 {
		if int(indices[i]) >= len(vertices) || int(indices[i+1]) >= len(vertices) || int(indices[i+2]) >= len(vertices) {
			r.err = fmt.Errorf("headless shroud: triangle index outside vertices")
			return
		}
		a, b, c := vertices[indices[i]], vertices[indices[i+1]], vertices[indices[i+2]]
		ax, ay, bx, by, cx, cy := float64(a.DstX), float64(a.DstY), float64(b.DstX), float64(b.DstY), float64(c.DstX), float64(c.DstY)
		den := (by-cy)*(ax-cx) + (cx-bx)*(ay-cy)
		if den == 0 {
			continue
		}
		box := image.Rect(int(math.Floor(min(ax, bx, cx))), int(math.Floor(min(ay, by, cy))), int(math.Ceil(max(ax, bx, cx))), int(math.Ceil(max(ay, by, cy)))).Intersect(r.pixels.Bounds())
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				px, py := float64(x)+0.5, float64(y)+0.5
				wa := ((by-cy)*(px-cx) + (cx-bx)*(py-cy)) / den
				wb := ((cy-ay)*(px-cx) + (ax-cx)*(py-cy)) / den
				wc := 1 - wa - wb
				if wa < -1e-9 || wb < -1e-9 || wc < -1e-9 {
					continue
				}
				col := min(max(int(math.Floor(wa*float64(a.Custom0)+wb*float64(b.Custom0)+wc*float64(c.Custom0))), 0), terrain.CellSize-1)
				row := int(math.Floor(wa*float64(a.Custom1) + wb*float64(b.Custom1) + wc*float64(c.Custom1)))
				level, ok := terrain.ShroudLevel(0, yTR, yBL, yBR, lv, col, row)
				switch {
				case !ok || level <= 0:
				case r.shade != nil:
					r.pixels.SetRGBA(x, y, r.shade(x, y, level))
				default:
					r.pixels.SetRGBA(x, y, color.RGBA{A: uint8((level*255 + 8) / 16)})
				}
			}
		}
	}
}

// paintHeadlessShroud is drawShroud on a CPU picture: each covered pixel is
// looked up in its level's table from a copy of the scene, so an edge two
// quads share is darkened once.
func (v *Viewer) paintHeadlessShroud(dst *image.RGBA) error {
	if len(v.fogPlane) == 0 || v.FogRevealed() {
		return nil
	}
	scene := image.NewRGBA(dst.Rect)
	copy(scene.Pix, dst.Pix)
	var tables [terrain.ShroudLevels]*backdrop.Lookup
	p := v.dialogueBackdrop.policy
	for level := range tables {
		var err error
		if tables[level], err = backdrop.NewLevel(p.Layout, p.Mode, uint8(level)); err != nil {
			return err
		}
	}
	r := headlessShroudTarget{pixels: dst, shade: func(x, y, level int) color.RGBA {
		return tables[level].Color(scene.RGBAAt(x, y))
	}}
	v.drawShroudTiles(&r, &ebiten.DrawTrianglesShaderOptions{Uniforms: v.shroudUniforms()})
	return r.err
}

// HeadlessShroudMask rasterizes the production shroud submissions at pixel
// centres: black with alpha level*255/16 where a level is drawn. The pass's
// table on the packed pixel, GPU edge coverage and rounding are not in it.
func (v *Viewer) HeadlessShroudMask() (*image.RGBA, error) {
	if v.cam.ViewW <= 0 || v.cam.ViewH <= 0 {
		return nil, fmt.Errorf("headless shroud: empty viewport")
	}
	r := headlessShroudTarget{pixels: image.NewRGBA(image.Rect(0, 0, v.cam.ViewW, v.cam.ViewH))}
	if len(v.fogPlane) > 0 && !v.FogRevealed() {
		v.drawShroudTiles(&r, &ebiten.DrawTrianglesShaderOptions{Uniforms: v.shroudUniforms()})
	}
	return r.pixels, r.err
}
