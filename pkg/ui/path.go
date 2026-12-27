package ui

import (
	"image"
	"image/color"
)

// The path overlay: the line a selected unit is about to walk, drawn from the
// cell it stands on along the route the simulation already holds for it.
//
// NOTHING HERE COMPUTES A PATH AND NOTHING HERE REMEMBERS ONE. The route
// arrives on the seam per tick, as the world's own answer, so this file is a
// scoping rule and a transform and no more. A cache would need an
// invalidation rule, and an invalidation rule on this side of the seam is a
// second opinion about when a route went stale — a question the simulation
// already answers, with the state to answer it from.

// THERE IS NO LIMIT ON HOW MANY UNITS ARE PREVIEWED, and the constant that
// used to impose one is gone (0037 FR-8a). It capped the DRAWABLE UNIT COUNT at
// thirty-two and, over that, drew nothing at all — so a large enough selection
// silently lost the whole overlay, which is the defect the owner reported.
//
// The count was never the cost either. What a frame pays for is the LEGS it
// issues, and a unit's leg count is its route's length, which runs from 1 to
// 251 on a 256x256 map: the cap was on the wrong quantity by up to that factor
// in either direction. Measured on that map at the default zoom, a cap's worth
// of movers on full-diagonal routes is 8032 legs and two hundred movers on
// two-cell routes is 400 — and the rule drew the first and refused the second.
//
// What bounds the cost instead is below, in pathScreenSegments, and it is
// not a limit at all: a leg that cannot reach the window is not issued. That
// is exact rather than a judgement — it removes no pixel — and it is
// what makes drawing every line affordable.

// PathColor is the overlay's line colour. It is exported beside MarqueeColor and
// for that constant's own reason: it is this package's own choice about an
// instrument it draws itself, where every colour a CELL is drawn in belongs to
// the render tier's palette.
var PathColor = color.RGBA{R: 0xff, G: 0xa0, B: 0x30, A: 0xff}

// PathWidth is the stroke width in SCREEN pixels, and it deliberately does not
// scale with the zoom. The line is an instrument reporting an order, not a thing
// standing on the map, so it stays legible zoomed out — where the route is
// longest and the reading matters most — instead of thinning to nothing.
const PathWidth = 2

// pathsToDraw is the entities whose route the overlay strokes this frame:
// those SELECTED, still in the snapshot, still alive or downed, and holding
// a route — ALL of them, however many there are (FR-8a).
//
// IT IS PURE and it is the whole decision. The frame's drawing reads its result
// and asks nothing else, so "which lines are on screen" is a value a test can
// hold rather than an effect it would have to observe through a window.
//
// The presence and life filter is presentSelected — CALLED, not copied. The
// units that show a path are exactly the units that would take an order and
// exactly the units wearing a selection rim, and that is one predicate with
// three readers rather than three rules kept in step. A corpse is excluded by
// it, which is right twice over: it holds no route, and it could not be given
// one.
//
// It takes no count and returns no short answer, so there is no number here for
// a selection to be on the wrong side of.
func pathsToDraw(cur selection, ents []MapEntity) []MapEntity {
	var out []MapEntity
	for _, e := range presentSelected(cur, ents) {
		if len(e.Route) == 0 {
			continue
		}
		out = append(out, e)
	}
	return out
}

// segmentMisses answers whether a leg spanning a..b on one axis lies wholly
// outside lo..hi on that axis. Two of these, one per axis, are a bounding-box
// reject: a leg failing EITHER cannot meet the rectangle at all.
func segmentMisses(a, b, lo, hi float64) bool {
	if a > b {
		a, b = b, a
	}
	return b < lo || a > hi
}

// pathSegment is one drawn leg of a path, in screen pixels: from one cell centre
// to the next.
type pathSegment struct {
	X0, Y0, X1, Y1 float64
	// Ink and Width are the line's own; zero is PathColor and PathWidth.
	Ink   color.RGBA
	Width float64
	// Cased lays a dark line under it.
	Cased bool
}

// pathCaseInk is the dark line under a cased leg, pathCaseWidth its rim.
var pathCaseInk = color.RGBA{A: 0xa0}

const pathCaseWidth = 1

// eachStroke gives the lines of legs in paint order: the casings, then the
// legs.
func eachStroke(legs []pathSegment, draw func(s pathSegment, width float64, ink color.RGBA)) {
	for _, cased := range [2]bool{true, false} {
		for _, s := range legs {
			width, ink := s.Width, s.Ink
			if width == 0 {
				width = PathWidth
			}
			if ink == (color.RGBA{}) {
				ink = PathColor
			}
			if cased {
				if s.Cased {
					draw(s, width+2*pathCaseWidth, pathCaseInk)
				}
				continue
			}
			draw(s, width, ink)
		}
	}
}

// pathCellCentre is where a cell's centre lands on the screen, through the same
// two transforms every glyph on that cell goes through: the displaced mode's own
// height lift, then the camera.
//
// It is the point form of placeArm and it is deliberately separate rather than a
// widening of it, because it differs in the one thing that would be wrong to
// share — placeArm CULLS, answering false for an arm the view does not reach,
// and a culled endpoint is not a culled segment. A leg whose two ends are both
// off screen may still cross the middle of it, so a line drawn from culled
// endpoints would blink out exactly when a unit walks past the edge of the view.
// Clipping the drawn line is the drawer's job and it already does it.
func (v *Viewer) pathCellCentre(cell image.Point) (float64, float64) {
	return v.cellScreenCentre(cell)
}

// pathScreenSegments is every leg of every drawn path, in the order the units
// come off pathsToDraw and, within one unit, in walking order.
//
// THE FIRST LEG STARTS AT THE UNIT and not at the route's first cell, because
// the route is what is LEFT to walk: its head is the next cell, not the current
// one. Anchoring the line to the entity's own Cell is what makes it shrink as
// the unit advances instead of trailing a stub behind it — and Cell is the same
// field every other glyph on that unit is placed from, so the line begins where
// the unit is drawn rather than near it.
//
// It carries NO per-frame interpolation. entityShift moves a unit smoothly
// between its two cells across a tick; the path is anchored to the cell the unit
// is ON, so the line's tail meets the unit exactly at each tick boundary and
// lags it by at most the one cell it is mid-step across. That is deliberate: a
// route is a statement about cells, and a preview that slid with the sprite
// would be redrawing the same statement thirty times a tick to no end.
//
// A LEG THAT CANNOT REACH THE WINDOW IS NOT ISSUED (FR-9a), and the test is
// the leg's own bounding box against the view — never its endpoints. A
// bounding box that misses the view cannot contain a point inside it, so
// nothing dropped here could have painted a pixel. The window is grown by
// the full stroke width, which is twice what the stroke reaches past its own
// line.
func (v *Viewer) pathScreenSegments() []pathSegment {
	drawn := pathsToDraw(v.sel, v.entities)
	if len(drawn) == 0 {
		return nil
	}
	var out []pathSegment
	for i := range drawn {
		e := &drawn[i]
		// A PATH IS AN INDICATOR TOO (hotfix), and this one says more than a
		// health bar does: it shows where an enemy is AND where he is going.
		// Nothing scopes the selection to the local participant's own units, so a
		// selected enemy that walked into the dark drew his whole route across it.
		// Gated on the same predicate as the rim over the same unit, at the draw
		// and never inside pathsToDraw — that filter is shared with
		// presentSelected's own order path and this hotfix makes no input rule.
		if !v.fogGateEntity(e.Owner, e.Cell.X, e.Cell.Y) {
			continue
		}
		out = v.appendRoute(out, e, pathSegment{})
	}
	return out
}

// appendRoute appends the legs of e's route the view can show, in the look of
// style.
func (v *Viewer) appendRoute(out []pathSegment, e *MapEntity, style pathSegment) []pathSegment {
	x0, y0 := v.pathCellCentre(e.Cell)
	for _, c := range e.Route {
		x1, y1 := v.pathCellCentre(c)
		out = v.appendLeg(out, x0, y0, x1, y1, style)
		x0, y0 = x1, y1
	}
	return out
}

// appendLeg appends the leg between two screen points unless its box misses
// the view.
func (v *Viewer) appendLeg(out []pathSegment, x0, y0, x1, y1 float64, style pathSegment) []pathSegment {
	lo, hiX, hiY := float64(-PathWidth), float64(v.cam.ViewW)+PathWidth, float64(v.cam.ViewH)+PathWidth
	if segmentMisses(x0, x1, lo, hiX) || segmentMisses(y0, y1, lo, hiY) {
		return out
	}
	style.X0, style.Y0, style.X1, style.Y1 = x0, y0, x1, y1
	return append(out, style)
}
