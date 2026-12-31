package terrain

import (
	"image"
	"image/color"
)

// The effect layer: the projectile and burst art a cast puts on the map, and
// the pure selections that choose one frame of it.
//
// Everything here is either a decoded picture or an integer function of a
// descriptor. Nothing opens an entry, builds a texture or reads a clock, so
// the whole of the selection is reachable from a test with no archive, no
// window and no world.

// EffectFrame is one frame of a projectile sheet: a Width x Height grid of
// PREMULTIPLIED RGBA in row-major order, holding exactly Width*Height pixels.
//
// IT IS NOT A StaticFrame AND MUST NOT BECOME ONE. A static object's pixel
// is a palette index plus one boolean, because a sheet in that format has no
// coverage of its own — a pixel is drawn or it is a hole. The sheets a
// cast reaches are in the format that carries a four-bit coverage per pixel,
// and the translucent glow that coverage produces is the whole appearance of
// a fire bolt and a heal. Resolving one into an index and a boolean discards
// it.
//
// The colours are resolved ONCE, by the tier that may read a sprite stream, and
// this tier neither holds a palette nor walks one. That is the statics loader's
// own division and it is what keeps a second, disagreeing blend out of the tree.
type EffectFrame struct {
	Boundary *StaticFrame
	Width    int
	Height   int
	Pixels   []color.RGBA
	// Own is set for a .256 sheet drawn through its own palette: the
	// sheet's colours before the doubling, which the light's tint joins
	// (SPR256-205). Pixels holds the frame at no tint.
	Own []color.RGBA
	// Dense is a mod's sharper picture of the frame, nil for none. Its Table
	// is set for a .256 sheet drawn through the shared colours alone.
	Dense *DenseFrame
}

// Tinted is the frame's image under a light tint. A frame without Own takes
// none.
func (f *EffectFrame) Tinted(tint [3]uint8) *image.RGBA {
	if f.Own == nil || tint == ([3]uint8{}) {
		return f.RGBA()
	}
	t := EffectFrame{Width: f.Width, Height: f.Height, Pixels: make([]color.RGBA, len(f.Own))}
	for i, c := range f.Own {
		if c.A != 0 {
			t.Pixels[i] = SpriteRGBA(c, tint, 0, false)
		}
	}
	return t.RGBA()
}

// RGBA is the frame as an image the window tier can upload: the same
// premultiplied bytes, in Go's own layout, on a canvas of the frame's size.
//
// A frame of no area answers a 1x1 transparent image rather than an empty one,
// because the engine refuses an image with no pixels and a caller that has to
// test for that would be testing for it at every draw. A caller that wants to
// know whether there is anything to draw asks the frame's own size.
func (f *EffectFrame) RGBA() *image.RGBA {
	if f == nil || f.Width <= 0 || f.Height <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	pic := image.NewRGBA(image.Rect(0, 0, f.Width, f.Height))
	for i, c := range f.Pixels {
		o := i * 4
		if o+3 >= len(pic.Pix) {
			break
		}
		pic.Pix[o], pic.Pix[o+1], pic.Pix[o+2], pic.Pix[o+3] = c.R, c.G, c.B, c.A
	}
	return pic
}

// EffectClock names which of the three phase clocks a sheet runs.
//
// The default is one frame per two ticks and it is what 49 of the 51 reachable
// pictures take. The other two are per-picture overrides in the engine's own
// switch, and they are carried as a field on the sheet rather than resolved from
// a picture id here: this tier has no picture ids, and the loader that reads the
// registry is the one place that already knows one.
type EffectClock int

const (
	// EffectClockHalf is phase = ((age+1) / 2) % Phases.
	EffectClockHalf EffectClock = iota
	// EffectClockDirect is phase = age, with no modulus — the engine's
	// counter less one, which is this age.
	EffectClockDirect
	// EffectClockRaw is phase = age + 1, with no modulus — the engine's
	// counter itself.
	EffectClockRaw
)

// EffectSheet is one projectiles.reg row as this layer draws it: the frames, the
// three scalars the frame index is computed from, and the centring halves.
//
// CenterX and CenterY ARE NOT THE ART'S SIZE. They are the registry's own
// Width and Height halved, and on the shipped rows the registry disagrees
// with the sheet: one row states 16x16 against a 12x12 frame. The draw
// subtracts them from the object's point, so a disagreement SHIFTS the
// sprite and never clips or scales it.
//
// Flip is the registry's own bit and it is a HALVING OF THE SHEET rather than a
// property of the art: a sheet that carries it stores nine facings and the draw
// mirrors the other seven. Exactly two of the spell-reachable rows carry it.
type EffectSheet struct {
	Frames         []*EffectFrame
	Phases         int
	RotationPhases int
	Flip           bool
	Clock          EffectClock
	CenterX        int
	CenterY        int
}

// Frame is the sheet's frame at i, or nil for an index the sheet does not hold.
func (s *EffectSheet) Frame(i int) *EffectFrame {
	if s == nil || i < 0 || i >= len(s.Frames) {
		return nil
	}
	return s.Frames[i]
}

// EffectSet is the loaded projectile art, keyed by PICTURE ID — the id a spell
// computes and the id the registry's own record array is indexed by, so a lookup
// here is the engine's own subscript.
type EffectSet struct {
	Pictures map[int]bool
	Homing   map[int]bool
	// Unpaletted holds the rows whose Palette is 0; such a row draws no
	// smoke trail (ANIM-142).
	Unpaletted map[int]bool
	Sheets     map[int]*EffectSheet

	// Smoke is the two trail sheets, and they are NOT keyed by a picture id
	// because they have none: projectiles.reg does not name them, and the
	// engine loads them under a constructed path into a two-slot global of
	// its own (`REG-PROJ-086`, `ANIM-PROJ-026`). Slot 0 is the trail behind
	// picture 10 and slot 1 the trail behind picture 12.
	Smoke [2]*EffectSheet

	// Flags are the pictures of the two teams' runes (R2-ENGINE-6259).
	Flags [2]*EffectSheet
}

// Flag is the picture of team's rune, or nil for an install without it.
func (s *EffectSet) Flag(team int) *EffectSheet {
	if s == nil {
		return nil
	}
	return s.Flags[team]
}

// SmokeSheet is one trail sheet, or nil for an install whose entry was absent
// or would not decode. Slot 0 belongs to picture 10 and slot 1 to picture 12;
// any other index answers nil.
func (s *EffectSet) SmokeSheet(slot int) *EffectSheet {
	if s == nil || slot < 0 || slot >= len(s.Smoke) {
		return nil
	}
	return s.Smoke[slot]
}

// Sheet answers the art a picture id names, or nil. A picture with no sheet
// draws nothing, which is the normal outcome for 21 of the 28 spell ids.
func (s *EffectSet) Sheet(picture int) *EffectSheet {
	if s == nil {
		return nil
	}
	return s.Sheets[picture]
}

// Homes reports whether a picture's registry row sets Homing: a cast record
// of that picture aims at its caster's target actor, any other at a cell
// (MAGIC-288).
func (s *EffectSet) Homes(picture int) bool {
	return s != nil && s.Homing[picture]
}

// Smokes reports whether a picture's row admits its smoke trail: every row
// but one whose Palette is 0 (ANIM-142).
func (s *EffectSet) Smokes(picture int) bool {
	return s != nil && !s.Unpaletted[picture]
}

func (s *EffectSet) HasPicture(picture int) bool {
	if s == nil {
		return false
	}
	if s.Pictures != nil {
		return s.Pictures[picture]
	}
	return s.Sheet(picture) != nil
}

// WallFireSpell is `wall_of_fire`'s spell id, the one spell whose retained
// overlay frame is drawn by a law of its own (`ANIM-WALLFIREFRAME-033`).
const WallFireSpell = 3

// overlaySpellRow is one spell's retained overlay frame law: the phase count
// that replaces the sheet's own, and the offset added to the frame after the
// modulus. A spell in no row takes the sheet's own phase count and no offset.
type overlaySpellRow struct {
	spell  int
	phases int
	bias   int
}

// overlaySpellRows names the spells whose retained overlay frame differs from
// their sheet's own phases. `wall_of_fire` alone does: `ANIM-WALLFIREFRAME-033`'s
// two `.text` immediates replace the record's phase count with 5 (at L02928) and
// bias the remainder by 3 (at L02929), so a burning cell shows frames 3..7 of
// the eleven-frame `firewall` sheet and never its birth or fade frames. At one
// frame per two ticks that is a 10-tick cycle, against 22 for the whole sheet.
//
// IT IS AN ENGINE LIMIT (G2): the five frames a burning cell can show do not
// move when `projectiles.reg` is edited.
var overlaySpellRows = []overlaySpellRow{
	{spell: WallFireSpell, phases: 5, bias: 3},
}

// OverlayFrame is the frame one RETAINED per-cell area overlay draws at this
// cell on this tick (`ANIM-WALLFIREFRAME-033`, `MAGIC-OVERLAYART-051`).
//
// IT IS NOT EffectPhase AND MUST NOT BECOME ONE. A projectile object has a life
// and an age, and its phase is a function of that age. A cloud's cell has
// neither: what the cloud put on the client is a per-cell bitmask carrying no
// object, no counter and no phase (`MAGIC-OVERLAY-050`), and the map draw
// re-reads the mask every frame. So the phase here is a function of the map
// view's own free-running counter and of the cell, never of when the cell
// started burning — which is why a burning cell cannot cycle a birth and a fade
// however long it burns.
//
// The law is `abs(counter/2 + spatial) mod phases`, with the spell's row in
// `overlaySpellRows` overriding phases to 5 and adding 3; a spell in no row
// takes the record's own `Phases` and adds nothing. The spatial term
// decorrelates neighbouring cells, so a wall looks like fire rather than like
// one sprite blinking in unison.
//
// The spatial term of a standing effect is its cell's place on the screen, so
// scrolling the map changes its frames (ANIM-AREAOFFSET-030); x and
// y are that place, or the cell itself for a caller with no view.
//
// ok is false where the sheet states no positive phase count, EffectPhase's own
// answer to the same.
func OverlayFrame(spell, phases, counter, x, y int) (int, bool) {
	row := overlaySpellRowOf(spell)
	if row.phases > 0 {
		phases = row.phases
	}
	if phases <= 0 {
		return 0, false
	}
	v := counter/2 + x*y
	if v < 0 {
		v = -v
	}
	return v%phases + row.bias, true
}

// overlaySpellRowOf is the row of a spell: the zero row for a spell the table
// does not name, which keeps the sheet's own phase count and adds nothing.
func overlaySpellRowOf(spell int) overlaySpellRow {
	for _, row := range overlaySpellRows {
		if row.spell == spell {
			return row
		}
	}
	return overlaySpellRow{}
}

// EffectPhase is the sheet's phase at age ticks of the object's own life,
// and whether the sheet has one at all.
//
// age COUNTS DRAWN TICKS FROM 0. The engine's counter is incremented before the
// phase is read, so its first drawn tick is counter 1 and every form below is
// its own form with that offset folded in. The direct clock is the check on that
// alignment: its picture lives 21 ticks and its sheet holds 21 phases, and the
// two cover each other exactly only here.
//
// A sheet with no positive phase count has NO PHASE and says so, which is the
// registry's own default for a row that states none. The two clocks with no
// modulus can and do answer past the phase count — the frame selection is what
// refuses that, by the sheet's real frame count rather than by this scalar.
//
// A negative age answers phase 0 on the half clock and its own value on the
// other two; no input divides by zero or panics, and equal inputs give equal
// answers.
func EffectPhase(clock EffectClock, age, phases int) (int, bool) {
	if phases <= 0 {
		return 0, false
	}
	switch clock {
	case EffectClockDirect:
		return age, true
	case EffectClockRaw:
		return age + 1, true
	}
	p := (age + 1) / 2 % phases
	if p < 0 {
		p += phases
	}
	return p, true
}

// SelectEffectFrame is the frame one sheet draws at a facing and a phase,
// whether it draws reflected, and whether there is a frame at all.
//
// Two forms, and the sheet chooses between them: a sheet stating ONE rotation
// phase has no per-direction block at all and its frame is the phase alone;
// every other sheet lays its frames out as Phases per facing, and the index is
// `Phases * facing + phase`.
//
// THE FOLD IS THE HALVING BIT'S. A sheet carrying it stores nine facings and the
// draw mirrors 9 to 15 onto 7 to 1, which is the same fold the unit layer
// applies to a nine-facing layout at eight. A sheet without it takes the facing
// as given.
//
// THE THIRD RETURN IS THE POINT. The unit selector answers a refused index
// as frame 0 unmirrored, because a unit that draws nothing is worse than a
// unit drawing its first frame. Here the opposite holds: the engine's own
// draw refuses a picture past its array and an empty slot by drawing
// nothing, and a spell that draws nothing is the normal outcome for most of
// the book. So every refusal — a nil sheet, a sheet with no frames, a
// non-positive phase count and an index outside the frames — reaches the
// caller (spec AC-10).
//
// No input panics and no input divides.
func SelectEffectFrame(s *EffectSheet, facing, phase int) (frame int, mirror bool, ok bool) {
	if s == nil || len(s.Frames) == 0 || s.Phases <= 0 {
		return 0, false, false
	}
	if s.RotationPhases == 1 {
		frame = phase
	} else {
		f := facing & 0xf
		if s.Flip && f > 8 {
			f, mirror = 16-f, true
		}
		frame = s.Phases*f + phase
	}
	if frame < 0 || frame >= len(s.Frames) {
		return 0, false, false
	}
	return frame, mirror, true
}
