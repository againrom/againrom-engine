package game

import (
	"image"

	"againrom/pkg/random"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// THE BOLT'S OWN FIGURE, AND THE TRAIL BEHIND A FLYING ONE.
//
// Pictures 34 (Lightning) and 36 (Prismatic Spray) draw a path, not a sprite
// at their own position. Every live driver call rebuilds the whole figure
// from the projectile display point to the target's (boltFigure); the object
// never moves and nothing is created at its end (MAGIC-BOLTGATE-069,
// MAGIC-BOLTSTILL-072, MAGIC-BOLTEND-074, MAGIC-275..281).
//
// The trail of pictures 10 and 12 is a queue of past positions
// (MAGIC-TRAIL-073), a different mechanism. Nothing here reaches pkg/sim: the
// figure is presentation, regenerated from the object's seed and age.

// boltRNG is the bolt and heal figures' stream: MSVC's rand recurrence
// (MAGIC-279) at the engine's own per-call seed (boltSeed, DIV-2681), so a
// replay draws the same figure.
type boltRNG struct{ state uint32 }

func (r *boltRNG) next() int {
	m := random.MSVC{State: r.state}
	v := m.Rand()
	r.state = m.State
	return int(v)
}

// boltUnitsPerPixel converts screen pixels into ShotScale units.
const boltUnitsPerPixel = ui.ShotScale / terrain.CellSize

// castOrigin is a cast object's start point: the from cell's centre plus its
// launch offset (castOffset), in ShotScale units.
func castOrigin(from, launch image.Point) image.Point {
	return from.Mul(ui.ShotScale).Add(launch)
}

// boltSeed is one driver call's stream seed: the observation's seed and the
// object's age. Each call reseeds, so the figure changes every tick and a
// replay repeats it (owner: the random source is ours, DIV-2681).
func boltSeed(b spellBolt) uint32 {
	m := random.MSVC{State: b.seed*2654435761 + uint32(b.age)*2246822519 + uint32(b.picture)}
	m.Rand()
	return m.State
}

// boltRamp is the phase for actionphase 1..13 (ANIM-BOLTRAMP-035); the World
// driver writes it into the record.
var boltRamp = [...]int{4, 3, 2, 1, 0, 1, 2, 1, 0, 1, 2, 3, 4}

// boltChainStride is the chain picture's frame stride per link tag
// (ANIM-BOLTDRAW-034).
const boltChainStride = 5

// boltFrame and boltTag are the sheet frame and the stored tag of one link:
// a single path picture draws frame phase with its own identifier as the tag
// (34 in the first game, 28 in the second: DIV-3108); the chain picture draws phase+5*tag with the victim
// index modulo 7 (MAGIC-275, MAGIC-280). The game's set names the chain.
func boltFrame(picture, phase, tag int, chain bool) int {
	if chain {
		return phase + boltChainStride*int(boltTag(picture, tag, chain))
	}
	return phase
}

func boltTag(picture, tag int, chain bool) uint8 {
	if chain {
		return uint8(((tag % chainTagCount) + chainTagCount) % chainTagCount)
	}
	return uint8(picture)
}

// pathDraws is one path object's call: one stamp per stored point, in list
// order, at the native display point (MAGIC-280). The object's own position
// is never drawn.
func (mw *mapWorld) pathDraws(b spellBolt) []ui.SpellBolt {
	sheet, frame, points := mw.pathFigure(b)
	out := make([]ui.SpellBolt, 0, len(points))
	for _, p := range points {
		out = append(out, ui.SpellBolt{
			Cell: b.from, To: b.to, Pos: p, Display: true, Sheet: sheet, Frame: frame, Owner: b.owner,
		})
	}
	return out
}

// pathFigure is one path object's sheet, frame and stored points this call,
// in native display pixels. It is empty when the sheet or the frame is
// absent. The spell light stamps the same points (objectLightStamps).
func (mw *mapWorld) pathFigure(b spellBolt) (*terrain.EffectSheet, int, []image.Point) {
	sheet := mw.projectiles.Sheet(b.picture)
	chain := mw.spells().Effect(int32(b.picture)).Chain
	frame := boltFrame(b.picture, b.phase, b.tag, chain)
	if sheet.Frame(frame) == nil {
		return nil, 0, nil
	}
	origin := castOrigin(b.from, b.launch)
	ax, ay := mw.boltDisplayPoint(origin, b.from)
	bx, by := mw.boltDisplayPoint(b.to.Mul(ui.ShotScale), b.to)
	ay, by = ay-int32(b.rise), by-int32(b.toRise)
	rng := boltRNG{state: boltSeed(b)}
	return sheet, frame, boltImagePoints(boltFigure(ax, ay, bx, by, boltTag(b.picture, b.tag, chain), rng.next))
}

// boltDisplayPoint is a cell-relative ShotScale point as a native display
// pixel: its ground pixel less the terrain height, the cell's or, where the
// game's set says so, the ground blended at the point (R2-ENGINE-1516); zero
// in the flat view. Both producer endpoints are such points (MAGIC-275).
func (mw *mapWorld) boltDisplayPoint(pos, cell image.Point) (int32, int32) {
	p := ui.GroundPixel(pos)
	height := 0
	if mw.view != nil {
		height = mw.view.DisplayHeight(cell, pos, uiSpellLifts[mw.spells().Lift])
	}
	return int32(p.X), int32(p.Y - height)
}

// boltImagePoints sign-extends the stored words, as the drawer reads them.
func boltImagePoints(points []boltPoint) []image.Point {
	out := make([]image.Point, len(points))
	for i, p := range points {
		out[i] = image.Pt(int(p.X), int(p.Y))
	}
	return out
}
