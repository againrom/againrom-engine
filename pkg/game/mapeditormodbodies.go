package game

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"image"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// bodiesAssets is the folder of the mod's body sheets under assets.
const bodiesAssets = "bodies"

// The bodies page's adders: a body from a picture, and a body for a weapon.
const (
	bodiesAddKey    = "newbody"
	bodiesWeaponKey = "newweapon"
)

// bodiesLook is what the bodies page reads of the install once: its body
// list, the bodies the game draws with under both directories and the
// registry class a new body starts from.
type bodiesLook struct {
	list     data.BodyList
	game     []data.HeroBody
	class    *terrain.UnitClass
	problems map[string]string
}

// bodiesLook reads the install's body list and unit class on first ask;
// without an install the parts are empty.
func (x *MapInspector) bodiesLook() *bodiesLook {
	if x.bodyArt != nil {
		return x.bodyArt
	}
	look := &bodiesLook{problems: map[string]string{}}
	x.bodyArt = look
	if x.units != nil {
		look.class = x.units.Classes[data.HeroUnmatchedClass]
	}
	if a := x.archives; a != nil {
		src := a.artSource()
		if list, ok := ReadBodyList(src); ok {
			look.list = list
			for i := 0; i < list.Len(); i++ {
				b := list.Entry(i)
				if b == "" || strings.HasSuffix(string(b), string(data.HeroShieldSuffix)) || slices.Contains(look.game, b) || !shippedBodyInBoth(src, b) {
					continue
				}
				look.game = append(look.game, b)
			}
		}
	}
	return look
}

// starter is the body a new sheet starts from: the geometry and timing of
// the game's own fighter body where the install gives one.
func (l *bodiesLook) starter() mod.BodySheet {
	action := func(frames, ticks int) mod.BodyAction {
		a := mod.BodyAction{Frames: frames}
		for range frames {
			a.Ticks = append(a.Ticks, ticks)
		}
		return a
	}
	b := mod.BodySheet{Width: 64, Height: 80, OriginX: 32, OriginY: 70, Directions: 8, Move: action(6, 2), Attack: action(5, 2)}
	c := l.class
	if c == nil {
		return b
	}
	if c.Width > 0 && c.Height > 0 && c.Width <= 512 && c.Height <= 512 && c.CenterX >= 0 && c.CenterX < c.Width && c.CenterY >= 0 && c.CenterY < c.Height {
		b.Width, b.Height, b.OriginX, b.OriginY = c.Width, c.Height, c.CenterX, c.CenterY
	}
	if c.Anim.D == 5 {
		b.Directions = 5
	}
	each := func(frames int, track []int) (int, int) {
		if frames < 1 || frames > 64 {
			return 0, 0
		}
		return frames, max(1, min(255, len(track)/frames))
	}
	if n, t := each(c.Anim.MoveSlot-c.Anim.MoveWind, c.Anim.MoveTrack); n > 0 {
		b.Move = action(n, t)
	}
	if n, t := each(c.Anim.AttackSlot, c.Anim.AttackTrack); n > 0 {
		b.Attack = action(n, t)
	}
	if n, t := each(c.Anim.IdleSlot, c.Anim.IdleTrack); n > 0 {
		b.Idle = action(n, t)
	}
	return b
}

var bodyClassKeys = []string{
	"Width", "Height", "CenterX", "CenterY", "Flip",
	"MoveBeginPhases", "MovePhases", "MoveAnimTime", "MoveAnimFrame",
	"AttackPhases", "AttackAnimTime", "AttackAnimFrame", "AttackDelay",
	"IdlePhases", "IdleAnimTime", "IdleAnimFrame",
	"DyingPhases", "BonePhases",
	"SelectionX1", "SelectionY1", "SelectionX2", "SelectionY2",
	"TileSize", "Z",
	"Projectile", "ShootDelay", "ShootOffset",
}

func bodyClassFieldKeys(class []mod.CreatureClassKey) []string {
	out := slices.Clone(bodyClassKeys)
	for _, k := range data.UnitClassKeys() {
		if !modCreatureClassOwn[k] && data.UnitClassKeyKind(k) != "str" && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	for _, kv := range class {
		if !slices.Contains(out, kv.Name) {
			out = append(out, kv.Name)
		}
	}
	return out
}

func bodyClassKeyText(class []mod.CreatureClassKey, name string) string {
	for _, kv := range class {
		if kv.Name != name {
			continue
		}
		if !kv.Array {
			return strconv.FormatInt(int64(kv.Int), 10)
		}
		parts := make([]string, len(kv.Ints))
		for i, v := range kv.Ints {
			parts[i] = strconv.FormatInt(int64(v), 10)
		}
		return strings.Join(parts, ", ")
	}
	return ""
}

func (l *bodiesLook) starter256() mod.BodySheet {
	b := l.starter()
	seq := func(n int) []int32 {
		out := make([]int32, n)
		for i := range out {
			out[i] = int32(i)
		}
		return out
	}
	ticks := func(a mod.BodyAction) []int32 {
		out := make([]int32, len(a.Ticks))
		for i, t := range a.Ticks {
			out[i] = int32(t)
		}
		return out
	}
	class := []mod.CreatureClassKey{
		{Name: "Width", Int: int32(b.Width)},
		{Name: "Height", Int: int32(b.Height)},
		{Name: "CenterX", Int: int32(b.OriginX)},
		{Name: "CenterY", Int: int32(b.OriginY)},
	}
	if b.Directions == 5 {
		class = append(class, mod.CreatureClassKey{Name: "Flip", Int: 1})
	}
	class = append(class,
		mod.CreatureClassKey{Name: "MovePhases", Int: int32(b.Move.Frames)},
		mod.CreatureClassKey{Name: "MoveAnimTime", Ints: ticks(b.Move), Array: true},
		mod.CreatureClassKey{Name: "MoveAnimFrame", Ints: seq(b.Move.Frames), Array: true},
		mod.CreatureClassKey{Name: "AttackPhases", Int: int32(b.Attack.Frames)},
		mod.CreatureClassKey{Name: "AttackAnimTime", Ints: ticks(b.Attack), Array: true},
		mod.CreatureClassKey{Name: "AttackAnimFrame", Ints: seq(b.Attack.Frames), Array: true},
	)
	if b.Idle.Frames > 0 {
		class = append(class,
			mod.CreatureClassKey{Name: "IdlePhases", Int: int32(b.Idle.Frames)},
			mod.CreatureClassKey{Name: "IdleAnimTime", Ints: ticks(b.Idle), Array: true},
			mod.CreatureClassKey{Name: "IdleAnimFrame", Ints: seq(b.Idle.Frames), Array: true},
		)
	}
	return mod.BodySheet{Class: class}
}

// bodyFiles are the body sheets file and the weapon bodies file the project
// d holds: the long name of the second when that is the one it holds.
func bodyFiles(d *editorModDocument) []string {
	weapons := mod.WeaponBodiesFile
	if _, short := d.Files[mod.WeaponBodiesFile]; !short {
		if _, long := d.Files[mod.WeaponBodiesLongFile]; long {
			weapons = mod.WeaponBodiesLongFile
		}
	}
	return []string{mod.BodiesFile, weapons}
}

// bodyChoices are the bodies a weapon may be drawn with: the game's, then
// the mod's, each by name; extra, a body neither holds, stands last.
func (x *MapInspector) bodyChoices(bodies []mod.BodySheet, extra string) []string {
	var out []string
	for _, b := range x.bodiesLook().game {
		out = append(out, string(b))
	}
	for _, b := range bodies {
		if !b.Off && !slices.Contains(out, b.Name) {
			out = append(out, b.Name)
		}
	}
	if extra != "" && !slices.Contains(out, extra) {
		out = append(out, extra)
	}
	return out
}

// weaponRowOf is the weapon table row w names, 0 when the table has none.
func (x *MapInspector) weaponRowOf(w mod.WeaponBody) int {
	if x.table == nil || x.table.Weapons == nil {
		return 0
	}
	row, err := modWeaponRow(x.table.Weapons, w)
	if err != nil {
		return 0
	}
	return row
}

// weaponName is the weapon table's name of row, "" when it has none.
func (x *MapInspector) weaponName(row int) string {
	if x.table == nil || x.table.Weapons == nil {
		return ""
	}
	return weaponRowName(x.table.Weapons, row)
}

// weaponShownNames are the names the install shows for its weapon rows, by
// weapon table row; the table's own names are English.
func (x *MapInspector) weaponShownNames() map[int]string {
	out := map[int]string{}
	for _, it := range x.installItems() {
		if it.table == "weapon" {
			out[it.row] = it.shown
		}
	}
	return out
}

// weaponLabel is the heading of a weapon's body in the list.
func (x *MapInspector) weaponLabel(w mod.WeaponBody, shown map[int]string) string {
	row := x.weaponRowOf(w)
	name := cmp.Or(shown[row], w.Weapon, x.weaponName(w.Row))
	if name == "" {
		name = fmt.Sprintf(x.word("editor.bodies.weapon.row"), w.Row)
	}
	return fmt.Sprintf(x.word("editor.bodies.weapon.group"), name)
}

// bodiesFreeRows are the weapon rows the game draws with a body that the
// mod's weapon bodies leave alone, ascending.
func (x *MapInspector) bodiesFreeRows(weapons []mod.WeaponBody) []int {
	look := x.bodiesLook()
	var out []int
	if x.table == nil || x.table.Weapons == nil {
		return nil
	}
	for row := 1; row < x.table.Weapons.Len() && row <= mod.MaxWeaponRow; row++ {
		if x.weaponName(row) == "" || look.list.RowEntry(row) == "" {
			continue
		}
		if !slices.ContainsFunc(weapons, func(w mod.WeaponBody) bool { return x.weaponRowOf(w) == row }) {
			out = append(out, row)
		}
	}
	return out
}

type bodyAt = recordAt[mod.BodySheet]
type weaponBodyAt = recordAt[mod.WeaponBody]

// bodiesRows is the bodies page: the button that adds a body from a picture
// and, where the game has weapons to give a body, their choice, then each
// body and each weapon's body.
var bodiesRows = pageRows{files: bodyFiles, noted: true, records: []pageRecords{
	pageOwn("editor.bodies.",
		fieldRow[mod.Data]{key: "explain", word: "help", show: (*pageAt).says},
		fieldRow[mod.Data]{key: bodiesAddKey, word: "add", show: func(at *pageAt) shown { return at.picks("png", "256") }, refusal: "editor.bodies.err.nofile", file: addBody},
		fieldRow[mod.Data]{key: bodiesWeaponKey, word: "editor.bodies.weapon.add", show: showFreeWeapons, set: giveWeaponBody}),
	&recordKind[mod.BodySheet]{pageKind: pageKind{name: "body"}, words: "editor.bodies.",
		list:  func(at *fieldAt) *[]mod.BodySheet { return &at.d.Bodies.Bodies },
		isOff: func(b *mod.BodySheet) bool { return b.Off },
		head:  func(at *bodyAt) string { return at.r.Name },
		rows: slices.Concat([]fieldRow[mod.BodySheet]{
			{key: "name", off: true, show: func(at *bodyAt) shown { return at.typed(at.r.Name) }, set: renameBody},
			{key: "off", word: "isoff", off: true, when: func(b *mod.BodySheet) bool { return b.Off }, show: (*bodyAt).says},
			bodyPicture("picture", "sheet", data.HeroDirHeroes, func(b *mod.BodySheet) *string { return &b.Heroes }),
			bodyPicture("picturelight", "sheetlight", data.HeroDirHeroesLight, func(b *mod.BodySheet) *string { return &b.HeroesLight }),
			{key: "state", show: func(at *bodyAt) shown {
				if problem := at.s.bodyProblem(at.project, *at.r); problem != "" {
					return at.line(ui.NoteWarning, fmt.Sprintf(at.label(), problem))
				}
				return nil
			}},
			{key: "class.", when: func(b *mod.BodySheet) bool { return b.Is256() }, show: showBodyClass, set: func(at *bodyAt) error {
				return editBodyClassKey(&at.r.Class, at.rest, at.value, at.gone)
			}},
			bodyFrame("width", func(b *mod.BodySheet) *int { return &b.Width }),
			bodyFrame("height", func(b *mod.BodySheet) *int { return &b.Height }),
			bodyFrame("originx", func(b *mod.BodySheet) *int { return &b.OriginX }),
			bodyFrame("originy", func(b *mod.BodySheet) *int { return &b.OriginY }),
			{key: "directions", when: bodyIsPicture, show: func(at *bodyAt) shown {
				return at.choice(int64(at.r.Directions), at.x.wordChoice(8, "editor.bodies.directions.8"), at.x.wordChoice(5, "editor.bodies.directions.5"))
			}, set: func(at *bodyAt) error {
				n, err := at.whole(5, 8, at.gone)
				if err != nil || n != 5 && n != 8 {
					return at.gone
				}
				at.r.Directions = n
				return nil
			}},
		}, bodyActions(), []fieldRow[mod.BodySheet]{
			{key: "selection", when: func(b *mod.BodySheet) bool { return bodyIsPicture(b) && b.HasSelection }, show: func(at *bodyAt) shown {
				return at.x.keptLines(at.prefix, "selection")
			}},
			{key: "weaponlast", show: func(at *bodyAt) shown {
				v := int64(1)
				if at.r.WeaponLast {
					v = 2
				}
				return at.choice(v, at.x.wordChoice(1, "editor.bodies.weaponlast.no"), at.x.wordChoice(2, "editor.bodies.weaponlast.yes"))
			}, set: func(at *bodyAt) error {
				n, err := at.whole(1, 2, at.gone)
				if err == nil {
					at.r.WeaponLast = n == 2
				}
				return err
			}},
			{key: "remove", off: true, show: (*bodyAt).action, set: removeBody},
		})},
	&recordKind[mod.WeaponBody]{pageKind: pageKind{name: "weapon"}, words: "editor.bodies.weapon.", gone: func(key string) error { return wordErr("editor.bodies.err.gone", key) },
		list: func(at *fieldAt) *[]mod.WeaponBody { return &at.d.Bodies.Weapons },
		head: func(at *weaponBodyAt) string {
			return at.x.weaponLabel(*at.r, once(&at.fieldAt, "weapons", at.x.weaponShownNames))
		},
		rows: []fieldRow[mod.WeaponBody]{
			{key: "body", show: func(at *weaponBodyAt) shown {
				names := at.x.bodyChoices(at.d.Bodies.Bodies, at.r.Body)
				f := at.choice(int64(slices.Index(names, at.r.Body) + 1))
				f[0].Strip, f[0].Icons = true, map[int64]*image.RGBA{}
				for n, name := range names {
					f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(n+1), name))
					f[0].Icons[int64(n+1)] = at.s.bodyPicture(at.project, at.d.Bodies.Bodies, name)
				}
				return f
			}, set: func(at *weaponBodyAt) error {
				names := at.x.bodyChoices(at.d.Bodies.Bodies, at.r.Body)
				n, err := at.whole(1, len(names), at.gone)
				if err == nil {
					at.r.Body = names[n-1]
				}
				return err
			}},
			{key: "remove", show: (*weaponBodyAt).action, set: removeRecord[mod.WeaponBody]},
		}},
}}

func bodyIsPicture(b *mod.BodySheet) bool { return !b.Is256() }

// bodyPicture is a sheet of a body, plain or light: a PNG picture, or a .256
// sheet, whose words are of sheet, that goes into the folder dir.
func bodyPicture(key, sheet, dir string, of func(b *mod.BodySheet) *string) fieldRow[mod.BodySheet] {
	return fieldRow[mod.BodySheet]{key: key, show: func(at *bodyAt) shown {
		if at.r.Is256() {
			at.word = "editor.bodies." + sheet
			return at.typed(*of(at.r), "256")
		}
		return at.typed(*of(at.r), "png")
	}, file: func(at *bodyAt) (pageImport, error) { return importBodyPicture(at, dir, of) }}
}

// showBodyClass are the registry keys of a body of a .256 sheet.
func showBodyClass(at *bodyAt) shown {
	var out shown
	for _, k := range bodyClassFieldKeys(at.r.Class) {
		f := workspaceText(at.key+k, k, bodyClassKeyText(at.r.Class, k))
		f.Meaning = at.x.word("editor.bodies.classint.help")
		if data.UnitClassKeyKind(k) == "array" {
			f.Meaning = at.x.word("editor.bodies.classarray.help")
		}
		out = append(out, f)
	}
	return out
}

// bodyNumber is the number typed, of lo to hi.
func bodyNumber(at *bodyAt, lo, hi int) (int, error) {
	return at.whole(lo, hi, wordErr("editor.bodies.err.number", lo, hi))
}

// bodyFrame is a size of a picture body's frame or a side of its origin,
// which lies in the frame. A selection the frame no longer holds goes.
func bodyFrame(key string, of func(b *mod.BodySheet) *int) fieldRow[mod.BodySheet] {
	return fieldRow[mod.BodySheet]{key: key, when: bodyIsPicture, show: func(at *bodyAt) shown { return withBounds(at.number(int64(*of(at.r))), 0, 512) }, set: func(at *bodyAt) error {
		n, err := bodyNumber(at, 0, 512)
		if err != nil {
			return err
		}
		b := *at.r
		*of(&b) = n
		if b.Width < 1 || b.Height < 1 || b.OriginX >= b.Width || b.OriginY >= b.Height {
			return wordErr("editor.bodies.err.frame")
		}
		if b.HasSelection && (b.Selection[2] > b.Width || b.Selection[3] > b.Height) {
			b.HasSelection, b.Selection = false, [4]int{}
		}
		*at.r = b
		return nil
	}}
}

// bodyActions are the frames of each action of a picture body and the ticks
// each is held for, then the ticks of the actions whose frames differ.
func bodyActions() []fieldRow[mod.BodySheet] {
	var out, ticks []fieldRow[mod.BodySheet]
	for _, a := range []struct {
		key   string
		least int
		of    func(b *mod.BodySheet) *mod.BodyAction
	}{{"move", 1, func(b *mod.BodySheet) *mod.BodyAction { return &b.Move }}, {"attack", 1, func(b *mod.BodySheet) *mod.BodyAction { return &b.Attack }},
		{"idle", 0, func(b *mod.BodySheet) *mod.BodyAction { return &b.Idle }}} {
		out = append(out, fieldRow[mod.BodySheet]{key: a.key + "frames", when: bodyIsPicture, show: func(at *bodyAt) shown { return withBounds(at.number(int64(a.of(at.r).Frames)), int64(a.least), 64) }, set: func(at *bodyAt) error {
			n, err := bodyNumber(at, a.least, 64)
			if err != nil {
				return err
			}
			act, held := a.of(at.r), 4
			if len(act.Ticks) > 0 {
				held = act.Ticks[len(act.Ticks)-1]
			} else if a.least == 0 {
				held = max(1, firstTick(at.r.Move))
			}
			for len(act.Ticks) < n {
				act.Ticks = append(act.Ticks, held)
			}
			act.Ticks, act.Frames = act.Ticks[:n], n
			if n == 0 {
				*act = mod.BodyAction{}
			}
			return nil
		}}, fieldRow[mod.BodySheet]{key: a.key + "time", when: bodyIsPicture, show: func(at *bodyAt) shown {
			return at.only(a.least > 0 || a.of(at.r).Frames > 0, func() shown { return withBounds(at.number(int64(firstTick(*a.of(at.r)))), 1, 255) })
		}, set: func(at *bodyAt) error {
			n, err := bodyNumber(at, 1, 255)
			for j := range a.of(at.r).Ticks {
				if err == nil {
					a.of(at.r).Ticks[j] = n
				}
			}
			return err
		}})
		ticks = append(ticks, fieldRow[mod.BodySheet]{key: a.key + "ticks", word: a.key + "time", when: bodyIsPicture, show: func(at *bodyAt) shown {
			v := frameTimes(*a.of(at.r))
			return at.only(v != "", func() shown { return at.data(v, fmt.Sprintf(at.x.word("editor.bodies.frametimes"), at.label(), v)) })
		}, set: func(at *bodyAt) error {
			parts := strings.Split(at.value, ",")
			if len(parts) != a.of(at.r).Frames {
				return at.gone
			}
			out := make([]int, len(parts))
			for j, p := range parts {
				n, err := strconv.Atoi(strings.TrimSpace(p))
				if err != nil || n < 1 || n > 255 {
					return wordErr("editor.bodies.err.number", 1, 255)
				}
				out[j] = n
			}
			a.of(at.r).Ticks = out
			return nil
		}})
	}
	return append(out, ticks...)
}

// showFreeWeapons is the choice of a weapon to give a body.
func showFreeWeapons(at *pageAt) shown {
	rows := at.x.bodiesFreeRows(at.d.Bodies.Weapons)
	if len(rows) == 0 {
		return nil
	}
	names := once(&at.fieldAt, "weapons", at.x.weaponShownNames)
	f := at.choice(0, at.x.wordChoice(0, "editor.bodies.weapon.choose"))
	for _, row := range rows {
		f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(row), cmp.Or(names[row], at.x.weaponName(row))))
	}
	return f
}

// firstTick is the ticks each frame of a is held for, the first frame's when
// the frames differ.
func firstTick(a mod.BodyAction) int {
	if len(a.Ticks) == 0 {
		return 0
	}
	return a.Ticks[0]
}

// frameTimes is a's ticks by commas when its frames differ, else "".
func frameTimes(a mod.BodyAction) string {
	if !slices.ContainsFunc(a.Ticks, func(t int) bool { return t != firstTick(a) }) {
		return ""
	}
	parts := make([]string, len(a.Ticks))
	for i, t := range a.Ticks {
		parts[i] = strconv.Itoa(t)
	}
	return strings.Join(parts, ",")
}

// heldBytes is the bytes of the mod file rel in the project d, else in the
// folder; nil when there are none.
func (s *mapInspectionEdits) heldBytes(d *editorModDocument, rel string) []byte {
	if b, ok := d.Files[rel]; ok {
		return b
	}
	for name, b := range d.Files {
		if namefold.ModTree(name) == namefold.ModTree(rel) {
			return b
		}
	}
	if b, err := modDataFile(s.inspector.mod.dir, rel); err == nil {
		return b
	}
	return nil
}

// bodyProblem is buildModBody's refusal for b over d, or "".
func (s *mapInspectionEdits) bodyProblem(d *editorModDocument, b mod.BodySheet) string {
	x := s.inspector
	look := x.bodiesLook()
	if b.Dir == "" && x.mod != nil {
		b.Dir = x.mod.dir
	}
	sum := fnv.New64a()
	writeBytes := func(rel string) {
		raw := s.heldBytes(d, rel)
		fmt.Fprintf(sum, "%s\x00%v\x00%d\x00", rel, raw != nil, len(raw))
		sum.Write(raw)
	}
	writeBytes(b.Heroes)
	writeBytes(b.HeroesLight)
	for _, rel := range bodyOutlines(b.Heroes, b.HeroesLight) {
		writeBytes(rel)
	}
	var key string
	if b.Is256() {
		key = fmt.Sprintf("256 %s %s %s %d %d %d %d %v %v %v %x", b.Mod, b.File, b.Name, b.FieldLine("name"), b.FieldLine("heroes"), b.FieldLine("heroes_l"), b.FieldLine("class"), b.Class, x.units != nil, s.shippedBodyName(b.Name), sum.Sum64())
	} else {
		key = fmt.Sprintf("png %s %s %s %d %d %d %d %d %d %d %d %v %v %v %v %v %v %v %x", b.Mod, b.File, b.Name, b.FieldLine("name"), b.FieldLine("heroes"), b.FieldLine("heroes_l"), b.Width, b.Height, b.OriginX, b.OriginY, b.Directions, b.Move.Ticks, b.Attack.Ticks, b.Idle.Ticks, b.HasSelection, b.Selection, x.units != nil, s.shippedBodyName(b.Name), sum.Sum64())
	}
	if got, ok := look.problems[key]; ok {
		return got
	}
	var src entrySource = memorySource(nil)
	if x.archives != nil {
		src = x.archives.artSource()
	}
	units := x.units
	if units == nil {
		units = &terrain.UnitSet{Classes: map[int32]*terrain.UnitClass{data.HeroUnmatchedClass: {}}}
	}
	problem := ""
	if _, _, err := buildModBody(src, units, b, map[string]bool{}, projectView(nil, d.Files).Draft); err != nil {
		problem = err.Error()
	}
	if len(look.problems) > 64 {
		clear(look.problems)
	}
	look.problems[key] = problem
	return problem
}

// bodyName is the name a new body takes from the picture file: its stem's
// record key, free among the mod's bodies and the bodies the game ships.
func (s *mapInspectionEdits) bodyName(bodies []mod.BodySheet, file string) string {
	return mod.RecordKey(strings.TrimSuffix(file, filepath.Ext(file)), func(key string) bool {
		return slices.ContainsFunc(bodies, func(o mod.BodySheet) bool { return o.Name == key }) || s.shippedBodyName(key)
	})
}

// shippedBodyName reports whether the install ships a body of that name.
func (s *mapInspectionEdits) shippedBodyName(name string) bool {
	a := s.inspector.archives
	if a == nil {
		return false
	}
	return shippedBody(a.artSource(), data.HeroBody(name))
}

// bodyOutlines lists the outline files the reference reads beside the .256
// sheets.
func bodyOutlines(sheets ...string) []string {
	var out []string
	for _, sheet := range sheets {
		for _, b := range mod.BodySheetPicture.BesideNames(sheet) {
			out = append(out, b.Path)
		}
	}
	return out
}

func (s *mapInspectionEdits) body256Files(name, dir, source string) ([]modDraftFile, error) {
	rel, raw, err := s.modAssetDraft(bodiesAssets, source, name+"/"+dir+"/"+mod.CreatureSheetName, noSlot)
	if err != nil {
		return nil, err
	}
	files := []modDraftFile{{rel, raw}}
	for _, b := range mod.BodySheetPicture.BesideNames(rel) {
		companion := path.Base(b.Path)
		if namefold.HostEqual(filepath.Base(source), companion) {
			continue
		}
		overlay := filepath.Join(filepath.Dir(source), companion)
		if st, err := os.Stat(overlay); err == nil && !st.IsDir() {
			ovRel, ovRaw, err := s.modAssetDraft(bodiesAssets, overlay, name+"/"+dir+"/"+companion, noSlot)
			if err != nil {
				return nil, err
			}
			files = append(files, modDraftFile{ovRel, ovRaw})
		}
	}
	return files, nil
}

// addBody is the host picture or .256 sheet the value names as a new body's
// two sheets: the game's own body gives its frames and timing, and the one
// picture serves both armour directories until the light armour picture is
// replaced.
func addBody(at *pageAt) (pageImport, error) {
	file := filepath.Base(at.value)
	name, sheet := at.s.bodyName(at.d.Bodies.Bodies, file), at.x.bodiesLook().starter
	var files []modDraftFile
	var err error
	if mod.NamesSheet256(at.value) {
		sheet = at.x.bodiesLook().starter256
		files, err = at.s.body256Files(name, data.HeroDirHeroes, at.value)
	} else {
		files, err = at.s.bodyPictureFile(at.value)
	}
	return at.brings(files, false, func(at *pageAt, rels []string) error {
		b := sheet()
		b.Name, b.Heroes, b.HeroesLight = name, rels[0], rels[0]
		at.d.Bodies.Bodies = append(at.d.Bodies.Bodies, b)
		return nil
	}), err
}

// bodyPictureFile is the host picture source as a file of the mod's bodies.
func (s *mapInspectionEdits) bodyPictureFile(source string) ([]modDraftFile, error) {
	rel, picture, err := s.modAssetDraft(bodiesAssets, source, modAssetName(source), noSlot)
	return []modDraftFile{{rel, picture}}, err
}

// importBodyPicture is the host picture or .256 sheet the value names as the
// sheet of names of the body; the sheet it replaces leaves the mod when no
// other body names it.
func importBodyPicture(at *bodyAt, dir string, of func(b *mod.BodySheet) *string) (pageImport, error) {
	cur := *at.r
	if mod.BodySheetPicture.Names(at.value) && cur.Is256() != mod.NamesSheet256(at.value) {
		return pageImport{}, wordErr("editor.bodies.err.format", cur.Name)
	}
	var files []modDraftFile
	var err error
	if cur.Is256() {
		files, err = at.s.body256Files(cur.Name, freeSheetDir(*at.list, cur.Name, dir, *of(at.r)), at.value)
	} else {
		files, err = at.s.bodyPictureFile(at.value)
	}
	note := new(string)
	im := at.brings(files, false, func(at *bodyAt, rels []string) error {
		rel, old := rels[0], *of(at.r)
		*note = bodyOldSheetNote(at, of, rel)
		*of(at.r) = rel
		if err := dropSheets(at.k, unusedSheets(*at.list, old), *at.list, rel); err != nil {
			return err
		}
		if !cur.Is256() || len(rels) != 1 || !namesFile(path.Dir(old), path.Dir(rel)) {
			return nil
		}
		for _, b := range mod.BodySheetPicture.BesideNames(rel) {
			if !strings.HasPrefix(namefold.ModTree(b.Path), mod.AssetsFolder+"/"+bodiesAssets+"/") {
				continue
			}
			if err := at.k.drop(b.Path); err != nil {
				return err
			}
		}
		return nil
	})
	im.note = note
	return im, err
}

// bodyOldSheetNote says which armour still names the sheet that rel replaces,
// as the body stands before the field takes rel; a file replaced in place
// leaves no old sheet.
func bodyOldSheetNote(at *bodyAt, of func(b *mod.BodySheet) *string, rel string) string {
	other, word := &at.r.HeroesLight, "editor.bodies.sheetlight.old"
	if of(at.r) == &at.r.HeroesLight {
		other, word = &at.r.Heroes, "editor.bodies.sheet.old"
	}
	old := *of(at.r)
	if old == "" || *other == "" || namesFile(rel, old) || !namesFile(old, *other) {
		return ""
	}
	return fmt.Sprintf(at.x.word(word), old)
}

// freeSheetDir is the directory of body name's .256 sheets a new sheet in
// place of old goes to: dir, numbered while another sheet of bodies stands
// there, since the sheets of one directory share its outline.
func freeSheetDir(bodies []mod.BodySheet, name, dir, old string) string {
	var others []string
	for _, b := range bodies {
		others = append(others, b.Heroes, b.HeroesLight)
	}
	if i := slices.Index(others, old); i >= 0 {
		others = slices.Delete(others, i, i+1)
	}
	return namefold.Suffix{First: 2}.Free(dir, func(at string) bool {
		return slices.ContainsFunc(others, func(p string) bool {
			return p != "" && namesFile(path.Dir(p), path.Join(mod.AssetsFolder, bodiesAssets, name, at))
		})
	})
}

// unusedSheets are the pictures of old that no body of bodies names.
func unusedSheets(bodies []mod.BodySheet, old ...string) []string {
	var out []string
	for _, p := range old {
		if p != "" && !slices.ContainsFunc(bodies, func(b mod.BodySheet) bool { return namesFile(p, b.Heroes, b.HeroesLight) }) {
			out = append(out, p)
		}
	}
	return out
}

// dropSheets drops unused body sheets and .256 outlines, except keep.
func dropSheets(k kindFiles, left []string, bodies []mod.BodySheet, keep string) error {
	for _, p := range left {
		if namesFile(p, keep) || !strings.HasPrefix(namefold.ModTree(p), mod.AssetsFolder+"/"+bodiesAssets+"/") {
			continue
		}
		if err := k.drop(p); err != nil {
			return err
		}
		if !mod.NamesSheet256(p) {
			continue
		}
		dir := path.Dir(p)
		if keep != "" && namesFile(dir, path.Dir(keep)) {
			continue
		}
		usedDir := slices.ContainsFunc(bodies, func(b mod.BodySheet) bool {
			return b.Is256() && namesFile(dir, path.Dir(b.Heroes), path.Dir(b.HeroesLight))
		})
		if !usedDir {
			for _, b := range mod.BodySheetPicture.BesideNames(p) {
				if err := k.drop(b.Path); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// giveWeaponBody adds a weapon body for the weapon row the value names, drawn
// as the game draws it until the modder chooses another body.
func giveWeaponBody(at *pageAt) error {
	x, b := at.x, &at.d.Bodies
	row, err := strconv.Atoi(at.value)
	if err != nil {
		return at.gone
	}
	if row == 0 {
		return nil
	}
	if !slices.Contains(x.bodiesFreeRows(b.Weapons), row) {
		return at.gone
	}
	body := string(x.bodiesLook().list.RowEntry(row))
	if names := x.bodyChoices(b.Bodies, ""); !slices.Contains(names, body) && len(names) > 0 {
		body = names[0]
	}
	b.Weapons = append(b.Weapons, mod.WeaponBody{Row: row, Body: body})
	return nil
}

// removeBody takes the body out with the pictures no other body names; one a
// weapon is drawn with stays.
func removeBody(at *bodyAt) error {
	var users []string
	for _, w := range at.d.Bodies.Weapons {
		if w.Body == at.r.Name {
			users = append(users, at.x.weaponLabel(w, at.x.weaponShownNames()))
		}
	}
	if len(users) > 0 {
		return wordErr("editor.bodies.err.used", at.r.Name, strings.Join(users, ", "))
	}
	old := []string{at.r.Heroes, at.r.HeroesLight}
	if err := removeRecord(at); err != nil {
		return err
	}
	return dropSheets(at.k, unusedSheets(*at.list, old...), *at.list, "")
}

// renameBody names the body, and the weapons drawn with it follow.
func renameBody(at *bodyAt) error {
	if !mod.ValidRecordKey(at.value) {
		return wordErr("editor.bodies.err.name")
	}
	if at.value != at.r.Name && (slices.ContainsFunc(*at.list, func(o mod.BodySheet) bool { return o.Name == at.value }) || at.s.shippedBodyName(at.value)) {
		return wordErr("editor.bodies.err.taken", at.value)
	}
	for j := range at.d.Bodies.Weapons {
		if w := &at.d.Bodies.Weapons[j]; w.Body == at.r.Name {
			w.Body = at.value
		}
	}
	at.r.Name = at.value
	return nil
}

func editBodyClassKey(class *[]mod.CreatureClassKey, name, value string, gone error) error {
	at := slices.IndexFunc(*class, func(k mod.CreatureClassKey) bool { return k.Name == name })
	if value == "" {
		if at >= 0 {
			*class = slices.Delete(*class, at, at+1)
			return nil
		}
		if modCreatureClassOwn[name] || data.UnitClassKeyKind(name) == "" || data.UnitClassKeyKind(name) == "str" {
			return gone
		}
		return nil
	}
	kind := data.UnitClassKeyKind(name)
	if modCreatureClassOwn[name] || kind == "" || kind == "str" {
		return gone
	}
	var entry mod.CreatureClassKey
	switch kind {
	case "int":
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			return wordErr("editor.bodies.err.classint", name)
		}
		entry = mod.CreatureClassKey{Name: name, Int: int32(n)}
	case "array":
		trimmed := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(value, "["), "]"))
		if trimmed == "" {
			return wordErr("editor.bodies.err.classarray", name)
		}
		parts := strings.Split(trimmed, ",")
		ints := make([]int32, len(parts))
		for j, p := range parts {
			n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 32)
			if err != nil {
				return wordErr("editor.bodies.err.classarray", name)
			}
			ints[j] = int32(n)
		}
		entry = mod.CreatureClassKey{Name: name, Ints: ints, Array: true}
	default:
		return gone
	}
	if at >= 0 {
		(*class)[at] = entry
	} else {
		*class = append(*class, entry)
	}
	return nil
}
