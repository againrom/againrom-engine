package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	"againrom/pkg/render/terrain"

	"github.com/hajimehoshi/ebiten/v2"
)

// headlessShroudTarget runs the shroud pass on the CPU: each covered pixel
// takes black at alpha level*255/16, the level being terrain.ShroudLevel of
// the quad the vertices carry (shroudVertices), or with the Gradient uniform
// the corner levels over 16 interpolated across the triangle.
type headlessShroudTarget struct {
	pixels *image.RGBA
	err    error
}

func (r *headlessShroudTarget) Fill(c color.Color) {
	draw.Draw(r.pixels, r.pixels.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
}

func (r *headlessShroudTarget) DrawTrianglesShader(vertices []ebiten.Vertex, indices []uint16, _ *ebiten.Shader, op *ebiten.DrawTrianglesShaderOptions) {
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
	gradient := op != nil && op.Uniforms["Gradient"] == float32(1)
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
				if gradient {
					at := func(k uint16) float64 { return float64(lv[min(int(k), 3)]) / 16 }
					alpha := wa*at(indices[i]) + wb*at(indices[i+1]) + wc*at(indices[i+2])
					r.pixels.SetRGBA(x, y, color.RGBA{A: uint8(math.Round(min(max(alpha, 0), 1) * 255))})
					continue
				}
				col := min(max(int(math.Floor(wa*float64(a.Custom0)+wb*float64(b.Custom0)+wc*float64(c.Custom0))), 0), terrain.CellSize-1)
				row := int(math.Floor(wa*float64(a.Custom1) + wb*float64(b.Custom1) + wc*float64(c.Custom1)))
				if level, ok := terrain.ShroudLevel(0, yTR, yBL, yBR, lv, col, row); ok && level > 0 {
					r.pixels.SetRGBA(x, y, color.RGBA{A: uint8((level*255 + 8) / 16)})
				}
			}
		}
	}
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
