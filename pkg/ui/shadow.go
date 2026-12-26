package ui

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/terrain"
)

// Shadows retain their frame, shear, cull and blend from 0102. Each admitted
// shadow carries its category/cell key so drawArt can place it in the accepted
// composition instead of draining a single frame-wide shadow band.

type shadowDraw struct {
	screenRect
	order    artOrder
	Frame    *terrain.StaticFrame
	Alpha    float32
	Slope    float64
	PivotRow int
	Mirror   bool
	// Unit is the casting entity's ID when Cast is set.
	Unit uint32
	Cast bool
	// Second marks a caster's second silhouette; Flat one drawn by the
	// translated arm.
	Second, Flat bool
	// World is the world rectangle the shadow was culled on.
	World image.Rectangle
}

func shadowWiden(rect image.Rectangle, slope float64, pivotRow int) image.Rectangle {
	if rect.Dy() <= 0 {
		return rect
	}
	top := terrain.ShadowRowOffset(slope, pivotRow, 0)
	bottom := terrain.ShadowRowOffset(slope, pivotRow, rect.Dy()-1)
	lo, hi := top, bottom
	if lo > hi {
		lo, hi = hi, lo
	}
	return image.Rect(rect.Min.X+lo, rect.Min.Y, rect.Max.X+hi, rect.Max.Y)
}

func (v *Viewer) shadowDraws() []shadowDraw {
	if v.graphics.HideShadows {
		return nil
	}
	sun := v.Sun()
	theta := sun.Theta
	if v.shadowTheta != nil {
		theta = *v.shadowTheta
	}
	zoom := v.cam.Zoom
	slope := terrain.ShadowSlope(theta)
	var out []shadowDraw

	submit := func(rect image.Rectangle, frame *terrain.StaticFrame, alpha float32, mirror bool, slope float64, order artOrder) {
		pivotRow := terrain.ShadowPivotRow(frame)
		wide := shadowWiden(rect, slope, pivotRow)
		if _, ok := spriteScreenRect(wide, v.cam); !ok {
			return
		}
		originX := float64(rect.Min.X) + slope*float64(pivotRow)
		sx, sy := v.cam.WorldToScreen(originX, float64(rect.Min.Y))
		out = append(out, shadowDraw{
			order:      order,
			screenRect: screenRect{X: sx, Y: sy, W: float64(frame.Width) * zoom, H: float64(frame.Height) * zoom},
			Frame:      frame,
			Alpha:      alpha,
			Slope:      slope,
			PivotRow:   pivotRow,
			Mirror:     mirror,
			World:      wide,
		})
	}

	// The soft edge of an object or a structure casts too, at the smaller
	// level, while Smoothing is on (TERR-STRUCT-103, R2-ENGINE-6120,
	// R2-ENGINE-6350).
	edge := func(at image.Point, f *terrain.StaticFrame, mirror bool, order artOrder) {
		b := f.Boundary
		if b == nil || !v.graphics.Smoothing || b.Width <= 0 || b.Height <= 0 {
			return
		}
		dx, dy := pairShift(staticScreenRect{Frame: f}, b)
		at = at.Add(image.Pt(dx, dy))
		submit(image.Rectangle{Min: at, Max: at.Add(image.Pt(b.Width, b.Height))}, b,
			float32(terrain.ShadowLevel(sun, terrain.ShadowUnit))/16, mirror, slope, order)
	}

	if v.showStaticArt {
		alpha := float32(terrain.ShadowLevel(sun, terrain.ShadowObject)) / 16
		originY := 0
		if v.Mode() == ModeDisplaced {
			originY = v.proj.MinV
		}
		for i, p := range v.staticPlacements() {
			shadow, ok := terrain.ObjectShadowPlace(p, theta, originY)
			if !ok || shadow.Frame.Width <= 0 || shadow.Frame.Height <= 0 {
				continue
			}
			order := artOrder{phase: artMainCell, cell: p.Cell, rank: 4, index: i}
			submit(shadow.Rect(), shadow.Frame, alpha, shadow.Mirror, slope, order)
			edge(shadow.TopLeft, shadow.Frame, shadow.Mirror, order)
		}
	}

	if v.showStructureArt {
		alpha := float32(terrain.ShadowLevel(sun, terrain.ShadowObject)) / 16
		for i, p := range v.structurePlacements() {
			shadow, ok := terrain.StructureShadowPlace(p, theta)
			if !ok || shadow.Frame.Width <= 0 || shadow.Frame.Height <= 0 {
				continue
			}
			order := artOrder{phase: artStructureShadow, cell: p.Cell, index: i}
			submit(shadow.Rect(), shadow.Frame, alpha, false, slope, order)
			edge(shadow.TopLeft, shadow.Frame, false, order)
		}
	}

	// A sack's shadow is both its sheets, whatever Smoothing says
	// (R2-ENGINE-6023, ANIM-575), each at its unit counterpart's level.
	for i, p := range v.sackLayer() {
		sheets := [...]*terrain.StaticFrame{terrain.ShadowObject: p.Frame, terrain.ShadowUnit: v.sackBoundaries[p.Frame]}
		for _, kind := range [...]terrain.ShadowKind{terrain.ShadowObject, terrain.ShadowUnit} {
			f := sheets[kind]
			if f == nil || f.Width <= 0 || f.Height <= 0 {
				continue
			}
			shadow := terrain.UnitShadowPlace(p, theta, 0)
			shadow.TopLeft = shadow.TopLeft.Add(image.Pt(p.Frame.Width/2-f.Width/2, p.Frame.Height/2-f.Height/2))
			shadow.Frame = f
			submit(shadow.Rect(), f, float32(terrain.ShadowLevel(sun, kind))/16, false, slope,
				artOrder{phase: artMainCell, cell: p.Cell, rank: 2, index: i})
		}
	}

	// A unit's shadow is up to two silhouettes (TERR-191): the drawn sheet's
	// frame at the object-path level, then the paired spritesb frame at the
	// unit-path level when Smoothing is on. An invisible unit casts a shadow
	// only for a player its owner shares sight with, one silhouette at the
	// paler unit-path level (R2-ENGINE-7542).
	// A CAirUnit's silhouettes are translated and not sheared (TERR-193).
	sprites, _, marked := v.entityLayer()
	displaced := v.Mode() == ModeDisplaced
	shear16 := terrain.ShadowShear16(theta)
	for i, p := range sprites {
		e := marked[i]
		if e.NoShadow || e.Translucent && !e.SharesSight {
			continue
		}
		firstKind := terrain.ShadowObject
		if e.Translucent {
			firstKind = terrain.ShadowUnit
		}
		flat := e.Airborne()
		pivot := 0
		if p.Frame != nil {
			pivot = terrain.ShadowPivotShift(theta, p.Frame.Height, p.Anchor.Y)
		}
		place := func(body terrain.StaticPlacement) (terrain.StaticPlacement, float64) {
			if flat {
				body.TopLeft = body.TopLeft.Add(image.Pt(shear16/2000, v.airHeight))
				return body, 0
			}
			body.TopLeft.X -= pivot
			return body, slope
		}
		order := entityArtOrder(p, e, i)
		order.part = 0
		if order.phase == artAirBody {
			order.phase = artAirShadow
		}
		cast := func(shadow terrain.StaticPlacement, level terrain.ShadowKind, shadowSlope float64, second bool) {
			if shadow.Frame == nil || shadow.Frame.Width <= 0 || shadow.Frame.Height <= 0 {
				return
			}
			before := len(out)
			submit(shadow.Rect(), shadow.Frame, float32(terrain.ShadowLevel(sun, level))/16, shadow.Mirror, shadowSlope, order)
			if len(out) > before {
				d := &out[before]
				d.Unit, d.Cast, d.Second, d.Flat = e.ID, true, second, flat
			}
		}
		first, firstSlope := place(p)
		cast(first, firstKind, firstSlope, false)
		if e.Translucent || !v.graphics.Smoothing || e.Boundary == nil {
			continue
		}
		lift, originY := 0, 0
		if displaced {
			lift, originY = v.proj.AnchorHeight(e.Cell.X, e.Cell.Y), v.proj.MinV
		}
		own, ok1 := terrain.UnitPlace(e.Cell.X, e.Cell.Y, e.Art, p.Frame, p.Mirror, lift, originY)
		pair, ok2 := terrain.UnitPlace(e.Cell.X, e.Cell.Y, e.Art, e.Boundary, p.Mirror, lift, originY)
		if !ok1 || !ok2 {
			continue
		}
		second := p
		second.Frame = e.Boundary
		second.Anchor = pair.Anchor
		second.TopLeft = p.TopLeft.Add(pair.TopLeft.Sub(own.TopLeft))
		shadow, secondSlope := place(second)
		cast(shadow, terrain.ShadowUnit, secondSlope, true)
	}

	return out
}

var shadowBlend = ebiten.Blend{
	BlendFactorSourceRGB:        ebiten.BlendFactorZero,
	BlendFactorSourceAlpha:      ebiten.BlendFactorZero,
	BlendFactorDestinationRGB:   ebiten.BlendFactorOneMinusSourceAlpha,
	BlendFactorDestinationAlpha: ebiten.BlendFactorOne,
}

// shadowMask is the frame's silhouette texture, built through
// terrain.ShadowMask on first use and cached under the frame's own pointer
// identity for the life of the run — staticImage's own precedent, applied
// to a mask instead of a lit sprite. It depends on the frame alone, never on
// the level or the angle, so one hour's relight and the next serve the same
// entry.
//
// It is NIL UNTIL THE FIRST SHADOW DRAW BUILDS ONE, mirroring staticImages: a
// viewer built, queried and culled but never drawn holds no GPU state, which
// is what lets a headless -check run reach this whole layer with no graphics
// context.
func (v *Viewer) shadowMask(f *terrain.StaticFrame) *ebiten.Image {
	if img, ok := v.shadowMasks[f]; ok {
		return img
	}
	img := ebiten.NewImageFromImage(terrain.ShadowMask(f))
	if v.shadowMasks == nil {
		v.shadowMasks = make(map[*terrain.StaticFrame]*ebiten.Image)
	}
	v.shadowMasks[f] = img
	return img
}

// drawShadows paints shadowDraws' list: the mask of the frame alone, the
// entry's level as a colour scale, the shear and the mirror in one local
// matrix before the camera's zoom and position.
//
// The mirror is set in that matrix and not by a separate Scale, which would
// negate the shear too: x -> (w-x) - slope*y flips the silhouette and leans it
// as an unmirrored one. An entry's X,Y is the screen position of the frame's
// local (0,0), row 0's shear included, and not the placement's TopLeft.
func (v *Viewer) drawShadows(target imageTarget) {
	for _, d := range v.shadowDraws() {
		v.drawShadow(target, d)
	}
}

func (v *Viewer) drawShadow(target imageTarget, d shadowDraw) {
	if p, ok := target.(*artPlan); ok {
		p.cast = d.World
	}
	zoom := v.cam.Zoom
	var op ebiten.DrawImageOptions
	op.Filter = ebiten.FilterNearest
	op.Blend = shadowBlend
	op.ColorScale.ScaleAlpha(d.Alpha)
	op.GeoM = shadowGeoM(d, zoom)
	target.DrawImage(v.shadowMask(d.Frame), &op)
}

func shadowGeoM(d shadowDraw, zoom float64) ebiten.GeoM {
	var g ebiten.GeoM
	g.SetElement(0, 1, -d.Slope)
	if d.Mirror {
		g.SetElement(0, 0, -1)
		g.SetElement(0, 2, float64(d.Frame.Width))
	}
	g.Scale(zoom, zoom)
	g.Translate(d.X, d.Y)
	return g
}

// UnitShadow is one entity's shadow as the viewer will draw it: the casting
// entity, the shroud level it recolours by, the shear slope and the frame
// whose silhouette it stamps.
type UnitShadow struct {
	ID    uint32
	Level int
	Slope float64
	Frame *terrain.StaticFrame
	// Second is the caster's second silhouette, Flat a translated one.
	Second, Flat bool
}

// UnitShadows lists the shadows every drawn entity casts, in draw order.
func (v *Viewer) UnitShadows() []UnitShadow {
	var out []UnitShadow
	for _, d := range v.shadowDraws() {
		if d.Cast {
			out = append(out, UnitShadow{ID: d.Unit, Level: int(d.Alpha*16 + 0.5), Slope: d.Slope, Frame: d.Frame, Second: d.Second, Flat: d.Flat})
		}
	}
	return out
}
