package ui

import (
	"image"
	"image/draw"
	"math"

	"againrom/pkg/render/backdrop"
	"againrom/pkg/render/terrain"

	"github.com/hajimehoshi/ebiten/v2"
)

// shroudShader is the per-pixel shroud pass over one terrain quad: the level
// of terrain.ShroudLevel, then the packed pixel looked up in row L of
// shroudTable (TERR-FOG-084). Level 0 leaves the pixel as it is. With
// Gradient set it darkens by the corner levels interpolated across the quad's
// two triangles instead. src is the destination position, read from the copy
// of the scene; image 1 is terrain.StepTexture, image 2 shroudTable.
const shroudShader = `//kage:unit pixels
package main

var GreenBits float
var Gradient float

func gradient(c, colour vec4, x, y, yTR, yBL, yBR float) vec4 {
	a := colour.x
	det := 32.0*yBR - 32.0*yTR
	if (32.0*y-yBR*x)*(yTR-yBR) >= 0.0 && det != 0.0 {
		u := (x*yBR - 32.0*y) / det
		w := (32.0*y - yTR*x) / det
		a = (1.0-u-w)*colour.x + u*colour.y + w*colour.w
	} else if yBL != 0.0 {
		u := x / 32.0
		w := (32.0*y - yBR*x) / (32.0 * yBL)
		a = (1.0-u-w)*colour.x + u*colour.w + w*colour.z
	}
	a = floor(clamp(a, 0.0, 1.0)*255.0+0.5) / 255.0
	return vec4(c.rgb*(1.0-a), a+c.a*(1.0-a))
}

func edge(near, far, i float, forward bool) float {
	d := abs(far - near)
	if d < 0.5 {
		return near
	}
	t := imageSrc1At(vec2(i, d) + imageSrc0Origin() + vec2(0.5))
	steps := floor(t.g*255.0 + 0.5)
	if forward {
		steps = floor(t.r*255.0 + 0.5)
	}
	return near + sign(far-near)*steps
}

func Fragment(dst vec4, src vec2, colour vec4, custom vec4) vec4 {
	c := imageSrc0At(src)
	i := clamp(floor(custom.x), 0.0, 31.0)
	yTR := floor(custom.z + 0.5)
	p := floor(custom.w + 0.5)
	yBL := mod(p, 1024.0) - 512.0
	yBR := floor(p/1024.0) - 512.0
	if Gradient == 1.0 {
		return gradient(c, colour, custom.x, custom.y, yTR, yBL, yBR)
	}
	top := edge(0.0, yTR, i, 0.0 < yTR)
	h := edge(yBL, yBR, i, yBL >= yBR) - top
	if h < 0.5 {
		return c
	}
	j := clamp(floor(custom.y)-top, 0.0, h-1.0)
	lv := floor(colour*16.0 + 0.5)
	lt := lv.x*512.0 + (lv.y-lv.x)*16.0*i
	lb := lv.z*512.0 + (lv.w-lv.z)*16.0*i
	step := sign(lb-lt) * floor((abs(lb-lt)+0.5)/h)
	level := clamp(floor((lt+256.0+j*step+0.5)/512.0), 0.0, 16.0)
	if level < 0.5 {
		return c
	}
	b := floor(c.rgb*255.0 + 0.5)
	g := floor(b.y / 4.0)
	rshift := 2048.0
	if GreenBits == 5.0 {
		g = floor(b.y / 8.0)
		rshift = 1024.0
	}
	packed := floor(b.x/8.0)*rshift + g*32.0 + floor(b.z/8.0)
	row := level - 1.0
	at := vec2(mod(packed, 256.0)+mod(row, 4.0)*256.0, floor(packed/256.0)+floor(row/4.0)*256.0)
	return vec4(imageSrc2At(at+imageSrc0Origin()+vec2(0.5)).rgb, c.a)
}`

var shroudProgram *ebiten.Shader

// shroudTarget takes the shroud pass's quads.
type shroudTarget interface {
	DrawTrianglesShader(vertices []ebiten.Vertex, indices []uint16, shader *ebiten.Shader, options *ebiten.DrawTrianglesShaderOptions)
}

// Shroud is composited over the complete world, including structure overhangs.
// TERR-FOG-083 supplies the four vertex levels; TERR-FOG-037 the span ramp
// and TERR-FOG-084 the table. DIV-2578, DIV-515.
func (v *Viewer) drawShroud(dst *ebiten.Image) {
	if len(v.fogPlane) == 0 || v.FogRevealed() {
		return
	}
	if shroudProgram == nil {
		var err error
		if shroudProgram, err = ebiten.NewShader([]byte(shroudShader)); err != nil {
			panic(err)
		}
	}
	if v.fogSteps == nil {
		v.fogSteps = ebiten.NewImageFromImage(terrain.StepTexture())
	}
	if p := v.dialogueBackdrop.policy; v.fogTable == nil || v.fogTableFormat != [2]uint8{uint8(p.Layout), uint8(p.Mode)} {
		dropLayerImage(&v.fogTable)
		v.fogTable = ebiten.NewImageFromImage(shroudTable(p.Layout, p.Mode))
		v.fogTableFormat = [2]uint8{uint8(p.Layout), uint8(p.Mode)}
	}
	ensureLayerImage(&v.fogCanvas, dst.Bounds().Size())
	var copyOp ebiten.DrawImageOptions
	copyOp.Blend = ebiten.BlendCopy
	v.fogCanvas.DrawImage(dst, &copyOp)
	v.drawShroudTiles(dst, &ebiten.DrawTrianglesShaderOptions{Blend: ebiten.BlendCopy,
		Images: [4]*ebiten.Image{v.fogCanvas, v.fogSteps, v.fogTable}, Uniforms: v.shroudUniforms()})
}

// shroudTable is rows 1 to 16 of the shroud table in layout and mode, each
// row the backdrop level table's texture, in a 4 by 4 grid of 256 by 256
// tiles in row order (TERR-FOG-084).
func shroudTable(layout backdrop.Layout, mode backdrop.Mode) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, 1024, 1024))
	for level := 1; level < terrain.ShroudLevels; level++ {
		l, err := backdrop.NewLevel(layout, mode, uint8(level))
		if err != nil {
			panic(err)
		}
		at := image.Pt((level-1)%4*256, (level-1)/4*256)
		draw.Draw(dst, image.Rectangle{Min: at, Max: at.Add(image.Pt(256, 256))}, l.Texture(), image.Point{}, draw.Src)
	}
	return dst
}

// shroudUniforms is the pass's pixel format and the game's shading of a quad.
func (v *Viewer) shroudUniforms() map[string]any {
	bits := float32(6)
	if v.dialogueBackdrop.policy.Layout == backdrop.RGB555 {
		bits = 5
	}
	return map[string]any{"GreenBits": bits, "Gradient": shroudEdgeGradient[v.missionScreen.ShroudEdge]}
}

// shroudEdgeGradient is the pass's Gradient uniform for each ShroudEdge.
var shroudEdgeGradient = [...]float32{ShroudEdgeRamp: 0, ShroudEdgeGradient: 1}

// drawShroudTiles submits every drawn cell with a shrouded corner as its
// terrain quad. A cell whose four corners are visible draws nothing
// (TERR-FOG-083).
func (v *Viewer) drawShroudTiles(dst shroudTarget, op *ebiten.DrawTrianglesShaderOptions) {
	v.forEachDrawnTile(func(col, row int) {
		if verts, ok := v.shroudVertices(col, row); ok {
			dst.DrawTrianglesShader(verts[:], quadIndices[:], shroudProgram, op)
		}
	})
}

// shroudVertices is cell (col,row)'s terrain quad as the shroud pass reads it:
// Src is the destination position; the colour holds the four corner levels
// over 16 in the order TL, TR, BL, BR; Custom0 and Custom1 are the corner's
// native column and row from the top-left corner; Custom2 is the top-right
// corner's row and Custom3 packs the bottom-left and bottom-right rows, each
// plus 512, in base 1024. It reports false for a cell with no shrouded corner.
func (v *Viewer) shroudVertices(col, row int) ([4]ebiten.Vertex, bool) {
	s := v.cellSpace()
	verts := s.vertices(v.cam, col, row)
	var lv [4]uint8
	var y [4]float32
	for i, p := range [4][2]int{{col, row}, {col + 1, row}, {col, row + 1}, {col + 1, row + 1}} {
		lv[i] = fogLevel(v.fogAt(p[0], p[1]))
		_, wy := s.corner(p[0], p[1])
		y[i] = float32(math.Round(wy))
	}
	if lv == ([4]uint8{}) {
		return verts, false
	}
	for i := range verts {
		verts[i].Custom0 = verts[i].SrcX
		verts[i].SrcX, verts[i].SrcY = verts[i].DstX, verts[i].DstY
		verts[i].ColorR, verts[i].ColorG = float32(lv[0])/16, float32(lv[1])/16
		verts[i].ColorB, verts[i].ColorA = float32(lv[2])/16, float32(lv[3])/16
		verts[i].Custom1 = y[i] - y[0]
		verts[i].Custom2 = y[1] - y[0]
		verts[i].Custom3 = (y[2] - y[0] + 512) + 1024*(y[3]-y[0]+512)
	}
	return verts, true
}
