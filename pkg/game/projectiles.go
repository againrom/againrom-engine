package game

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/pal"
	"againrom/pkg/formats/spr256"
	"againrom/pkg/render/terrain"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The projectile art loader: the registry a cast's picture is looked up in,
// and the sheet behind each row.
//
// It is LoadUnits' own shape one registry over — GPU-free and headless,
// nothing here builds a texture or opens a window — and it is deliberately
// NOT the engine's own shape. The original loads a projectile sheet lazily,
// on its first draw; this loads every one it can with the registry, so a
// -check run reaches them all with no graphics context and no cast stutters
// on its first frame.

// ProjectileRegistry is the ADDRESS the projectile records are loaded from —
// UnitRegistry's sibling and the same shape: the graphics container's identity
// segment and the entry inside it, folded and forward-separated.
const ProjectileRegistry = graphicsPrefix + data.ProjectilePrefix + "projectiles.reg"

// ProjectileArtEvidence is a no-pixels diagnostic of one installed projectile
// row and the decoded sheet behind it. The raw payload is reduced to a digest;
// developer tools can compare lawful roots without writing converted game data.
type ProjectileArtEvidence struct {
	Path             string
	PayloadSHA256    [32]byte
	Frames, Phases   int
	Width, Height    int
	CenterX, CenterY int
}

// InspectProjectileArt resolves one picture through the production registry,
// loader and archive path. It is read-only and opens no window.
func InspectProjectileArt(src terrain.EntrySource, picture int) (ProjectileArtEvidence, error) {
	records, err := loadProjectileRecords(src)
	if err != nil {
		return ProjectileArtEvidence{}, err
	}
	record, ok := records.ByID(int32(picture))
	if !ok || record.SpritePath() == "" {
		return ProjectileArtEvidence{}, fmt.Errorf("projectile picture %d names no readable sheet", picture)
	}
	path := strings.TrimSuffix(ProjectileRegistry, data.ProjectilePrefix+"projectiles.reg") + record.SpritePath()
	payload, err := src.ReadFile(path)
	if err != nil {
		return ProjectileArtEvidence{}, err
	}
	set := projectileSet(src, records, rules.SpellGameFirst)
	sheet := set.Sheet(picture)
	if sheet == nil {
		return ProjectileArtEvidence{}, fmt.Errorf("projectile picture %d sheet did not decode", picture)
	}
	out := ProjectileArtEvidence{Path: path, PayloadSHA256: sha256.Sum256(payload),
		Frames: len(sheet.Frames), Phases: sheet.Phases, CenterX: sheet.CenterX, CenterY: sheet.CenterY}
	if frame := sheet.Frame(0); frame != nil {
		out.Width, out.Height = frame.Width, frame.Height
	}
	return out, nil
}

// CastFigureEvidence is one drawn tick of one cast, measured through the
// production loader and the production draw (1004). It is a developer tool's
// answer, not a picture: counts and points, no pixels.
type CastFigureEvidence struct {
	Picture   int
	Life      int
	Age       int
	Stamps    int
	Trail     int
	Burst     int
	First     image.Point
	Last      image.Point
	MaxOffset int
	// Frames is each stamp's sheet frame, in draw order.
	Frames []int
}

// InspectCastFigure releases the World record a cast of spell leaves, from
// cell (0,0) toward cell (cells,0), on the art this install ships, and answers
// what the viewer is handed on each tick the record flies. It is read-only and
// opens no window.
func InspectCastFigure(src terrain.EntrySource, spell, cells int) ([]CastFigureEvidence, error) {
	set, err := LoadProjectiles(src)
	if err != nil {
		return nil, err
	}
	w, err := sim.NewSpelledWorld(1, sim.Bounds{Width: 32, Height: 32}, sim.ModeCanonical,
		nil, nil, nil, nil)
	if err != nil {
		return nil, err
	}
	mw := &mapWorld{world: w, projectiles: set, swing: map[sim.EntityID]int{},
		phase: map[sim.EntityID]sim.AttackPhase{}, castRun: map[sim.EntityID]castRun{}}
	events := []sim.CastEvent{{Caster: 1, Target: 2, AtCell: true, Spell: uint16(spell),
		FromX: 0, FromY: 0, ToX: int32(cells), ToY: 0}}
	mw.releaseObservedCasts(events)
	mw.keepCastLook(events[0])

	picture := data.CastPicture(spell)
	sheet := set.Sheet(picture)
	var out []CastFigureEvidence
	for age := 0; age < 64; age++ {
		records, _ := mw.armedRecords()
		if len(records) == 0 {
			break
		}
		p := records[0]
		row := CastFigureEvidence{Picture: picture, Age: age, Life: age + int(p.ActionSegments) + 1}
		for _, d := range mw.savedProjectileScene(true) {
			switch {
			case d.Sheet == set.SmokeSheet(0) || d.Sheet == set.SmokeSheet(1):
				row.Trail++
			case d.Sheet == sheet:
				if row.Stamps == 0 {
					row.First = d.Pos
				}
				row.Last = d.Pos
				row.Stamps++
				row.Frames = append(row.Frames, d.Frame)
				if o := offsetFromLine(d, row.First); o > row.MaxOffset {
					row.MaxOffset = o
				}
			}
		}
		out = append(out, row)
		mw.noteShotPreMoves()
		sim.StepReported(w, nil)
		mw.advanceShotTrails()
	}
	return out, nil
}

// InspectWeaponRelease is InspectCastFigure for a staff whose castSpell is
// spell: its cast-diverted release leaves the same cast record (SAV-1129).
func InspectWeaponRelease(src terrain.EntrySource, spell, cells int) ([]CastFigureEvidence, error) {
	return InspectCastFigure(src, spell, cells)
}

// offsetFromLine is a point's distance from the cast's own straight line, in
// ShotScale units. The line here runs along x, so it is the y term alone.
func offsetFromLine(d ui.SpellBolt, first image.Point) int {
	y := d.Pos.Y
	if d.Display {
		y -= first.Y
	}
	if y < 0 {
		return -y
	}
	return y
}

// LoadProjectiles decodes the projectile records and their sheets' every
// frame out of the graphics container into the render tier's bundle.
//
// The bundle is keyed by PICTURE ID, which is the id a spell computes and the id
// the engine's own record array is indexed by, so a lookup downstream is a
// subscript rather than a search.
//
// ONLY AN UNREADABLE OR UNPARSEABLE REGISTRY IS AN ERROR, and the read error
// is returned unwrapped so a front end's -check can test it with errors.Is.
// Every other failure is a SKIP that leaves the picture without a sheet:
//
//   - an entry that is not in the archive;
//   - a stream the decoder refuses;
//   - a .16a sheet with no colour table of its own. Every shipped .16a row
//     carries one and sets the registry's Palette bit;
//   - a .256 sheet whose row names a table that is not there: its own when
//     the sheet carries none, or the shared projectiles.pal when the install
//     holds no readable one (indexedEffectFrames);
//   - a sheet holding no frames.
//
// A skipped picture draws nothing, which is a state the drawing side already has
// an answer for: 21 of the 28 spell ids compute a picture with no record at all.
func LoadProjectiles(src terrain.EntrySource) (*terrain.EffectSet, error) {
	return loadProjectilesFor(src, rules.SpellGameFirst)
}

// loadProjectilesFor is LoadProjectiles with each sheet's clock taken from
// game's update arms.
func loadProjectilesFor(src terrain.EntrySource, game rules.SpellGame) (*terrain.EffectSet, error) {
	records, err := loadProjectileRecords(src)
	if err != nil {
		return nil, err
	}
	return projectileSet(src, records, game), nil
}

func loadProjectileRecords(src terrain.EntrySource) (*data.Projectiles, error) {
	if src == nil {
		return nil, fmt.Errorf("%s: no graphics archive", ProjectileRegistry)
	}
	r, err := readRegistry(src, ProjectileRegistry, false)
	if err != nil {
		return nil, err
	}
	records, err := data.LoadProjectiles(r)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ProjectileRegistry, err)
	}

	return records, nil
}

func loadProjectileRecordsOrAbsent(src terrain.EntrySource) (*data.Projectiles, error) {
	records, err := loadProjectileRecords(src)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return records, err
}

func projectileSet(src terrain.EntrySource, records *data.Projectiles, game rules.SpellGame) *terrain.EffectSet {
	set := &terrain.EffectSet{Sheets: make(map[int]*terrain.EffectSheet), Pictures: make(map[int]bool)}
	// The sheets are memoised on their ADDRESS and the table they are drawn
	// through, so two rows naming one file hold one slice of frames — pointer
	// for pointer — and the frame-keyed texture cache downstream uploads it
	// once. Two of the shipped rows do name one file.
	type sheetKey struct {
		path   string
		shared bool
	}
	decoded := make(map[sheetKey][]*terrain.EffectFrame)
	siblings := sheetCache{src: src, decoded: make(map[string]*spr256.Sprite), converted: make(map[string][]*terrain.StaticFrame)}
	shared := sharedProjectileTable(src)
	for _, id := range records.IDs() {
		p, _ := records.ByID(id)
		set.Pictures[int(id)] = true
		if p.Homing != 0 {
			if set.Homing == nil {
				set.Homing = make(map[int]bool)
			}
			set.Homing[int(id)] = true
		}
		if p.Palette == 0 {
			if set.Unpaletted == nil {
				set.Unpaletted = make(map[int]bool)
			}
			set.Unpaletted[int(id)] = true
		}
		path := p.SpritePath()
		if path == "" {
			continue
		}
		key := sheetKey{path: path, shared: p.A16 == 0 && p.Palette == 0}
		frames, tried := decoded[key]
		if !tried {
			if p.A16 != 0 {
				frames = effectFrames(src, graphicsPrefix+path)
			} else {
				frames = indexedEffectFrames(src, graphicsPrefix+path, key.shared, shared)
			}
			decoded[key] = frames
			if p.A16 == 0 && p.Palette != 0 {
				paired := siblings.boundaryFrames(siblings.frames(path), path, p.OverlayPath())
				if len(paired) == len(frames) {
					for i, frame := range frames {
						frame.Boundary = paired[i]
					}
				}
			}
		}
		if len(frames) == 0 {
			continue
		}
		set.Sheets[int(id)] = &terrain.EffectSheet{
			Frames:         frames,
			Phases:         int(p.Phases),
			RotationPhases: int(p.RotationPhases),
			Flip:           p.Flip != 0,
			Clock:          effectClock(game, id),
			// The registry's own Width and Height HALVED, which is what the draw
			// subtracts from the object's point. They are the centring offsets and
			// not the art's size, and on shipped rows the two disagree — carried
			// across as stated, never reconciled with the frame.
			CenterX: int(p.Width) / 2,
			CenterY: int(p.Height) / 2,
		}
	}
	loadSmokeSheets(src, set)
	return set
}

// smokeEntry is the address of one trail sheet inside the graphics
// container. The two sheets are loaded by CONSTRUCTED PATH and not through
// the registry, which is what the engine's own registry loader does with
// them: it reads projectiles.reg's 31 rows and then, outside the loop, opens
// graphics\projectiles\smoke%d\sprites.16a for 0 and 1 into a two-slot
// global (`REG-PROJ-086`). They are the only projectile art no ID addresses.
const smokeEntry = graphicsPrefix + data.ProjectilePrefix + "smoke%d/sprites.16a"

// loadSmokeSheets fills the bundle's two trail sheets. A sheet that is absent or
// will not decode is left nil, on the loader's own rule above: nothing here is
// an error, and a nil trail sheet draws no trail.
//
// A trail sheet has NO REGISTRY ROW, so it states no Phases, no RotationPhases
// and no centring halves. The phase count is its own frame count, the rotation
// count is one — the trail is stamped without a facing — and the halves are the
// art's own, because the registry's Width and Height are what the draw would
// otherwise subtract and this sheet has none.
func loadSmokeSheets(src terrain.EntrySource, set *terrain.EffectSet) {
	for slot := range set.Smoke {
		frames := effectFrames(src, fmt.Sprintf(smokeEntry, slot))
		if len(frames) == 0 {
			continue
		}
		set.Smoke[slot] = &terrain.EffectSheet{
			Frames:         frames,
			Phases:         len(frames),
			RotationPhases: 1,
			Clock:          terrain.EffectClockDirect,
			CenterX:        frames[0].Width / 2,
			CenterY:        frames[0].Height / 2,
		}
	}
}

// loadProjectilesOrNil is the front end's own call: the bundle, or nil for an
// install whose projectile registry is absent or will not parse.
//
// IT SWALLOWS THE ERROR ON PURPOSE, unlike the object, unit and structure
// loaders beside it, whose failure stops a window from opening. Those three are
// the map's own furniture and a run without them is a run missing its ground. A
// projectile sheet is what a cast looks like, and the font's rule holds: a
// mission does not fail to open over a cosmetic asset.
func loadProjectilesOrNil(src terrain.EntrySource, game rules.SpellGame) *terrain.EffectSet {
	set, err := loadProjectilesFor(src, game)
	if err != nil {
		return nil
	}
	return set
}

// effectClock is which phase clock a picture runs in game: its update arm's
// frame rule (rules.EffectDriveOf, ANIM-PHASECLOCK-028), resolved once at
// load because the render tier has no picture ids.
func effectClock(game rules.SpellGame, picture int32) terrain.EffectClock {
	switch rules.EffectDriveOf(game, picture).Frame {
	case rules.FrameCounterLess1:
		return terrain.EffectClockDirect
	case rules.FrameCounter, rules.FrameFoundCounter:
		return terrain.EffectClockRaw
	}
	return terrain.EffectClockHalf
}

// effectFrames is one sheet's every frame, or nil for any of the ways it
// cannot be built.
//
// THE BLEND IS the one .16a frame converter's (spr16.FrameA.Colors), the same
// resolution the attack pointer and the inventory icon take.
func effectFrames(src terrain.EntrySource, addr string) []*terrain.EffectFrame {
	return loadEffectFrames(src, addr, sheetKind16A, false, nil)
}

// loadEffectFrames is the one effect sheet reader: every frame of the sheet at
// addr, or nil when it cannot be built, with the frames of a mod's dense sheet
// beside them. A failure is never reported.
func loadEffectFrames(src entrySource, addr string, kind sheetKind, shared bool, sharedTable *[256]color.RGBA) []*terrain.EffectFrame {
	sheet, err := readInstallSheet(src, addr, kind)
	if err != nil {
		return nil
	}
	frames := sheetEffectFrames(sheet, shared, sharedTable)
	if !shared {
		sharedTable = nil
	}
	dense := denseBeside(src, addr)
	for i, f := range frames {
		f.Dense = dense.at(i, sharedTable)
	}
	return frames
}

// sheetEffectFrames resolves a decoded sheet's frames through the shared table
// when shared is set and through the sheet's own otherwise.
func sheetEffectFrames(sheet *installSheet, shared bool, sharedTable *[256]color.RGBA) []*terrain.EffectFrame {
	table := sheet.ownTable()
	own := table
	if shared {
		table, own = sharedTable, nil
	}
	if table != nil {
		table = projectileShades(*table)
	}
	frames := sheet.effectFrames(table)
	for i, f := range frames {
		if own != nil {
			f.Own = sheet.colors(i, own)
		}
	}
	return frames
}

// projectileShades is a .256 projectile's colour table at shade row 0, which
// every flying one takes: no cell light and no fog (SPR256-205).
func projectileShades(table [256]color.RGBA) *[256]color.RGBA {
	for i, c := range table {
		table[i] = terrain.SpriteRGBA(c, [3]uint8{}, 0, false)
	}
	return &table
}

// effectSheetFrames is effectFrames over the bytes of a sheet.
func effectSheetFrames(b []byte) []*terrain.EffectFrame {
	sheet, err := decodeInstallSheet("", b, sheetKind16A)
	if err != nil {
		return nil
	}
	return sheetEffectFrames(sheet, false, nil)
}

// projectileTableEntry is the shared colour table a .256 row with Palette 0
// is drawn through (PAL-PROJ-011). projectile_.pal beside it is loaded by the
// engine and never drawn with, so it is not read here.
const projectileTableEntry = graphicsPrefix + data.ProjectilePrefix + "projectiles.pal"

// sharedProjectileTable is projectiles.pal's 256 colours at full opacity, or
// nil for an install without a readable one.
func sharedProjectileTable(src terrain.EntrySource) *[256]color.RGBA {
	raw, err := src.ReadFile(projectileTableEntry)
	if err != nil {
		return nil
	}
	t, err := pal.Decode(raw)
	if err != nil {
		return nil
	}
	table := t.Opaque()
	return &table
}

// indexedEffectFrames is one .256 sheet's every frame, resolved through the
// table its row names (REG-PROJ-087, ANIM-CAST-027): the shared table when
// shared is set, whatever the sheet carries, and the sheet's own otherwise.
// It is nil when that table is missing or the stream will not decode.
//
// The format has no coverage, so an opaque pixel takes its entry at full
// opacity and a hole stays the zero value. An own table also takes the light's
// tint at the draw.
func indexedEffectFrames(src terrain.EntrySource, addr string, shared bool, sharedTable *[256]color.RGBA) []*terrain.EffectFrame {
	return loadEffectFrames(src, addr, sheetKind256, shared, sharedTable)
}

// effectSheetCheck is the projectile loader's test of a mod's sheet read as
// a .16a one (a16) or a .256 one: a frame reads from it. A .256 sheet may be
// drawn through the install's shared table, so only its frames are asked of it.
func effectSheetCheck(a16 bool) func([]byte) error {
	return func(b []byte) error {
		read := false
		if a16 {
			read = len(effectSheetFrames(b)) > 0
		} else if sheet, err := decodeInstallSheet("", b, sheetKind256); err == nil {
			read = sheet.count() > 0
		}
		if !read {
			return wordErr("editor.spells.err.sheet")
		}
		return nil
	}
}

// indexedSheetFrames is indexedEffectFrames over the bytes of a sheet.
func indexedSheetFrames(b []byte, shared bool, sharedTable *[256]color.RGBA) []*terrain.EffectFrame {
	sheet, err := decodeInstallSheet("", b, sheetKind256)
	if err != nil {
		return nil
	}
	return sheetEffectFrames(sheet, shared, sharedTable)
}
