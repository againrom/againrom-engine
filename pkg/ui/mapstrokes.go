package ui

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

// strokeInk is the one white pixel every line is a quad of.
var strokeInk *ebiten.Image

func strokeSource() *ebiten.Image {
	if strokeInk == nil {
		pad := ebiten.NewImage(3, 3)
		pad.Fill(color.White)
		strokeInk = pad.SubImage(image.Rect(1, 1, 2, 2)).(*ebiten.Image)
	}
	return strokeInk
}

// strokes draws the legs as butt-ended quads in one call, from buffers the
// viewer keeps.
func (w windowMarks) strokes(legs []pathSegment) {
	v := w.v
	v.strokeVertices, v.strokeIndices = v.strokeVertices[:0], v.strokeIndices[:0]
	eachStroke(legs, func(s pathSegment, width float64, ink color.RGBA) {
		dx, dy := s.X1-s.X0, s.Y1-s.Y0
		length := math.Hypot(dx, dy)
		if length == 0 {
			return
		}
		nx, ny := -dy/length*width/2, dx/length*width/2
		at := uint32(len(v.strokeVertices))
		for _, p := range [4][2]float64{{s.X0 + nx, s.Y0 + ny}, {s.X0 - nx, s.Y0 - ny}, {s.X1 + nx, s.Y1 + ny}, {s.X1 - nx, s.Y1 - ny}} {
			v.strokeVertices = append(v.strokeVertices, ebiten.Vertex{
				DstX: float32(p[0]), DstY: float32(p[1]), SrcX: 1, SrcY: 1,
				ColorR: float32(ink.R) / 255, ColorG: float32(ink.G) / 255, ColorB: float32(ink.B) / 255, ColorA: float32(ink.A) / 255,
			})
		}
		v.strokeIndices = append(v.strokeIndices, at, at+1, at+2, at+1, at+2, at+3)
	})
	if len(v.strokeIndices) != 0 {
		w.dst.DrawTriangles32(v.strokeVertices, v.strokeIndices, strokeSource(), &strokeOptions)
	}
}

// strokeOptions reads the vertex colours as color.RGBA holds them.
var strokeOptions = ebiten.DrawTrianglesOptions{ColorScaleMode: ebiten.ColorScaleModePremultipliedAlpha}
