package mod

import (
	"regexp"
)

var bodyNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// Bounds of a body sheet's geometry.
const (
	maxBodyFrameSide = 512
	maxBodyFrames    = 64
	maxBodyTicks     = 255
	maxWeaponRow     = 31
)

// MaxWeaponRow is the last weapon row a weapon body may name.
const MaxWeaponRow = maxWeaponRow

// ValidBodyName reports whether name is a body name: 1 to 32 of a-z, 0-9 and
// _, starting with a letter.
func ValidBodyName(name string) bool { return bodyNamePattern.MatchString(name) }

// WeaponBody chooses the body one weapon is drawn with. Weapon is the row's
// name in the weapon table, Row the row itself; a mapping gives one or both.
// Body is a body the install ships or one a loaded mod's BodiesFile supplies.
type WeaponBody struct {
	Mod  string
	File string
	Line int

	Weapon     string
	WeaponLine int
	Row        int
	RowLine    int
	Body       string
	BodyLine   int
}

// BodyAction is one animated action of a body sheet: frames per direction and
// how many ticks each frame is held.
type BodyAction struct {
	Frames int
	Ticks  []int
	Line   int
}

// BodySheet is a body a mod supplies: a PNG sheet for each of the two body
// directories and the geometry both share. The sheet is a grid of frame cells:
// row 0 holds the standing frames (16 at 8 directions, 9 at 5), then one row
// per direction for each of move, attack and idle, in that order, each row
// holding that action's frames.
type BodySheet struct {
	Mod  string
	File string
	Line int
	// Dir is the mod's folder or RES file, set by the loader that read the file.
	Dir string

	Name     string
	NameLine int
	// Heroes and HeroesLight are the sheets for the heroes and heroes_l
	// directories, relative to the mod folder.
	Heroes          string
	HeroesLine      int
	HeroesLight     string
	HeroesLightLine int

	Width, Height    int
	FrameLine        int
	OriginX, OriginY int
	OriginLine       int
	// Directions is 8, or 5 with directions 5 to 7 drawn mirrored.
	Directions     int
	DirectionsLine int

	Move, Attack, Idle BodyAction

	// Class are the units.reg keys a .256 body states its geometry,
	// selection and animation with; ClassLine is the line that sets class.
	Class     []CreatureClassKey
	ClassLine int

	WeaponLast bool
	// Selection is the selection box in canvas pixels; HasSelection is false
	// when the sheet keeps the box of the class an unknown body falls back on.
	Selection     [4]int
	HasSelection  bool
	SelectionLine int

	// Off switches the body an earlier mod supplies off; OffLine is the
	// line that sets off, 0 when the table does not.
	Off     bool
	OffLine int
}

// StandingFrames is how many standing frames the sheet's row 0 holds.
func (b BodySheet) StandingFrames() int {
	if b.Directions == 5 {
		return 9
	}
	return 16
}

// Is256 reports whether the body's sheets are .256 sheets, by the extension
// of its heroes sheet.
func (b BodySheet) Is256() bool {
	return NamesSheet256(b.Heroes)
}

// BodyData is the weapon mappings and body sheets the mods of a set declare,
// in load order, with the load order the mods state.
type BodyData struct {
	Weapons []WeaponBody
	Bodies  []BodySheet
	Order   Precedence
}

// bodySheetField is the one field a body sheet record sets: a sheet is
// replaced whole, since its geometry is read against its own pictures.
const bodySheetField = "sheet"

// MergeBodySheets merges the mods' body sheet records, in load order, over
// layer 0, which holds no sheet: a record adds the body its name names, a
// later mod's record of that name replaces the whole sheet when load-after
// orders it after the earlier one, and off = true switches the body off.
// It answers the bodies in the order they were first supplied and the
// sheets a later mod replaced.
func MergeBodySheets(d BodyData) ([]BodySheet, []Override, error) {
	patches := make([]Patch[string, BodySheet], 0, len(d.Bodies))
	for _, b := range d.Bodies {
		p := Patch[string, BodySheet]{Source: Source{Mod: b.Mod, File: b.File, Line: b.Line}, Key: b.Name, Off: b.Off}
		if !b.Off {
			p.Fields = append(p.Fields, PatchField{Name: bodySheetField, Line: b.Line})
			sheet := b
			p.Apply = func(r *BodySheet) { *r = sheet; r.OffLine = 0 }
		}
		if b.OffLine != 0 {
			p.Fields = append(p.Fields, PatchField{Name: OffField, Line: b.OffLine})
		}
		patches = append(patches, p)
	}
	l, err := Merge("body", nil, func(b BodySheet) string { return b.Name }, patches, d.Order, nil)
	if err != nil {
		return nil, nil, err
	}
	return l.Records, l.Overrides, nil
}

// Empty reports that no mod maps a weapon or supplies a body.
func (d BodyData) Empty() bool { return len(d.Weapons) == 0 && len(d.Bodies) == 0 }

// ParseWeaponBodies reads the weapon bodies file (WeaponBodiesFiles) of the mod id: [[weapon]]
// tables with weapon and/or row, and body. A refusal names the file and line.
func ParseWeaponBodies(id, file string, data []byte) ([]WeaponBody, error) {
	tables, err := parseTOMLWith(data, tomlOptions{arrays: true})
	if err != nil {
		return nil, fileError(file, err)
	}
	bad := func(line int, id, format string, args ...any) error {
		return badAt(file, line, id, format, args...)
	}
	if len(tables[0].pairs) != 0 {
		p := tables[0].pairs[0]
		return nil, bad(p.line, "bod.isoutsideaweapon", "%s is outside a [[weapon]] table", p.key)
	}
	var out []WeaponBody
	for _, t := range tables[1:] {
		if t.name != "weapon" || !t.array {
			return nil, bad(t.line, "bod.unknowntablethisfile", "unknown table %q (this file holds [[weapon]])", t.name)
		}
		w := WeaponBody{Mod: id, File: file, Line: t.line}
		for _, p := range t.pairs {
			var err error
			switch p.key {
			case "weapon":
				w.WeaponLine = p.line
				if p.val.kind != tomlString || p.val.str == "" {
					err = bad(p.line, "bod.weaponmustbethe", "weapon must be the name of a weapon table row, as a string")
				}
				w.Weapon = p.val.str
			case "row":
				w.RowLine = p.line
				if p.val.kind != tomlInt {
					err = bad(p.line, "bod.rowmustbean", "row must be an integer, not %s", p.val.kind)
				} else if p.val.num < 1 || p.val.num > maxWeaponRow {
					err = bad(p.line, "bod.rowisaweapon", "row is %d; a weapon row is 1 to %d", p.val.num, maxWeaponRow)
				}
				w.Row = int(p.val.num)
			case "body":
				w.BodyLine = p.line
				if p.val.kind != tomlString {
					err = bad(p.line, "bod.bodymustbea", "body must be a string, not %s", p.val.kind)
				} else if w.Body = p.val.str; !bodyNamePattern.MatchString(w.Body) {
					err = bad(p.line, "bod.bodyisnota", "body %q is not a body name: 1 to 32 of a-z, 0-9 and '_', starting with a letter", w.Body)
				}
			default:
				err = bad(p.line, "bod.unknownkeyinweapon", "unknown key %q in [[weapon]]", p.key)
			}
			if err != nil {
				return nil, err
			}
		}
		if w.Weapon == "" && w.Row == 0 {
			return nil, bad(t.line, "bod.weaponnamesnoweapon", "[[weapon]] names no weapon: give weapon, row or both")
		}
		if w.BodyLine == 0 {
			return nil, bad(t.line, "bod.weaponhasnobody", "[[weapon]] has no body")
		}
		out = append(out, w)
	}
	return out, nil
}

// ParseBodies reads data/bodies.toml of the mod id: [[body]] tables. A table
// that switches a body off holds name and off = true only. A refusal names
// the file and line. Whether the sheets exist and cover every frame is
// decided where the pictures are read.
func ParseBodies(id, file string, data []byte) ([]BodySheet, error) {
	tables, err := parseTOMLWith(data, tomlOptions{arrays: true})
	if err != nil {
		return nil, fileError(file, err)
	}
	bad := func(line int, id, format string, args ...any) error {
		return badAt(file, line, id, format, args...)
	}
	if len(tables[0].pairs) != 0 {
		p := tables[0].pairs[0]
		return nil, bad(p.line, "bod.isoutsideabody", "%s is outside a [[body]] table", p.key)
	}
	var out []BodySheet
	names := map[string]int{}
	for _, t := range tables[1:] {
		if t.name != "body" || !t.array {
			return nil, bad(t.line, "bod.unknowntablethisfile2", "unknown table %q (this file holds [[body]])", t.name)
		}
		b := BodySheet{Mod: id, File: file, Line: t.line}
		have := map[string]int{}
		for _, p := range t.pairs {
			have[p.key] = p.line
			ints := func(n int, what string) ([]int, error) {
				if p.val.kind != tomlArray || len(p.val.list) != n {
					return nil, bad(p.line, "bod.mustbeanarray", "%s must be an array of %d integers", p.key, n)
				}
				out := make([]int, n)
				for i, v := range p.val.list {
					if v.kind != tomlInt || v.num < 0 || v.num > maxBodyFrameSide {
						return nil, bad(p.line, "bod.mustholdofto", "%s must hold %s of 0 to %d", p.key, what, maxBodyFrameSide)
					}
					out[i] = int(v.num)
				}
				return out, nil
			}
			var err error
			switch p.key {
			case "name":
				b.NameLine = p.line
				if p.val.kind != tomlString {
					err = bad(p.line, "bod.namemustbea", "name must be a string, not %s", p.val.kind)
				} else if b.Name = p.val.str; !bodyNamePattern.MatchString(b.Name) {
					err = bad(p.line, "bod.nameisnota", "name %q is not a body name: 1 to 32 of a-z, 0-9 and '_', starting with a letter", b.Name)
				}
			case "heroes", "heroes_l":
				path := p.val.str
				if p.val.kind != tomlString {
					err = bad(p.line, "muststr", "%s must be a string, not %s", p.key, p.val.kind)
				} else {
					_, err = BodySheetPicture.Check(file, p.line, p.key, path)
				}
				if p.key == "heroes" {
					b.Heroes, b.HeroesLine = path, p.line
				} else {
					b.HeroesLight, b.HeroesLightLine = path, p.line
				}
			case "class":
				b.ClassLine = p.line
				b.Class, err = parseClassKeys(file, p)
			case "frame":
				b.FrameLine = p.line
				var v []int
				if v, err = ints(2, "a width and a height"); err == nil {
					b.Width, b.Height = v[0], v[1]
					if b.Width < 1 || b.Height < 1 {
						err = bad(p.line, "bod.frameisxeach", "frame is %dx%d; each side is 1 to %d pixels", b.Width, b.Height, maxBodyFrameSide)
					}
				}
			case "origin":
				b.OriginLine = p.line
				var v []int
				if v, err = ints(2, "an x and a y"); err == nil {
					b.OriginX, b.OriginY = v[0], v[1]
				}
			case "directions":
				b.DirectionsLine = p.line
				if p.val.kind != tomlInt || p.val.num != 8 && p.val.num != 5 {
					err = bad(p.line, "bod.directionsmustbeor", "directions must be 8, or 5 with directions 5 to 7 drawn mirrored")
				}
				b.Directions = int(p.val.num)
			case "move":
				b.Move, err = bodyAction(file, p, 1)
			case "attack":
				b.Attack, err = bodyAction(file, p, 1)
			case "idle":
				b.Idle, err = bodyAction(file, p, 0)
			case "weapon-last":
				if p.val.kind != tomlBool {
					err = bad(p.line, "bod.weaponlastmustbe", "weapon-last must be true or false, not %s", p.val.kind)
				}
				b.WeaponLast = p.val.flag
			case "selection":
				b.SelectionLine = p.line
				var v []int
				if v, err = ints(4, "x1, y1, x2 and y2"); err == nil {
					copy(b.Selection[:], v)
					b.HasSelection = true
				}
			case OffField:
				b.OffLine = p.line
				if p.val.kind != tomlBool {
					err = bad(p.line, "bod.offmustbetrue", "off must be true or false, not %s", p.val.kind)
				}
				b.Off = p.val.flag
			default:
				err = bad(p.line, "bod.unknownkeyinbody", "unknown key %q in [[body]]", p.key)
			}
			if err != nil {
				return nil, err
			}
		}
		if b.Off {
			if _, ok := have["name"]; !ok {
				return nil, bad(t.line, "bod.bodyhasnoname", "[[body]] has no name")
			}
			if len(t.pairs) > 2 {
				return nil, bad(t.line, "bod.bodyswitchesthebody", "[[body]] %q switches the body off and sets other keys; off = true stands alone with name", b.Name)
			}
			if first, dup := names[b.Name]; dup {
				return nil, bad(t.line, "bod.bodyisalreadysupplied", "body %q is already supplied at line %d", b.Name, first)
			}
			names[b.Name] = t.line
			out = append(out, b)
			continue
		}
		for _, need := range []string{"name", "heroes", "heroes_l"} {
			if _, ok := have[need]; !ok {
				return nil, bad(t.line, "bod.bodyhasno", "[[body]] has no %s", need)
			}
		}
		if b.Is256() != NamesSheet256(b.HeroesLight) {
			return nil, bad(b.HeroesLightLine, "bod.heroesmustbeboth", "heroes and heroes_l must both be PNG pictures or both be %s sheets", Sheet256Ext)
		}
		if b.Is256() {
			for _, key := range []string{"frame", "origin", "directions", "move", "attack", "idle", "selection"} {
				if line, ok := have[key]; ok {
					return nil, bad(line, "bod.pngkeyonlyforpng", "%s is only for a PNG body; a %s body states its layout with class", key, Sheet256Ext)
				}
			}
			if _, ok := have["class"]; !ok {
				return nil, bad(t.line, "bod.bodyhasno", "[[body]] has no %s", "class")
			}
		} else {
			if line, ok := have["class"]; ok {
				return nil, bad(line, "bod.classonlyfor256", "class is only for a %s body; a PNG body states its layout with frame, origin, directions and its actions", Sheet256Ext)
			}
			for _, need := range []string{"frame", "origin", "directions", "move", "attack"} {
				if _, ok := have[need]; !ok {
					return nil, bad(t.line, "bod.bodyhasno", "[[body]] has no %s", need)
				}
			}
			if b.OriginX >= b.Width || b.OriginY >= b.Height {
				return nil, bad(b.OriginLine, "bod.originisoutsidethe", "origin (%d, %d) is outside the %dx%d frame", b.OriginX, b.OriginY, b.Width, b.Height)
			}
			if b.HasSelection {
				s := b.Selection
				if s[0] > s[2] || s[1] > s[3] || s[2] > b.Width || s[3] > b.Height {
					return nil, bad(b.SelectionLine, "bod.selectionisnota", "selection %v is not a box inside the %dx%d frame", s, b.Width, b.Height)
				}
			}
		}
		if first, dup := names[b.Name]; dup {
			return nil, bad(t.line, "bod.bodyisalreadysupplied", "body %q is already supplied at line %d", b.Name, first)
		}
		names[b.Name] = t.line
		out = append(out, b)
	}
	return out, nil
}

// bodyAction reads one action: { frames = n, ticks = t } where ticks is one
// count for every frame or an array of one count per frame.
func bodyAction(file string, p tomlPair, minFrames int) (BodyAction, error) {
	bad := func(id, format string, args ...any) error {
		return badAt(file, p.line, id, format, args...)
	}
	a := BodyAction{Line: p.line}
	if p.val.kind != tomlInline {
		return a, bad("bod.mustbeaninline", "%s must be an inline table { frames = n, ticks = t }", p.key)
	}
	var ticks *tomlValue
	for i, q := range p.val.tbl {
		switch q.key {
		case "frames":
			if q.val.kind != tomlInt || q.val.num < int64(minFrames) || q.val.num > maxBodyFrames {
				return a, bad("bod.framesmustbean", "%s.frames must be an integer of %d to %d", p.key, minFrames, maxBodyFrames)
			}
			a.Frames = int(q.val.num)
		case "ticks":
			ticks = &p.val.tbl[i].val
		default:
			return a, bad("bod.unknownkeyin", "unknown key %q in %s", q.key, p.key)
		}
	}
	if a.Frames < minFrames {
		return a, bad("bod.hasnoframes", "%s has no frames", p.key)
	}
	if ticks == nil {
		return a, bad("bod.hasnoticks", "%s has no ticks", p.key)
	}
	tick := func(v tomlValue) (int, error) {
		if v.kind != tomlInt || v.num < 1 || v.num > maxBodyTicks {
			return 0, bad("bod.ticksmustholdintegers", "%s.ticks must hold integers of 1 to %d", p.key, maxBodyTicks)
		}
		return int(v.num), nil
	}
	switch ticks.kind {
	case tomlInt:
		n, err := tick(*ticks)
		if err != nil {
			return a, err
		}
		for i := 0; i < a.Frames; i++ {
			a.Ticks = append(a.Ticks, n)
		}
	case tomlArray:
		if len(ticks.list) != a.Frames {
			return a, bad("bod.ticksholdscountsfor", "%s.ticks holds %d counts for %d frames", p.key, len(ticks.list), a.Frames)
		}
		for _, v := range ticks.list {
			n, err := tick(v)
			if err != nil {
				return a, err
			}
			a.Ticks = append(a.Ticks, n)
		}
	default:
		return a, bad("bod.ticksmustbean", "%s.ticks must be an integer or an array of integers", p.key)
	}
	return a, nil
}
