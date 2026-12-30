package ui

import (
	"image"

	"againrom/pkg/render/refraction"
	"github.com/hajimehoshi/ebiten/v2"
)

// backgroundDeformationDraw is one bend of the picture under it, in world
// pixels, each a square of Block by Block pixels of the target.
type backgroundDeformationDraw struct {
	Center  image.Point
	Clip    image.Rectangle
	Mapping *refraction.Map
	Block   int
}

var defaultDeformationMap = refraction.Picture7Map()

func (v *Viewer) deformationPlacement(b SpellBolt) (effectScreenRect, bool) {
	mapping := b.Mapping
	if mapping == nil {
		mapping = defaultDeformationMap
	}
	if !mapping.Valid() {
		return effectScreenRect{}, false
	}
	point := b.groundPoint()
	px, py := point.X, point.Y+v.spellBoltLift(b)-b.Raise
	x, y := v.cam.WorldToScreen(float64(px), float64(py))
	center := image.Pt(int(x), int(y))
	block := v.composedDensity()
	radius := (mapping.Size - 1) * block
	r := image.Rect(center.X-radius, center.Y-radius, center.X+radius+block, center.Y+radius+block)
	if r.Intersect(image.Rect(0, 0, v.cam.ViewW, v.cam.ViewH)).Empty() {
		return effectScreenRect{}, false
	}
	return effectScreenRect{screenRect: screenRect{X: float64(r.Min.X), Y: float64(r.Min.Y), W: float64(r.Dx()), H: float64(r.Dy())},
		Cell: b.Cell, Pass: b.Pass, Effect: b.Effect, Center: center, Mapping: mapping}, true
}

func (v *Viewer) drawBackgroundDeformation(target imageTarget, s effectScreenRect) {
	block := v.composedDensity()
	draw := backgroundDeformationDraw{Center: s.Center.Div(block), Clip: image.Rect(0, 0, v.cam.ViewW/block, v.cam.ViewH/block), Mapping: s.Mapping, Block: block}
	if cpu, ok := target.(interface {
		DrawBackgroundDeformation(backgroundDeformationDraw)
	}); ok {
		cpu.DrawBackgroundDeformation(draw)
		return
	}
	if gpu, ok := target.(*ebiten.Image); ok {
		drawBackgroundDeformationGPU(gpu, draw)
	}
}

var copyDeformationSnapshot = func(snapshot, target *ebiten.Image, region image.Rectangle) {
	snapshot.DrawImage(target.SubImage(region).(*ebiten.Image), nil)
}

var submitDeformationPixels = func(target, snapshot *ebiten.Image, vertices []ebiten.Vertex, indices []uint16, op *ebiten.DrawTrianglesOptions) {
	target.DrawTriangles(vertices, indices, snapshot, op)
}

func drawBackgroundDeformationGPU(target *ebiten.Image, draw backgroundDeformationDraw) {
	block, bounds := draw.Block, target.Bounds()
	bounds.Min, bounds.Max = bounds.Min.Div(block), bounds.Max.Div(block)
	samples := refraction.Resolve(draw.Mapping, draw.Center, draw.Clip.Intersect(bounds))
	region := refraction.SourceBounds(samples)
	if region.Empty() {
		return
	}
	snapshot := ebiten.NewImage(region.Dx()*block, region.Dy()*block)
	defer snapshot.Dispose()
	copyDeformationSnapshot(snapshot, target, image.Rectangle{Min: region.Min.Mul(block), Max: region.Max.Mul(block)})
	var op ebiten.DrawTrianglesOptions
	op.Filter, op.Blend = ebiten.FilterNearest, ebiten.BlendCopy
	for lo := 0; lo < len(samples); lo += 16383 {
		batch := samples[lo:min(lo+16383, len(samples))]
		vertices := make([]ebiten.Vertex, 4*len(batch))
		indices := make([]uint16, 6*len(batch))
		for i, sample := range batch {
			d, s := sample.Destination.Mul(block), sample.Source.Sub(region.Min).Mul(block)
			for k, corner := range [4]image.Point{{0, 0}, {block, 0}, {0, block}, {block, block}} {
				vertices[4*i+k] = ebiten.Vertex{DstX: float32(d.X + corner.X), DstY: float32(d.Y + corner.Y),
					SrcX: float32(s.X + corner.X), SrcY: float32(s.Y + corner.Y), ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1}
			}
			for k, index := range [6]uint16{0, 1, 2, 1, 3, 2} {
				indices[6*i+k] = uint16(4*i) + index
			}
		}
		submitDeformationPixels(target, snapshot, vertices, indices, &op)
	}
}
