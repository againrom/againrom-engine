package data

import (
	"slices"

	"againrom/pkg/rowtable"
	"againrom/pkg/rules"
)

// SpellPresentation is one game's spell presentation: per effect
// identifier, how long the object lives, what it draws, what it lights and
// when its cell sound plays. A spell row r casts identifier 2r+8 and leaves
// cells of identifier 2r+9 in both games (CastPicture, BurstPicture;
// R2-ENGINE-445). The update arm of each identifier is
// rules.EffectDriveOf, which the World reads too.
type SpellPresentation struct {
	Game rules.SpellGame
	// LastSoundRow is the highest spell row that voices a sound slot.
	LastSoundRow int
	// BurstLightTail is the light of a LightBurst effect at a frame past
	// burstLightSteps, with HasBurstLightTail; else such a frame has none.
	BurstLightTail    LightStep
	HasBurstLightTail bool
	// NamedRows is how many spell rows `spell.txt` names, row r by line r-1.
	NamedRows int
	// BookRows is the spell row of each spellbook slot; `spells.txt` line s
	// names the row of slot s.
	BookRows []uint16
	// DrainLifeAliasRow is the row a language's Drain Life alias names
	// (DIV-2177); zero names none, and every row keeps its `spell.txt` line.
	DrainLifeAliasRow int
	// BookFigureClasses are the unit classes whose spells the popup's figures
	// count, among the install's own classes up to LastInstallClass; none
	// counts every class (MAGIC-758).
	BookFigureClasses []int32
	LastInstallClass  int32
	// BookDurationSep joins the two durations of the book popup, and with
	// StoneCurseFromZero Stone Curse's least one is 0 there (R2-ENGINE-5821).
	BookDurationSep    string
	StoneCurseFromZero bool
	// StoneMirrorsAll folds the facing of a petrified unit onto nine frames
	// whatever its class stores (MAGIC-STONEDRAW-084); the second game folds
	// none of a class with sixteen (R2-ENGINE-784).
	StoneMirrorsAll bool
	effects         []EffectPresentation
	// brought is the mask of the spells a mod brings (Bringing).
	brought uint32
}

// Bringing is s for a table a mod brings the spells of mask into; s itself
// where it brings none.
func (s *SpellPresentation) Bringing(mask uint32) *SpellPresentation {
	if mask == 0 {
		return s
	}
	n := *s
	n.brought = mask
	return &n
}

// brings reports a spell row a mod brings.
func (s *SpellPresentation) brings(row int) bool {
	return row > 0 && row < rules.SpellNumberLimit && s.brought&(1<<row) != 0
}

// CountsFigures reports a class whose spells the popup's figures count. A mod's
// own class and an actor without one count too.
func (s *SpellPresentation) CountsFigures(class int32) bool {
	return len(s.BookFigureClasses) == 0 || class <= 0 || class > s.LastInstallClass || slices.Contains(s.BookFigureClasses, class)
}

// LightStep is one light stamp: a radius in cells and a level.
type LightStep struct {
	Radius int
	Level  uint8
}

// LightKind is how an effect lights the cells around it.
type LightKind uint8

const (
	LightNone LightKind = iota
	// LightPoint stamps Light at the object's cell.
	LightPoint
	// LightBurst stamps the set's BurstLight step of the frame.
	LightBurst
	// LightPath stamps each path point's cell at PathLightStep*frame.
	LightPath
	// LightCell stamps Light at each retained overlay cell.
	LightCell
)

// EffectPresentation is one identifier's row. The zero row, with no trail,
// is what an identifier no row names takes.
type EffectPresentation struct {
	ID int32
	// The cast object lives LifeTicks updates; with LifeDivisor the
	// caster-to-target distance over it, at least 1. A zero life shows no
	// object: the first update ends it (MAGIC-CASTSPAWN-033, R2-ENGINE-691).
	LifeTicks   int
	LifeDivisor int
	// Trail is which of the two trail sheets the object leaves, with
	// HasTrail.
	HasTrail bool
	Trail    int
	// SecondRecord builds a second record at the destination.
	SecondRecord bool
	// Hidden draws nothing for the object itself.
	Hidden   bool
	BaseOnly bool
	// Chain is the chain-cast identifier whose loaded record draws no path.
	Chain bool
	// Overlay draws the identifier at each retained area cell.
	Overlay bool
	// BurstLife is a cell object's life; 0 takes burstLifeDefault.
	BurstLife int
	// SoundDelay is the cue count a cell object's sound waits. The cue counts
	// down on the update that creates the object, so the sound plays with
	// frame SoundDelay-1.
	SoundDelay int
	// A falling piece draws frame FallFrames raised FallLift-FallStep*f
	// pixels while its frame f is below FallFrames, then frame f-FallFrames;
	// zero FallFrames draws frame f where it stands.
	FallFrames int
	FallLift   int
	FallStep   int
	LightKind  LightKind
	Light      LightStep
}

// Effect is identifier id's row; a spell a mod brings from the other game is
// drawn by the row its picture has there.
func (s *SpellPresentation) Effect(id int32) EffectPresentation {
	if s != nil {
		if g, own := rules.PictureOrigin(s.Game, id); g != s.Game && s.brings((int(id)-CastPicture(0))/2) {
			e := SpellPresentationOf(g).Effect(own)
			e.ID = id
			return e
		}
		for _, e := range s.effects {
			if e.ID == id {
				return e
			}
		}
	}
	return EffectPresentation{ID: id}
}

// Effects returns the effect rules as independent values.
func (s *SpellPresentation) Effects() []EffectPresentation {
	if s == nil {
		return nil
	}
	return append([]EffectPresentation(nil), s.effects...)
}

// Drive is identifier id's update arm in this game.
func (s *SpellPresentation) Drive(id int32) rules.EffectDrive {
	return rules.EffectDriveOf(s.Game, id)
}

// Flight is how many updates the cast object of id lives at a distance of
// dist PictureCellUnits. A negative dist counts as zero.
func (s *SpellPresentation) Flight(id int32, dist int) int {
	e := s.Effect(id)
	if e.LifeDivisor > 0 {
		return atLeastOne(max(dist, 0) / e.LifeDivisor)
	}
	return e.LifeTicks
}

// Travels reports whether id's object changes position over a life measured
// by distance.
func (s *SpellPresentation) Travels(id int32) bool {
	return s.Effect(id).LifeDivisor > 0 && s.Drive(id).Motion == rules.EffectTravel
}

// DrawsPath reports whether id draws a point list instead of one sprite.
func (s *SpellPresentation) DrawsPath(id int32) bool {
	return s.Drive(id).Motion == rules.EffectPath
}

// TrailSlot is id's trail sheet, or -1 for none.
func (s *SpellPresentation) TrailSlot(id int32) int {
	if e := s.Effect(id); e.HasTrail {
		return e.Trail
	}
	return -1
}

// CellLife is how many updates the cell object of id stands for.
func (s *SpellPresentation) CellLife(id int32) int {
	if life := s.Effect(id).BurstLife; life > 0 {
		return life
	}
	return burstLifeDefault
}

// OverlayPicture is the identifier a retained area cell of spell row draws,
// and whether it draws one.
func (s *SpellPresentation) OverlayPicture(row int) (int, bool) {
	id := BurstPicture(row)
	return id, s.Effect(int32(id)).Overlay
}

// voices reports a spell row with sound slots: the game's, or one a mod brings.
func (s *SpellPresentation) voices(row int) bool {
	return s != nil && row >= 1 && (row <= s.LastSoundRow || s.brings(row))
}

// CastSound is the sound slot a cast of row voices, or 0 outside the rows.
func (s *SpellPresentation) CastSound(row int) int {
	if !s.voices(row) {
		return 0
	}
	return soundBase + CastPicture(row)
}

// CellSound is the sound slot a cell object of row voices and the updates it
// waits, or slot 0 outside the rows.
func (s *SpellPresentation) CellSound(row int) (slot, delay int) {
	if !s.voices(row) {
		return 0, 0
	}
	id := BurstPicture(row)
	return soundBase + id, s.Effect(int32(id)).SoundDelay
}

// DrawnFrame is the sheet frame id's object draws at frame and how many
// pixels above its point it draws it.
func (s *SpellPresentation) DrawnFrame(id int32, frame int) (drawn, raise int) {
	e := s.Effect(id)
	switch {
	case e.FallFrames <= 0:
		return frame, 0
	case frame < e.FallFrames:
		return e.FallFrames, e.FallLift - e.FallStep*frame
	}
	return frame - e.FallFrames, 0
}

// BurstLightAt is a LightBurst effect's stamp at frame, and false for none.
func (s *SpellPresentation) BurstLightAt(frame int) (LightStep, bool) {
	switch {
	case frame >= 0 && frame < len(burstLightSteps):
		return burstLightSteps[frame], true
	case frame >= len(burstLightSteps) && s.HasBurstLightTail:
		return s.BurstLightTail, true
	}
	return LightStep{}, false
}

// spellPresentations are the sets by the name an edition's Spells field
// gives; the first row answers an unknown spell game.
var spellPresentations = rowtable.New("spell presentation", "Spells",
	rowtable.Row[*SpellPresentation]{Name: "rom1", Value: &firstSpellPresentation},
	rowtable.Row[*SpellPresentation]{Name: "rom2", Value: &secondSpellPresentation},
)

// SpellPresentationOf is the set of spell game game.
func SpellPresentationOf(game rules.SpellGame) *SpellPresentation {
	for _, r := range spellPresentations.Rows() {
		if r.Value.Game == game {
			return r.Value
		}
	}
	return spellPresentations.Rows()[0].Value
}

// SpellPresentationNamed is the set an edition names; a name without a row
// panics.
func SpellPresentationNamed(name string) *SpellPresentation { return spellPresentations.Of(name) }

// FirstSpellPresentation is the first game's set.
func FirstSpellPresentation() *SpellPresentation { return &firstSpellPresentation }

// soundBase is added to an identifier to give its sound slot, and
// PathLightStep is a path's light level per frame: both games' values.
const (
	soundBase           = 500
	PathLightStep uint8 = 10
)

// burstLightSteps is the light of a LightBurst effect by frame.
var burstLightSteps = []LightStep{{1, 16}, {2, 8}, {3, 0}, {3, 0}, {3, 8}, {3, 16}, {3, 24}, {3, 32}, {3, 40}, {3, 46}, {3, 46}}

// The first game's set: MAGIC-CASTSPAWN-033, MAGIC-BOLTSTILL-072,
// MAGIC-TRAIL-073, MAGIC-BURSTLIFE-034, MAGIC-OVERLAYART-051,
// ANIM-CAST-027, ANIM-147, MAGIC-265, MAGIC-270, MAGIC-271,
// MAGIC-UNITLIGHT-057.
var firstSpellPresentation = SpellPresentation{
	Game: rules.SpellGameFirst, LastSoundRow: len(rules.SpellProfile(rules.SpellGameFirst)),
	NamedRows: len(rules.SpellProfile(rules.SpellGameFirst)), BookRows: rules.SpellBookRows(rules.SpellGameFirst), DrainLifeAliasRow: 11,
	BookFigureClasses: []int32{23, 24}, LastInstallClass: 80, BookDurationSep: "-", StoneMirrorsAll: true,
	effects: []EffectPresentation{
		{ID: 10, LifeDivisor: 200, HasTrail: true, Trail: 0, LightKind: LightPoint, Light: LightStep{0, 16}},
		{ID: 12, LifeDivisor: 384, HasTrail: true, Trail: 1, LightKind: LightPoint, Light: LightStep{1, 16}},
		{ID: 13, BurstLife: burstLifeFire, LightKind: LightBurst},
		{ID: 15, Overlay: true, LightKind: LightCell, Light: LightStep{Radius: 1}},
		{ID: 20, LifeTicks: 1, Hidden: true},
		{ID: 23, Overlay: true},
		{ID: 25, Overlay: true},
		{ID: 27, BurstLife: burstLifeAcid},
		{ID: 30, LifeTicks: 1},
		{ID: 34, LifeTicks: 13, LightKind: LightPath, BaseOnly: true},
		{ID: 36, LifeTicks: 13, Chain: true, LightKind: LightPath, BaseOnly: true},
		{ID: 47, Overlay: true},
		{ID: 51, SoundDelay: 9, FallFrames: 8, FallLift: 28, FallStep: 4, BaseOnly: true}, // ANIM-551, ANIM-CAST-027, ANIM-046
		{ID: 60, LifeTicks: 21, SecondRecord: true, BaseOnly: true},
	},
}

// The second game's set: R2-ENGINE-445..448, R2-ENGINE-394. Lives other
// than the chain's 13 and Blizzard's 16, the trail-free travel of 18 and
// 40, the overlay join and LastSoundRow's silent slots are chosen.
// Teleport's two records of 21 updates are
// R2-ENGINE-703's; Heal's and Drain Life's one update R2-ENGINE-691's. A cast
// object no row names ends on its first update: the packet's life word is 0,
// from a unit caster or any other (R2-ENGINE-691, R2-ENGINE-1520,
// R2-ENGINE-445, R2-ENGINE-1567).
var secondSpellPresentation = SpellPresentation{
	Game: rules.SpellGameSecond, LastSoundRow: len(rules.SpellProfile(rules.SpellGameSecond)),
	BurstLightTail: LightStep{3, 0}, HasBurstLightTail: true,
	BookDurationSep: " -", StoneCurseFromZero: true,
	NamedRows: len(rules.SpellProfile(rules.SpellGameSecond)), BookRows: rules.SpellBookRows(rules.SpellGameSecond),
	effects: []EffectPresentation{
		{ID: 10, LifeDivisor: 200, HasTrail: true, Trail: 0, LightKind: LightPoint, Light: LightStep{0, 16}},
		{ID: 12, LifeDivisor: 384, HasTrail: true, Trail: 1, LightKind: LightPoint, Light: LightStep{1, 16}},
		{ID: 13, BurstLife: burstLifeFire, LightKind: LightBurst},
		{ID: 15, Overlay: true, LightKind: LightCell, Light: LightStep{Radius: 1}}, // R2-ENGINE-995
		{ID: 18, LifeDivisor: 200, LightKind: LightPoint, Light: LightStep{0, 16}},
		{ID: 21, Overlay: true},
		// The original's counter starts at -1 and voices at 8, with frame 8
		// (R2-ENGINE-446), so the cue waits 9.
		{ID: 23, SoundDelay: 9, FallFrames: 8, FallLift: 28, FallStep: 4, BaseOnly: true},
		{ID: 27, BurstLife: burstLifeAcid},
		{ID: 28, LifeTicks: 13, LightKind: LightPath, BaseOnly: true},
		{ID: 30, LifeTicks: 13, Chain: true, LightKind: LightPath, BaseOnly: true},
		{ID: 40, LifeDivisor: 200, LightKind: LightPoint, Light: LightStep{0, 16}},
		{ID: 43, Overlay: true},
		{ID: 54, LifeTicks: 21, SecondRecord: true, BaseOnly: true},
		{ID: 56, LifeTicks: 1, Hidden: true},
		{ID: 60, LifeTicks: 1},
	},
}
