package mod

import (
	"slices"
	"strconv"
)

// Bounds of a body sheet's geometry.
const (
	maxBodyFrameSide = 512
	maxBodyFrames    = 64
	maxBodyTicks     = 255
	maxWeaponRow     = 31
)

// MaxWeaponRow is the last weapon row a weapon body may name.
const MaxWeaponRow = maxWeaponRow

// WeaponBody chooses the body one weapon is drawn with. Weapon is the row's
// name in the weapon table, Row the row itself; a mapping gives one or both.
// Body is a body the install ships or one a loaded mod's BodiesFile supplies.
type WeaponBody struct {
	RowHead

	Weapon string
	Row    int
	Body   string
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
	RowHead

	Name string
	// Heroes and HeroesLight are the sheets for the heroes and heroes_l
	// directories, relative to the mod folder.
	Heroes      string
	HeroesLight string

	Width, Height    int
	OriginX, OriginY int
	// Directions is 8, or 5 with directions 5 to 7 drawn mirrored.
	Directions int

	Move, Attack, Idle BodyAction

	// Class are the units.reg keys a .256 body states its geometry,
	// selection and animation with.
	Class []CreatureClassKey

	WeaponLast bool
	// Selection is the selection box in canvas pixels; HasSelection is false
	// when the sheet keeps the box of the class an unknown body falls back on.
	Selection    [4]int
	HasSelection bool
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
			p.Apply = func(r *BodySheet) { *r = b }
		}
		if b.sets(OffField) {
			p.Fields = append(p.Fields, PatchField{Name: OffField, Line: b.FieldLine(OffField)})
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

// weaponKind is the weapon bodies kind: [[weapon]] rows. Two rows may name one
// weapon, which the game judges against its table, so a row's line names it.
var weaponKind = rowKind[int, WeaponBody]{
	table:  "weapon",
	id:     func(w WeaponBody) int { return w.Line },
	head:   func(w *WeaponBody) *RowHead { return &w.RowHead },
	rows:   func(d *Data) *[]WeaponBody { return &d.Bodies.Weapons },
	whole:  true,
	byLine: true,
	fields: []kindField[WeaponBody]{
		textField("weapon", func(w *WeaponBody) *string { return &w.Weapon }),
		boundField("row", 1, maxWeaponRow, func(w *WeaponBody) *int { return &w.Row }, "bod.rowisaweapon", "row is %d; a weapon row is %d to %d"),
		needed(nameField("body", func(w *WeaponBody) *string { return &w.Body })),
	},
	row: func(w *WeaponBody, _ []WeaponBody) error {
		if w.Weapon == "" && w.Row == 0 {
			return w.bad("", "bod.weaponnamesnoweapon", "[[weapon]] names no weapon: give weapon, row or both")
		}
		return nil
	},
}

// ParseWeaponBodies reads the weapon bodies file (WeaponBodiesFiles) of the
// mod id.
func ParseWeaponBodies(id, file string, data []byte) ([]WeaponBody, error) {
	return weaponKind.parse(id, file, data)
}

// bodyGridKeys are the keys only a PNG body states, the first five of them
// always.
var bodyGridKeys = []string{"frame", "origin", "directions", "move", "attack", "idle", "selection"}

// bodyKind is the body sheets kind: [[body]] rows named by name. A row that
// switches a body off holds name and off alone. Whether the sheets exist and
// cover every frame is decided where the pictures are read.
var bodyKind = rowKind[string, BodySheet]{
	table:  "body",
	id:     func(b BodySheet) string { return b.Name },
	head:   func(b *BodySheet) *RowHead { return &b.RowHead },
	rows:   func(d *Data) *[]BodySheet { return &d.Bodies.Bodies },
	whole:  true,
	byLine: true,
	fields: []kindField[BodySheet]{
		named(nameField("name", func(b *BodySheet) *string { return &b.Name })),
		sheetPath("heroes", func(b *BodySheet) *string { return &b.Heroes }),
		sheetPath("heroes_l", func(b *BodySheet) *string { return &b.HeroesLight }),
		writtenWhen(classField(func(b *BodySheet) *[]CreatureClassKey { return &b.Class }), BodySheet.Is256),
		writtenWhen(judged(sheetNumbers("frame", "a width and a height", func(b *BodySheet) []*int { return []*int{&b.Width, &b.Height} }),
			func(v rowValue, b *BodySheet) error {
				if b.Width < 1 || b.Height < 1 {
					return v.bad("bod.frameisxeach", "frame is %dx%d; each side is 1 to %d pixels", b.Width, b.Height, maxBodyFrameSide)
				}
				return nil
			}), BodySheet.grid),
		writtenWhen(sheetNumbers("origin", "an x and a y", func(b *BodySheet) []*int { return []*int{&b.OriginX, &b.OriginY} }), BodySheet.grid),
		writtenWhen(kindField[BodySheet]{name: "directions",
			read: func(v rowValue, b *BodySheet) error {
				if v.val.kind != tomlInt || v.val.num != 8 && v.val.num != 5 {
					return v.bad("bod.directionsmustbeor", "directions must be 8, or 5 with directions 5 to 7 drawn mirrored")
				}
				b.Directions = int(v.val.num)
				return nil
			},
			write: func(b BodySheet) (string, error) { return strconv.Itoa(b.Directions), nil }}, BodySheet.grid),
		writtenWhen(actionField("move", 1, func(b *BodySheet) *BodyAction { return &b.Move }), BodySheet.grid),
		writtenWhen(actionField("attack", 1, func(b *BodySheet) *BodyAction { return &b.Attack }), BodySheet.grid),
		writtenWhen(actionField("idle", 0, func(b *BodySheet) *BodyAction { return &b.Idle }), func(b BodySheet) bool {
			return b.grid() && (b.Idle.Frames > 0 || b.Idle.Line != 0)
		}),
		flagField("weapon-last", func(b *BodySheet) *bool { return &b.WeaponLast }),
		writtenWhen(judged(sheetNumbers("selection", "x1, y1, x2 and y2", func(b *BodySheet) []*int {
			return []*int{&b.Selection[0], &b.Selection[1], &b.Selection[2], &b.Selection[3]}
		}), func(_ rowValue, b *BodySheet) error { b.HasSelection = true; return nil }), func(b BodySheet) bool { return b.HasSelection }),
		flagField(OffField, func(b *BodySheet) *bool { return &b.Off }),
	},
	row: func(b *BodySheet, _ []BodySheet) error { return b.judge() },
}

// grid reports that the sheet states the frame grid of a PNG body.
func (b BodySheet) grid() bool { return !b.Off && !b.Is256() }

// judge refuses a sheet whose keys do not go together.
func (b BodySheet) judge() error {
	need := func(keys ...string) error {
		for _, key := range keys {
			if !b.sets(key) {
				return b.bad("", "nofield", "[[%s]] has no %s", "body", key)
			}
		}
		return nil
	}
	if b.Off {
		if len(b.Fields) > 2 {
			return b.bad("", "bod.bodyswitchesthebody", "[[body]] %q switches the body off and sets other keys; off = true stands alone with name", b.Name)
		}
		return nil
	}
	if err := need("heroes", "heroes_l"); err != nil {
		return err
	}
	switch {
	case b.Is256() != NamesSheet256(b.HeroesLight):
		return b.bad("heroes_l", "bod.heroesmustbeboth", "heroes and heroes_l must both be PNG pictures or both be %s sheets", Sheet256Ext)
	case b.Is256():
		if i := slices.IndexFunc(bodyGridKeys, b.sets); i >= 0 {
			return b.bad(bodyGridKeys[i], "bod.pngkeyonlyforpng", "%s is only for a PNG body; a %s body states its layout with class", bodyGridKeys[i], Sheet256Ext)
		}
		return need("class")
	case b.sets("class"):
		return b.bad("class", "bod.classonlyfor256", "class is only for a %s body; a PNG body states its layout with frame, origin, directions and its actions", Sheet256Ext)
	}
	if err := need(bodyGridKeys[:5]...); err != nil {
		return err
	}
	if b.OriginX >= b.Width || b.OriginY >= b.Height {
		return b.bad("origin", "bod.originisoutsidethe", "origin (%d, %d) is outside the %dx%d frame", b.OriginX, b.OriginY, b.Width, b.Height)
	}
	if s := b.Selection; b.HasSelection && (s[0] > s[2] || s[1] > s[3] || s[2] > b.Width || s[3] > b.Height) {
		return b.bad("selection", "bod.selectionisnota", "selection %v is not a box inside the %dx%d frame", s, b.Width, b.Height)
	}
	return nil
}

// sheetPath is a key that names one of a body's sheets.
func sheetPath(name string, at func(*BodySheet) *string) kindField[BodySheet] {
	return judged(textField(name, at), func(v rowValue, b *BodySheet) error {
		_, err := BodySheetPicture.Check(v.file, v.line, v.key, *at(b))
		return err
	})
}

// sheetNumbers is a key that holds a list of pixel counts, one per number of
// at; what says which they are.
func sheetNumbers(name, what string, at func(*BodySheet) []*int) kindField[BodySheet] {
	return kindField[BodySheet]{name: name,
		read: func(v rowValue, b *BodySheet) error {
			to := at(b)
			if v.val.kind != tomlArray || len(v.val.list) != len(to) {
				return v.bad("bod.mustbeanarray", "%s must be an array of %d integers", v.key, len(to))
			}
			for i, n := range v.val.list {
				if n.kind != tomlInt || n.num < 0 || n.num > maxBodyFrameSide {
					return v.bad("bod.mustholdofto", "%s must hold %s of 0 to %d", v.key, what, maxBodyFrameSide)
				}
				*to[i] = int(n.num)
			}
			return nil
		},
		write: func(b BodySheet) (string, error) {
			var list []int32
			for _, n := range at(&b) {
				list = append(list, int32(*n))
			}
			return intsValue(list), nil
		}}
}

// actionField is a key that holds one action of at least minFrames frames.
func actionField(name string, minFrames int, at func(*BodySheet) *BodyAction) kindField[BodySheet] {
	return kindField[BodySheet]{name: name,
		read:  func(v rowValue, b *BodySheet) (err error) { *at(b), err = bodyAction(v, minFrames); return err },
		write: func(b BodySheet) (string, error) { return bodyActionValue(*at(&b)), nil }}
}

// ParseBodies reads data/bodies.toml of the mod id.
func ParseBodies(id, file string, data []byte) ([]BodySheet, error) {
	return bodyKind.parse(id, file, data)
}

// bodyAction reads one action: { frames = n, ticks = t } where ticks is one
// count for every frame or an array of one count per frame.
func bodyAction(p rowValue, minFrames int) (BodyAction, error) {
	bad := p.bad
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
