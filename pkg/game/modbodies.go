package game

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"path"
	"sort"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/spr256"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
)

// SetModBodies applies what the mods choose about hero bodies: the body a
// weapon is drawn with, and the body sheets mods supply. It runs once, after
// SetMods and before any game is opened. A refusal names the mod, the file and
// the line.
//
// The choice reaches every reader of the body list through this front end's
// own filesystem (ModBodyChoiceAddress), and every supplied sheet is built
// into this front end's unit bundle under both body directories, so a hero
// drawn with it never reads the archive for it. The class key stays the
// shipped body's (data.HeroAppearance): the mods change pictures only.
func (f *FrontEnd) SetModBodies(bodies mod.BodyData) error {
	_, _, err := f.setModBodies(bodies)
	return err
}

// errModFrontEnd is the one refusal of a mod set on a front end without the
// definition table, weapon table, archives or unit bundle the mods are applied
// to and checked against; the editor words it through its window words.
var errModFrontEnd = mod.Refuse("editor.mod.err.bodyinstall", errors.New("the front end has no definition table, weapon table, archives or unit bundle to carry the mods"))

// setModBodies is SetModBodies answering the fields a later mod set over an
// earlier one.
func (f *FrontEnd) setModBodies(bodies mod.BodyData) ([]mod.Override, mod.Warnings, error) {
	if bodies.Empty() {
		return nil, nil, nil
	}
	if f.Table == nil || f.Table.Weapons == nil || f.Archives == nil || f.Archives.Containers == nil || f.Units == nil {
		return nil, nil, errModFrontEnd
	}
	src := f.Archives.Containers
	list, built, overrides, warnings, err := layerModBodies(src, f.Units, f.Table.Weapons, f.Bodies, bodies)
	if err != nil {
		return nil, nil, err
	}

	if err := f.setBodyList(list); err != nil {
		return nil, nil, err
	}

	units := cloneCandidateUnits(f.Units)
	if units.Bodies == nil {
		units.Bodies = make(map[string]*terrain.UnitClass, len(built))
	}
	for key, class := range built {
		units.Bodies[key] = class
	}
	f.Units = units
	return overrides, warnings, nil
}

// setBodyList makes list, carrying the mods' choices, the body list of this
// front end: served at ModBodyChoiceAddress for every reader of the list, and
// the table's.
func (f *FrontEnd) setBodyList(list data.BodyList) error {
	if err := f.modFileLayer(mod.Precedence{}, nil).serveBytes("", "", ModBodyChoiceAddress, encodeBodyChoice(list)); err != nil {
		return err
	}
	f.Bodies = list
	f.Table.Mods.Bodies = list
	return nil
}

// resolveModBodies checks the mods' bodies against the install and answers the
// body list carrying their choices and every supplied body built under both
// body directories, keyed as the unit bundle keys bodies.
func resolveModBodies(src entrySource, units *terrain.UnitSet, weapons data.Collection, list data.BodyList,
	bodies mod.BodyData) (data.BodyList, map[string]*terrain.UnitClass, error) {
	list, built, _, _, err := layerModBodies(src, units, weapons, list, bodies)
	return list, built, err
}

// weaponBodyKind names a weapon body record in a refusal and an override.
const weaponBodyKind = "weapon row"

// layerModBodies is resolveModBodies answering, too, the fields a later mod
// set over an earlier one and the warnings of the sheets it built. The body
// sheets merge through mod.MergeBodySheets; the weapon bodies merge through
// mod.Merge over layer 0, the shipped body list, keyed by weapon row.
func layerModBodies(src entrySource, units *terrain.UnitSet, weapons data.Collection, list data.BodyList,
	bodies mod.BodyData) (data.BodyList, map[string]*terrain.UnitClass, []mod.Override, mod.Warnings, error) {
	if list.Len() == 0 {
		return list, nil, nil, nil, errors.New("the install has no body list for the mods' bodies")
	}
	sheets, overrides, err := mod.MergeBodySheets(bodies)
	if err != nil {
		return list, nil, nil, nil, err
	}
	built := map[string]*terrain.UnitClass{}
	var warnings mod.Warnings
	warned := map[string]bool{}
	for _, b := range sheets {
		name := data.HeroBody(b.Name)
		classes, w, err := buildModBody(src, units, b, warned, nil)
		if err != nil {
			return list, nil, nil, nil, err
		}
		warnings = append(warnings, w...)
		built[data.HeroBodyKey(data.HeroDirHeroes, name)] = classes[0]
		built[data.HeroBodyKey(data.HeroDirHeroesLight, name)] = classes[1]
		list = list.WithModBody(name, data.ModBody{WeaponLast: b.WeaponLast})
	}
	type weaponBody struct {
		row  int
		body string
	}
	var layer0 []weaponBody
	for row := 1; row <= list.Len(); row++ {
		if b := list.Entry(row - 1); b != "" {
			layer0 = append(layer0, weaponBody{row: row, body: string(b)})
		}
	}
	for _, r := range list.AddedRows() {
		if b := list.RowEntry(r[0]); b != "" {
			layer0 = append(layer0, weaponBody{row: r[0], body: string(b)})
		}
	}
	chosen := map[int]mod.WeaponBody{}
	patches := make([]mod.Patch[int, weaponBody], 0, len(bodies.Weapons))
	for _, w := range bodies.Weapons {
		row, err := modWeaponRow(weapons, w)
		if err != nil {
			return list, nil, nil, nil, err
		}
		if first, dup := chosen[row]; dup && first.Mod == w.Mod {
			return list, nil, nil, nil, itemFileError(w.Mod, w.File, w.Line, "weapon row %d already has a body from mod %q (%s:%d)", row, first.Mod, first.File, first.Line)
		}
		if list.RowEntry(row) == "" {
			return list, nil, nil, nil, itemFileError(w.Mod, w.File, w.Line, "weapon row %d has no body in the install's body list; a mapping changes the body of a weapon the game draws", row)
		}
		body := data.HeroBody(w.Body)
		if strings.HasSuffix(w.Body, string(data.HeroShieldSuffix)) {
			return list, nil, nil, nil, itemFileError(w.Mod, w.File, w.BodyLine, "body %q ends in the shield suffix; the shield slot chooses the shield form", w.Body)
		}
		if _, modded := list.ModBodyOf(body); !modded && !shippedBodyInBoth(src, body) {
			return list, nil, nil, nil, itemFileError(w.Mod, w.File, w.BodyLine, "body %q is not a body the install ships under both %s and %s, nor one a loaded mod supplies", w.Body, data.HeroDirHeroes, data.HeroDirHeroesLight)
		}
		chosen[row] = w
		patches = append(patches, mod.Patch[int, weaponBody]{Source: mod.Source{Mod: w.Mod, File: w.File, Line: w.Line}, Key: row,
			Fields: []mod.PatchField{{Name: "body", Line: w.BodyLine}}, Apply: func(r *weaponBody) { r.body = w.Body }})
	}
	if len(patches) > 0 {
		l, err := mod.Merge(weaponBodyKind, layer0, func(r weaponBody) int { return r.row }, patches, bodies.Order, nil)
		if err != nil {
			return list, nil, nil, nil, err
		}
		overrides = append(overrides, l.Overrides...)
		for _, r := range l.Records {
			if _, named := l.Named[r.row]; !named {
				continue
			}
			body := data.HeroBody(r.body)
			if _, modded := list.ModBodyOf(body); !modded && !shippedShieldFormInBoth(src, body) {
				list = list.WithoutShieldForm(body)
			}
			list = list.WithWeaponBody(r.row, body)
		}
	}
	return list, built, overrides, warnings, nil
}

// shippedBody reports whether name is a body the original's name chain knows
// or the install carries a sheet for under either body directory.
func shippedBody(src entrySource, name data.HeroBody) bool {
	if _, known := data.HeroBodyClass(name); known {
		return true
	}
	for _, dir := range []string{data.HeroDirHeroes, data.HeroDirHeroesLight} {
		if _, err := src.ReadFile(graphicsPrefix + data.HeroSheetPath(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// shippedBodyInBoth reports whether the install carries a sheet for name under
// both body directories, which a fighter's body needs.
func shippedBodyInBoth(src entrySource, name data.HeroBody) bool {
	for _, dir := range []string{data.HeroDirHeroes, data.HeroDirHeroesLight} {
		if _, err := src.ReadFile(graphicsPrefix + data.HeroSheetPath(dir, name)); err != nil {
			return false
		}
	}
	return true
}

// shippedShieldFormInBoth reports whether the install carries the shield form
// of name under both body directories.
func shippedShieldFormInBoth(src entrySource, name data.HeroBody) bool {
	return shippedBodyInBoth(src, name+data.HeroShieldSuffix)
}

// weaponRowName is the name the weapon table gives row, the name a mapping
// states its weapon by; "" for a row the table leaves unnamed or lacks.
func weaponRowName(weapons data.Collection, row int) string {
	if row <= 0 || row >= weapons.Len() {
		return ""
	}
	return weapons.EntryName(row)
}

// modWeaponRow resolves a mapping's weapon to its definition row: the row
// whose name the mapping gives, the row it gives, and both agreeing when it
// gives both.
func modWeaponRow(weapons data.Collection, w mod.WeaponBody) (int, error) {
	row := 0
	if w.Weapon != "" {
		want := strings.Join(strings.Fields(w.Weapon), " ")
		for i := 1; i < weapons.Len(); i++ {
			if weapons.EntryName(i) == want {
				row = i
				break
			}
		}
		if row == 0 {
			return 0, itemFileError(w.Mod, w.File, w.WeaponLine, "the weapon table has no row named %q", w.Weapon)
		}
	}
	if w.Row != 0 {
		if w.Row >= weapons.Len() || weapons.EntryName(w.Row) == "" {
			return 0, itemFileError(w.Mod, w.File, w.RowLine, "the weapon table has no row %d", w.Row)
		}
		if row != 0 && row != w.Row {
			return 0, itemFileError(w.Mod, w.File, w.RowLine, "row %d is %q, not %q (row %d)", w.Row, weapons.EntryName(w.Row), w.Weapon, row)
		}
		row = w.Row
	}
	return row, nil
}

// modBodyBase is the sheet path, without its extension, a body under dir is
// served at inside the graphics container.
func modBodyBase(b mod.BodySheet, dir string) string {
	return path.Join("mod", b.Mod, "bodies", b.Name, dir, "sprites")
}

// buildModBody checks and builds a body under both hero directories.
func buildModBody(src entrySource, units *terrain.UnitSet, b mod.BodySheet, warned map[string]bool,
	pending func(rel string) ([]byte, bool)) ([2]*terrain.UnitClass, mod.Warnings, error) {
	var out [2]*terrain.UnitClass
	name := data.HeroBody(b.Name)
	if shippedBody(src, name) {
		return out, nil, itemFileError(b.Mod, b.File, b.NameLine, "body %q is a body the install ships; a supplied body takes a name of its own", b.Name)
	}
	var warnings mod.Warnings
	for i, dir := range []string{data.HeroDirHeroes, data.HeroDirHeroesLight} {
		class, w, err := modBodyClass(src, units, b, dir, warned, pending)
		if err != nil {
			return out, nil, err
		}
		warnings = append(warnings, w...)
		out[i] = class
	}
	return out, warnings, nil
}

// modBodyClass builds one supplied body under one directory on the class a
// body name the chain does not know is drawn as (data.HeroUnmatchedClass),
// through the composition a shipped body takes (composeHeroBody). A PNG sheet
// is cut into frames in the order the block arithmetic reads them, on the
// geometry the mod states, drawn in its own colours, and answers the warnings
// its colours lose. A .256 sheet and its outline decode as a shipped sheet,
// on the units.reg keys the mod states over that class, with owner shading.
// A body whose keys give dying phases is its own corpse; any other takes the
// shipped dying body of the same directory.
//
// warned holds the PNG files already warned about, so a file shared by both
// directories or by two bodies is named once.
func modBodyClass(src entrySource, units *terrain.UnitSet, b mod.BodySheet, dir string, warned map[string]bool,
	pending func(rel string) ([]byte, bool)) (*terrain.UnitClass, mod.Warnings, error) {
	sheetPath, line := b.Heroes, b.HeroesLine
	if dir == data.HeroDirHeroesLight {
		sheetPath, line = b.HeroesLight, b.HeroesLightLine
	}
	bad := func(format string, args ...any) error {
		return itemFileError(b.Mod, b.File, line, "%s %q: %s", dir, sheetPath, fmt.Sprintf(format, args...))
	}
	base := units.Classes[data.HeroUnmatchedClass]
	if base == nil {
		return nil, nil, bad("the install's unit registry has no class %d to take the body's other fields from", data.HeroUnmatchedClass)
	}
	var raw []byte
	var err error
	if pending != nil {
		if rel, pathErr := mod.BodySheetPicture.Path(sheetPath); pathErr != nil {
			err = pathErr
		} else if got, drafted := pending(rel); drafted {
			if got == nil {
				err = fs.ErrNotExist
			} else {
				raw = got
			}
		}
	}
	if raw == nil && err == nil {
		raw, _, err = mod.BodySheetPicture.ReadIn(b.Dir, sheetPath)
	}
	if err != nil {
		return nil, nil, mod.WithWords(bad("%v", err), err)
	}
	rec := *base
	var frames, boundary []*terrain.StaticFrame
	var warnings mod.Warnings
	ownDying := false
	if b.Is256() {
		var outline []byte
		if b.Dir != "" {
			outline, err = mod.ReadBeside(b.Dir, sheetPath, mod.CreatureOverlay, pending)
			if err != nil {
				return nil, nil, mod.WithWords(bad("%v", err), err)
			}
		} else if pending != nil {
			outline, _ = pending(path.Join(path.Dir(sheetPath), mod.CreatureOverlay))
		}
		sheet, overlay := data.UnitSheetPaths(modBodyBase(b, dir))
		mem := memorySource{graphicsPrefix + sheet: raw}
		if outline != nil {
			mem[graphicsPrefix+overlay] = outline
		}
		own := sheetCache{src: mem, decoded: map[string]*spr256.Sprite{}, converted: map[string][]*terrain.StaticFrame{}}
		if frames = own.frames(sheet); len(frames) == 0 {
			if err := sheetCheck(raw); err != nil {
				return nil, nil, bad("%v", err)
			}
			return nil, nil, bad("the sheet holds no frame")
		}
		boundary = own.boundaryFrames(frames, sheet, overlay)
		s := base.Selection
		reg := data.UnitClass{Z: int32(base.Z), TileSize: int32(base.TileSize), Projectile: int32(base.Projectile),
			ShootDelay: int32(base.ShootDelay), SelectionX1: int32(s.Min.X), SelectionY1: int32(s.Min.Y),
			SelectionX2: int32(s.Max.X), SelectionY2: int32(s.Max.Y)}
		for _, v := range base.ShootOffset {
			reg.ShootOffset = append(reg.ShootOffset, int32(v))
		}
		fail := func(_, format string, args ...any) error {
			return mod.Source{Mod: b.Mod, File: b.File, Line: b.ClassLine}.Errorf(format, args...)
		}
		if err := applyClassKeys(&reg, b.Class, "body", b.Name, fail); err != nil {
			return nil, nil, err
		}
		for _, k := range []struct {
			name string
			v    int32
		}{{"Width", reg.Width}, {"Height", reg.Height}, {"MovePhases", reg.MovePhases}, {"AttackPhases", reg.AttackPhases}} {
			if k.v <= 0 {
				return nil, nil, mod.Source{Mod: b.Mod, File: b.File, Line: b.ClassLine}.Errorf(
					"body %q: class sets no %s above 0", b.Name, k.name)
			}
		}
		anim := reg.Anim()
		if len(frames) < anim.Total {
			return nil, nil, bad("the sheet holds %d frames and the class keys address %d", len(frames), anim.Total)
		}
		rec.Width, rec.Height = int(reg.Width), int(reg.Height)
		rec.CenterX, rec.CenterY = int(reg.CenterX), int(reg.CenterY)
		rec.Selection = image.Rect(int(reg.SelectionX1), int(reg.SelectionY1), int(reg.SelectionX2), int(reg.SelectionY2))
		rec.Anim = unitAnim(anim)
		rec.OwnerShaded = true
		rec.Z, rec.TileSize = int(reg.Z), int(reg.TileSize)
		rec.Projectile, rec.ShootDelay = int(reg.Projectile), int(reg.ShootDelay)
		rec.ShootOffset = shootOffsets(reg.ShootOffset)
		ownDying = reg.DyingPhases > 0
	} else {
		img, err := decodeModPicture(raw, plainPictureRule)
		if err != nil {
			return nil, nil, bad("%v", err)
		}
		var facts bodySheetFacts
		if frames, facts, err = cutBodySheet(img, b); err != nil {
			return nil, nil, bad("%v", err)
		}
		rec.Width, rec.Height = b.Width, b.Height
		rec.CenterX, rec.CenterY = b.OriginX, b.OriginY
		rec.Anim = unitAnim(modBodyAnim(b))
		rec.OwnerShaded = false
		if b.HasSelection {
			s := b.Selection
			rec.Selection = image.Rect(s[0], s[1], s[2], s[3])
		}
		at := mod.Source{Mod: b.Mod, File: b.File, Line: line}
		file := b.Mod + "\x00" + b.Dir + "\x00" + sheetPath
		if warned[file] {
			facts = bodySheetFacts{}
		}
		warned[file] = true
		if facts.SemiAlpha > 0 {
			warnings = append(warnings, at.Errorf("%s %q: the sheet holds %d pixels with alpha 1 to 254, drawn opaque",
				dir, sheetPath, facts.SemiAlpha))
		}
		if facts.Colours > 256 {
			warnings = append(warnings, at.Errorf("%s %q: the sheet holds %d colours, more than 256; the low %d bits of each channel are dropped",
				dir, sheetPath, facts.Colours, facts.Dropped))
		}
	}
	if ownDying {
		drawn := composeHeroBody(&rec, frames, boundary, nil)
		drawn.Corpse, drawn.OwnCorpse = drawn, true
		return drawn, warnings, nil
	}
	sheets := sheetCache{src: src, decoded: map[string]*spr256.Sprite{}, converted: map[string][]*terrain.StaticFrame{}}
	return composeHeroBody(&rec, frames, boundary, heroDyingBody(&sheets, units, dir, false)), warnings, nil
}

// modBodyAnim is a supplied body's descriptor, derived by the same arithmetic
// a registry class takes: no wind-up, no dying or bone block (a fallen hero is
// drawn from the dying body), and one track per action from its ticks.
func modBodyAnim(b mod.BodySheet) data.UnitAnim {
	c := data.UnitClass{
		MoveBeginPhases: 0, MovePhases: int32(b.Move.Frames),
		AttackPhases: int32(b.Attack.Frames), IdlePhases: int32(b.Idle.Frames),
		DyingPhases: 0, BonePhases: 0,
	}
	if b.Directions == 5 {
		c.Flip = 1
	}
	track := func(a mod.BodyAction) (times, frames []int32) {
		for i, t := range a.Ticks {
			times = append(times, int32(t))
			frames = append(frames, int32(i))
		}
		return times, frames
	}
	c.MoveAnimTime, c.MoveAnimFrame = track(b.Move)
	c.AttackAnimTime, c.AttackAnimFrame = track(b.Attack)
	c.IdleAnimTime, c.IdleAnimFrame = track(b.Idle)
	return c.Anim()
}

// bodySheetFacts are what a PNG body's sheet loses in its drawn colours:
// pixels partly transparent that are drawn opaque, and colours dropped to
// fit 256.
type bodySheetFacts struct {
	SemiAlpha int
	Colours   int
	Dropped   uint8
}

// cutBodySheet cuts img into the body's frames in sheet order: the standing
// row, then for move, attack and idle one row per direction. Every frame the
// descriptor addresses must lie inside the picture and hold a visible pixel;
// the refusal names the first that does not. It answers the facts of the
// sheet's colours beside the frames.
func cutBodySheet(img image.Image, b mod.BodySheet) ([]*terrain.StaticFrame, bodySheetFacts, error) {
	type cell struct {
		what     string
		col, row int
	}
	var cells []cell
	for i := 0; i < b.StandingFrames(); i++ {
		cells = append(cells, cell{fmt.Sprintf("standing frame %d", i), i, 0})
	}
	row := 1
	for _, a := range []struct {
		name string
		n    int
	}{{"move", b.Move.Frames}, {"attack", b.Attack.Frames}, {"idle", b.Idle.Frames}} {
		if a.n == 0 {
			continue
		}
		for d := 0; d < b.Directions; d++ {
			for j := 0; j < a.n; j++ {
				cells = append(cells, cell{fmt.Sprintf("%s direction %d frame %d", a.name, d, j), j, row})
			}
			row++
		}
	}
	bounds := img.Bounds()
	rgba := make([][]color.NRGBA, len(cells))
	var facts bodySheetFacts
	for i, c := range cells {
		r := image.Rect(c.col*b.Width, c.row*b.Height, (c.col+1)*b.Width, (c.row+1)*b.Height).Add(bounds.Min)
		if !r.In(bounds) {
			return nil, facts, fmt.Errorf("the %dx%d picture does not cover %s (the cell at column %d, row %d of %dx%d frames)",
				bounds.Dx(), bounds.Dy(), c.what, c.col, c.row, b.Width, b.Height)
		}
		px := make([]color.NRGBA, 0, b.Width*b.Height)
		visible := false
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				p := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				visible = visible || p.A != 0
				if p.A != 0 && p.A != 0xff {
					facts.SemiAlpha++
				}
				px = append(px, p)
			}
		}
		if !visible {
			return nil, facts, fmt.Errorf("%s (the cell at column %d, row %d) holds no visible pixel", c.what, c.col, c.row)
		}
		rgba[i] = px
	}
	palette, index, colours, dropped := bodyPalette(rgba)
	facts.Colours, facts.Dropped = colours, dropped
	out := make([]*terrain.StaticFrame, len(cells))
	for i, px := range rgba {
		f := &terrain.StaticFrame{Width: b.Width, Height: b.Height, Palette: palette,
			Pixels: make([]terrain.StaticPixel, len(px))}
		for k, p := range px {
			if p.A != 0 {
				f.Pixels[k] = terrain.StaticPixel{Index: index(p), Opaque: true}
			}
		}
		out[i] = f
	}
	return out, facts, nil
}

// bodyPalette is one palette for every frame of a sheet: each colour a visible
// pixel holds, with the low bits of each channel dropped until 256 entries
// hold them all, in ascending colour order. A pixel with no alpha is not
// drawn; every other pixel is drawn opaque. It answers also the exact colour
// count and the low bits dropped.
func bodyPalette(frames [][]color.NRGBA) ([256]color.RGBA, func(color.NRGBA) uint8, int, uint8) {
	var keys [][3]uint8
	var mask uint8
	colours := 0
	dropped := uint8(0)
	for drop := 0; drop <= 8; drop++ {
		mask = uint8(0xff) << drop
		seen := map[[3]uint8]bool{}
		keys = keys[:0]
		for _, px := range frames {
			for _, p := range px {
				k := [3]uint8{p.R & mask, p.G & mask, p.B & mask}
				if p.A != 0 && !seen[k] {
					seen[k] = true
					keys = append(keys, k)
				}
			}
		}
		if drop == 0 {
			colours = len(keys)
		}
		if len(keys) <= 256 {
			dropped = uint8(drop)
			break
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		if a[1] != b[1] {
			return a[1] < b[1]
		}
		return a[2] < b[2]
	})
	var palette [256]color.RGBA
	at := make(map[[3]uint8]uint8, len(keys))
	for i, k := range keys {
		palette[i] = color.RGBA{R: k[0], G: k[1], B: k[2], A: 0xff}
		at[k] = uint8(i)
	}
	return palette, func(p color.NRGBA) uint8 { return at[[3]uint8{p.R & mask, p.G & mask, p.B & mask}] }, colours, dropped
}
