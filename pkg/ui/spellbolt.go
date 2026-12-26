package ui

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/refraction"
	"againrom/pkg/render/terrain"
)

// SpellBolt is one spell object as the tier above hands it over: where it
// stands, whose cell the relief lift is keyed off, whose visibility gates it,
// and the sheet frame to draw.
//
// Pos is in ShotScale units. Cell-relative effects leave AbsolutePosition
// false; carried projectile records already include the canonical fine offset.
//
// A standing effect needs sight of Cell even for a friendly caster.
// Other effects use Owner and Cell for sight unless InFlight leaves
// visibility to the shroud after the paint.
//
// To IS THE OBJECT'S FAR CELL, equal to Cell for anything that stands still.
// The two cells are what the RELIEF is interpolated between (spellBoltLift):
// the decoded generator builds its figure between two SCREEN points, the
// projectile drawable's own and the resolved target's, each already carrying
// its own height term (`MAGIC-BOLTSHAPE-070`).
//
// Display marks a path stamp (pictures 34 and 36): Pos is a native display
// pixel, terrain height already subtracted, and the stamp is centred by the
// immediate 8 rather than the sheet's halves (ANIM-BOLTDRAW-034).
//
// Sheet CARRIES THE CENTRING HALVES and Frame indexes it. The halves are the
// registry's own Width and Height halved and they are NOT the art's size: the
// art is centred on the point by subtracting them, and where they disagree with
// the frame the sprite shifts rather than clipping. Sprite effects with no sheet
// or an invalid frame draw nothing. Background deformation carries no sheet.
// Raise draws the frame that many screen pixels above its point. Lift selects
// cell-corner or point-blended relief.
type SpellBolt struct {
	Cell             image.Point
	To               image.Point
	Pos              image.Point
	AbsolutePosition bool
	Lift             SpellLift
	Display          bool
	Sheet            *terrain.EffectSheet
	Frame            int
	// Standing is the spell of a standing cell effect, whose frame the draw
	// takes from the cell's place on the screen at Counter; 0 draws Frame.
	Standing, Counter int
	Mirror            bool
	Owner             uint32
	Raise             int
	// ShotCell and ShotPos carry the shot's cell and fine point for a trail
	// stamp's ground lift (ANIM-550, ANIM-140).
	ShotCell image.Point
	ShotPos  image.Point
	Pass     SpellPass
	Effect   SpellEffect
	Phase    int
	Mapping  *refraction.Map
	// InFlight marks an object in flight that is drawn whatever the fog of its cell (ANIM-525).
	InFlight bool
	BaseOnly bool
}

type SpellLift uint8

const (
	SpellLiftCell SpellLift = iota
	SpellLiftPoint
	SpellLiftShot
)

type SpellEffect uint8

const (
	SpellSprite SpellEffect = iota
	SpellBackgroundDeformation
)

// SpellPass distinguishes retained-area selectors from the projectile list.
// ANIM-CELL-085/AIRPASS-086 place A within each main cell and B after the list.
// Zero keeps ordinary cast objects in the separate projectile list. Retained
// cell overlays are tagged by their producer, not inferred from shared art.
type SpellPass uint8

const (
	SpellProjectiles SpellPass = iota
	SpellOverlayA              // Fire/Earth, after static art in each main-sweep cell
	SpellOverlayB              // Freezing/Poison, between projectiles and air bodies
	SpellUnderlay              // steam, before the static art of its main-sweep cell
)

// SetSpellBolts hands the viewer this frame's spell objects, replacing whatever
// it held — SetEntities' own per-frame shape. A viewer never given any draws
// none, which is every viewer cmd/mapview can build.
func (v *Viewer) SetSpellBolts(bolts []SpellBolt) {
	v.spellBolts = append(v.spellBolts[:0], bolts...)
}

// SpellBolts reports how many objects this frame carries, for a caller measuring
// the seam rather than the picture.
func (v *Viewer) SpellBolts() int { return len(v.spellBolts) }

// EffectGroundPoint places a cell-relative effect less its sheet's centring halves.
func EffectGroundPoint(pos image.Point, sheet *terrain.EffectSheet) (px, py int) {
	point := (SpellBolt{Pos: pos}).groundPoint()
	return point.X - sheet.CenterX, point.Y - sheet.CenterY
}

// GroundPixel is a cell-relative ShotScale point's ground pixel: the point
// every non-display spell object is centred on before relief.
func GroundPixel(pos image.Point) image.Point {
	return (SpellBolt{Pos: pos}).groundPoint()
}

// boltStampCentre is the path drawer's centring immediate (ANIM-BOLTDRAW-034).
const boltStampCentre = 8

// DisplayHeight is the terrain height a display point at cell-relative pos in
// cell subtracts under lift in the displaced view; zero in the flat view.
func (v *Viewer) DisplayHeight(cell, pos image.Point, lift SpellLift) int {
	return v.cellSpace().groundHeight(cell, finePoint(pos, false), lift)
}

// displayLift moves a native display pixel into the camera world.
func (v *Viewer) displayLift() int {
	if v.Mode() != ModeDisplaced {
		return 0
	}
	return -v.proj.MinV
}

// DisplayRow is the ground row under a native display point: the first row,
// in ascending order, whose corner-edge bounds at x contain y (the ground
// picker's edge model, TERR-GEOM-036). The flat view answers y>>5.
func (v *Viewer) DisplayRow(x, y int) (int, bool) {
	if v.Mode() != ModeDisplaced {
		return y >> 5, true
	}
	col, wy := x>>5, y-v.proj.MinV
	if col < 0 || col >= v.proj.Width {
		return 0, false
	}
	for row := 0; row < v.proj.Height; row++ {
		if top, bottom := v.proj.CellColumnBounds(col, row, x); top <= wy && wy <= bottom {
			return row, true
		}
	}
	return 0, false
}

func (b SpellBolt) groundPoint() image.Point {
	point := image.Pt(b.Pos.X*terrain.CellSize/ShotScale, b.Pos.Y*terrain.CellSize/ShotScale)
	if !b.AbsolutePosition {
		point = point.Add(image.Pt(terrain.CellSize/2, terrain.CellSize/2))
	}
	return point
}

// finePoint is pos as an absolute ShotScale point: a cell-relative point
// stands half a cell further on each axis, as groundPoint draws it.
func finePoint(pos image.Point, absolute bool) image.Point {
	if absolute {
		return pos
	}
	return pos.Add(image.Pt(ShotScale/2, ShotScale/2))
}

// effectScreenRect is one spell object placed in the current view: where its
// frame lands on screen and how big it is there, beside the frame itself and its
// reflection bit.
//
// It is staticScreenRect's shape one sheet format over, and separate for the one
// reason that matters: the frame is a different type, so a single rect type
// would carry two pointers of which exactly one is ever set.
type effectScreenRect struct {
	screenRect
	Cell     image.Point
	Frame    *terrain.EffectFrame
	Boundary *terrain.StaticFrame
	Mirror   bool
	Pass     SpellPass
	Effect   SpellEffect
	Center   image.Point
	Mapping  *refraction.Map
}

// spellArtPlacements is every drawable spell object placed in the current
// view, in the order the tier above produced them.
//
// Standing effects use cell sight. Other effects use fogGateEntity unless
// the shroud alone covers their flight. The lift follows the ground at a
// point or cell of the effect (spellBoltLift).
func (v *Viewer) spellArtPlacements() []effectScreenRect {
	var out []effectScreenRect
	for _, b := range v.spellBolts {
		if b.Standing != 0 {
			if !v.cellInSight(b.Cell.X, b.Cell.Y) {
				continue
			}
		} else if !b.InFlight && !v.fogGateEntity(b.Owner, b.Cell.X, b.Cell.Y) {
			continue
		}
		if b.Effect == SpellBackgroundDeformation {
			if placement, ok := v.deformationPlacement(b); ok {
				out = append(out, placement)
			}
			continue
		}
		f := b.Sheet.Frame(v.boltFrame(b))
		if f == nil || f.Width <= 0 || f.Height <= 0 {
			continue
		}
		point, lift := b.groundPoint(), v.spellBoltLift(b)
		px, py := point.X-b.Sheet.CenterX, point.Y-b.Sheet.CenterY-b.Raise
		if b.Display {
			px, py, lift = b.Pos.X-boltStampCentre, b.Pos.Y-boltStampCentre, v.displayLift()
		}
		r, _ := spriteScreenRect(image.Rect(px, py, px+f.Width, py+f.Height).Add(image.Pt(0, lift)), v.cam)
		boundary := f.Boundary
		if b.Standing != 0 || b.BaseOnly {
			boundary = nil
		}
		if len(v.spritePair(staticScreenRect{screenRect: r, Effect: f, Mirror: b.Mirror}, boundary)) == 0 {
			continue
		}
		out = append(out, effectScreenRect{screenRect: r, Cell: b.Cell, Frame: f, Boundary: boundary, Mirror: b.Mirror, Pass: b.Pass})
	}
	return out
}

// boltFrame is the sheet frame b draws now.
func (v *Viewer) boltFrame(b SpellBolt) int {
	if b.Standing == 0 || b.Sheet == nil {
		return b.Frame
	}
	at := v.CellViewPlace(b.Cell)
	frame, ok := terrain.OverlayFrame(b.Standing, b.Sheet.Phases, b.Counter, at.X, at.Y)
	if !ok {
		return b.Frame
	}
	return frame
}

var spellBoltLifts = [...]func(*Viewer, SpellBolt) int{
	SpellLiftCell:  (*Viewer).spellBoltCellLift,
	SpellLiftPoint: (*Viewer).spellBoltPointLift,
	SpellLiftShot:  (*Viewer).spellBoltShotLift,
}

// spellBoltLift is one stamp's relief by b.Lift (`MAGIC-BOLTSHAPE-070`,
// MAGIC-261).
func (v *Viewer) spellBoltLift(b SpellBolt) int {
	if b.Standing != 0 {
		s := v.cellSpace()
		return s.areaRow(b.Cell) - cellSpace{}.areaRow(b.Cell)
	}
	return spellBoltLifts[b.Lift](v, b)
}

func (v *Viewer) spellBoltPointLift(b SpellBolt) int {
	return v.cellSpace().groundLift(b.Cell, finePoint(b.Pos, b.AbsolutePosition), SpellLiftPoint)
}

func (v *Viewer) spellBoltShotLift(b SpellBolt) int {
	return v.cellSpace().groundLift(b.ShotCell, b.ShotPos, SpellLiftShot)
}

func (v *Viewer) spellBoltCellLift(b SpellBolt) int {
	from := v.cellLift(b.Cell)
	if b.To == b.Cell {
		return from
	}
	dx, dy := (b.To.X-b.Cell.X)*ShotScale, (b.To.Y-b.Cell.Y)*ShotScale
	px, py := b.Pos.X-b.Cell.X*ShotScale, b.Pos.Y-b.Cell.Y*ShotScale
	num, den := px*dx+py*dy, dx*dx+dy*dy
	if num <= 0 || den <= 0 {
		return from
	}
	to := v.cellLift(b.To)
	if num >= den {
		return to
	}
	return from + (to-from)*num/den
}

// drawSpellArt paints one pass of this frame's already placed spell objects.
// drawArt owns its position around shadows and bodies; all three passes stay
// below instruments, health bars, routes and damage numerals.
func (v *Viewer) drawSpellArt(target imageTarget, placements []effectScreenRect, pass SpellPass) {
	for _, s := range placements {
		if s.Pass != pass {
			continue
		}
		if s.Effect == SpellBackgroundDeformation {
			v.drawBackgroundDeformation(target, s)
			continue
		}
		for _, sprite := range v.spritePair(staticScreenRect{screenRect: s.screenRect, Effect: s.Frame, Mirror: s.Mirror}, s.Boundary) {
			v.drawPlaneSprite(target, sprite)
		}
	}
}

// effectImage is the frame's GPU texture, built on its first draw and cached
// under the frame's own pointer. The loader puts one frame slice behind every
// picture that names one file, so rows sharing a sheet share its textures. The
// pixels come premultiplied from the frame's own RGBA. A sheet with its own
// palette is built again when the light's tint changes.
func (v *Viewer) effectImage(f *terrain.EffectFrame) *ebiten.Image {
	if tint := v.lightTint(); tint != v.effectTint {
		for k, img := range v.effectImages {
			if k.Own != nil {
				img.Deallocate()
				delete(v.effectImages, k)
			}
		}
		v.effectTint = tint
	}
	if img, ok := v.effectImages[f]; ok {
		return img
	}
	img := ebiten.NewImageFromImage(f.Tinted(v.effectTint))
	if v.effectImages == nil {
		v.effectImages = make(map[*terrain.EffectFrame]*ebiten.Image)
	}
	v.effectImages[f] = img
	return img
}
