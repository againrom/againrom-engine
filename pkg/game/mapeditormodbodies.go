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

// bodiesFields is W's bodies page: the button that adds a body from a
// picture; once the mod holds a body or a weapon body, the list of weapons
// to give a body, then each body's pictures, frames and timing and each
// weapon's body. A mod with none shows the one button.
func (s *mapInspectionEdits) bodiesFields() []ui.InspectionField {
	x := s.inspector
	if !s.modPageHolds() {
		return nil
	}
	project, err := s.projectOrOpen()
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	held, err := s.heldRows(project, nil, bodyFiles(project)...)
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	out := []ui.InspectionField{x.pageLine(ui.NoteInfo, "explain", "", x.word("editor.bodies.help")), {Key: bodiesAddKey, Label: x.word("editor.bodies.add"), Meaning: x.word("editor.bodies.add.help"), Action: true, Column: 1, Pick: []string{"png", "256"}}}
	bodies, weapons := held.Bodies.Bodies, held.Bodies.Weapons
	shown := x.weaponShownNames()
	if rows := x.bodiesFreeRows(weapons); len(rows) > 0 {
		pick := ui.InspectionField{Key: bodiesWeaponKey, Label: x.word("editor.bodies.weapon.add"), Meaning: x.word("editor.bodies.weapon.add.help"),
			Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.bodies.weapon.choose")}}
		for _, row := range rows {
			pick.Choices = append(pick.Choices, x.textChoice(int64(row), cmp.Or(shown[row], x.weaponName(row))))
		}
		out = append(out, pick)
	}
	num := func(key, label string, v int) ui.InspectionField {
		f := workspaceText(key, x.word("editor.bodies."+label), strconv.Itoa(v))
		f.Meaning = x.word("editor.bodies." + label + ".help")
		return f
	}
	for i, b := range bodies {
		key := "body." + strconv.Itoa(i) + "."
		start := len(out)
		name := workspaceText(key+"name", x.word("editor.bodies.name"), b.Name)
		name.Meaning = x.word("editor.bodies.name.help")
		out = append(out, name)
		if b.Off {
			out = append(out, x.pageLine(ui.NoteInfo, key+"off", "", x.word("editor.bodies.isoff")))
		} else {
			pick, label, lightLabel := []string{"png"}, "picture", "picturelight"
			if b.Is256() {
				pick, label, lightLabel = []string{"256"}, "sheet", "sheetlight"
			}
			for _, p := range []struct{ field, label, path string }{{"picture", label, b.Heroes}, {"picturelight", lightLabel, b.HeroesLight}} {
				f := workspaceText(key+p.field, x.word("editor.bodies."+p.label), p.path)
				f.Meaning, f.Pick = x.word("editor.bodies."+p.label+".help"), pick
				out = append(out, f)
			}
			if problem := s.bodyProblem(project, b); problem != "" {
				out = append(out, x.pageLine(ui.NoteWarning, key+"state", "", fmt.Sprintf(x.word("editor.bodies.state"), problem)))
			}
			layer := int64(1)
			if b.WeaponLast {
				layer = 2
			}
			last := ui.InspectionField{Key: key + "weaponlast", Label: x.word("editor.bodies.weaponlast"), Meaning: x.word("editor.bodies.weaponlast.help"), Value: layer,
				Choices: []ui.InspectionChoice{x.wordChoice(1, "editor.bodies.weaponlast.no"), x.wordChoice(2, "editor.bodies.weaponlast.yes")}}
			if b.Is256() {
				for _, k := range bodyClassFieldKeys(b.Class) {
					f := workspaceText(key+"class."+k, k, bodyClassKeyText(b.Class, k))
					if data.UnitClassKeyKind(k) == "array" {
						f.Meaning = x.word("editor.bodies.classarray.help")
					} else {
						f.Meaning = x.word("editor.bodies.classint.help")
					}
					out = append(out, f)
				}
			} else {
				dirs := ui.InspectionField{Key: key + "directions", Label: x.word("editor.bodies.directions"), Meaning: x.word("editor.bodies.directions.help"), Value: int64(b.Directions),
					Choices: []ui.InspectionChoice{x.wordChoice(8, "editor.bodies.directions.8"), x.wordChoice(5, "editor.bodies.directions.5")}}
				out = append(out, num(key+"width", "width", b.Width), num(key+"height", "height", b.Height),
					num(key+"originx", "originx", b.OriginX), num(key+"originy", "originy", b.OriginY), dirs,
					num(key+"moveframes", "moveframes", b.Move.Frames), num(key+"movetime", "movetime", firstTick(b.Move)),
					num(key+"attackframes", "attackframes", b.Attack.Frames), num(key+"attacktime", "attacktime", firstTick(b.Attack)),
					num(key+"idleframes", "idleframes", b.Idle.Frames))
				if b.Idle.Frames > 0 {
					out = append(out, num(key+"idletime", "idletime", firstTick(b.Idle)))
				}
				for _, a := range []struct {
					field string
					a     mod.BodyAction
				}{{"move", b.Move}, {"attack", b.Attack}, {"idle", b.Idle}} {
					if v := frameTimes(a.a); v != "" {
						out = append(out, x.dataLine(key+a.field+"ticks", v, fmt.Sprintf(x.word("editor.bodies.frametimes"), x.word("editor.bodies."+a.field+"time"), v)))
					}
				}
				if b.HasSelection {
					out = append(out, x.keptLines(key, "selection")...)
				}
			}
			out = append(out, last)
		}
		out = append(out, ui.InspectionField{Key: key + "remove", Label: x.word("editor.bodies.remove"), Meaning: x.word("editor.bodies.remove.help"), Action: true, Column: 1})
		for j := start; j < len(out); j++ {
			out[j].Group = b.Name
		}
	}
	for i, w := range weapons {
		key := "weapon." + strconv.Itoa(i) + "."
		start := len(out)
		names := x.bodyChoices(bodies, w.Body)
		f := ui.InspectionField{Key: key + "body", Label: x.word("editor.bodies.weapon.body"), Meaning: x.word("editor.bodies.weapon.body.help"), Value: int64(slices.Index(names, w.Body) + 1)}
		f.Strip, f.Icons = true, map[int64]*image.RGBA{}
		for n, name := range names {
			f.Choices = append(f.Choices, x.textChoice(int64(n+1), name))
			f.Icons[int64(n+1)] = s.bodyPicture(project, bodies, name)
		}
		out = append(out, f, ui.InspectionField{Key: key + "remove", Label: x.word("editor.bodies.weapon.remove"), Meaning: x.word("editor.bodies.weapon.remove.help"), Action: true, Column: 1})
		for j := start; j < len(out); j++ {
			out[j].Group = x.weaponLabel(w, shown)
		}
	}
	return out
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
	if b.Is256() {
		writeBytes(path.Join(path.Dir(b.Heroes), mod.CreatureOverlay))
		writeBytes(path.Join(path.Dir(b.HeroesLight), mod.CreatureOverlay))
	}
	var key string
	if b.Is256() {
		key = fmt.Sprintf("256 %s %s %s %d %d %d %d %v %v %v %x", b.Mod, b.File, b.Name, b.NameLine, b.HeroesLine, b.HeroesLightLine, b.ClassLine, b.Class, x.units != nil, s.shippedBodyName(b.Name), sum.Sum64())
	} else {
		key = fmt.Sprintf("png %s %s %s %d %d %d %d %d %d %d %d %v %v %v %v %v %v %v %x", b.Mod, b.File, b.Name, b.NameLine, b.HeroesLine, b.HeroesLightLine, b.Width, b.Height, b.OriginX, b.OriginY, b.Directions, b.Move.Ticks, b.Attack.Ticks, b.Idle.Ticks, b.HasSelection, b.Selection, x.units != nil, s.shippedBodyName(b.Name), sum.Sum64())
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

// editBodies is one draft step of the body sheets and weapon bodies files in
// the project w through editRows.
func (s *mapInspectionEdits) editBodies(w *editorWorkspaceState, edit func(*mod.BodyData) error) error {
	return kindFiles{s: s, w: w}.editRows(nil, bodyFiles(w.Project), func(d *mod.Data) error { return edit(&d.Bodies) })
}

// bodyName is the name a new body takes from the picture file: lower case
// letters, digits and _, cut to 32, and free among the mod's bodies and the
// bodies the game ships.
func (s *mapInspectionEdits) bodyName(bodies []mod.BodySheet, file string) string {
	var b strings.Builder
	for _, r := range namefold.Host(strings.TrimSuffix(file, filepath.Ext(file))) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	name := strings.Trim(b.String(), "_")
	if name == "" || name[0] < 'a' || name[0] > 'z' {
		name = "body_" + name
	}
	name = strings.TrimRight(name[:min(len(name), 28)], "_")
	free := func(n string) bool {
		return mod.ValidBodyName(n) && !slices.ContainsFunc(bodies, func(o mod.BodySheet) bool { return o.Name == n }) && !s.shippedBodyName(n)
	}
	for n, candidate := 2, name; ; n++ {
		if free(candidate) {
			return candidate
		}
		candidate = name + "_" + strconv.Itoa(n)
	}
}

// shippedBodyName reports whether the install ships a body of that name.
func (s *mapInspectionEdits) shippedBodyName(name string) bool {
	a := s.inspector.archives
	if a == nil {
		return false
	}
	return shippedBody(a.artSource(), data.HeroBody(name))
}

// addBody imports the host picture source as a new body's two sheets and
// adds the body in one draft step: the game's own body gives its frames and
// timing, and the one picture serves both armour directories until the
// light armour picture is replaced.
func (s *mapInspectionEdits) addBody(source string, replace bool) (*ui.InspectionDocument, error) {
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	project, err := s.projectOrOpen()
	if err != nil {
		return nil, err
	}
	im, err := s.bodyAddImport(project, source)
	if err != nil {
		return nil, err
	}
	_, d, err := s.importModFiles(nil, im, replace, func() (*ui.InspectionDocument, error) {
		return s.addBody(source, true)
	})
	return d, err
}

func (s *mapInspectionEdits) body256Files(name, dir, source string) ([]modDraftFile, error) {
	rel, raw, err := s.modAssetDraft(bodiesAssets, source, name+"/"+dir+"/"+mod.CreatureSheetName, noSlot)
	if err != nil {
		return nil, err
	}
	files := []modDraftFile{{rel, raw}}
	overlay := filepath.Join(filepath.Dir(source), mod.CreatureOverlay)
	if !namefold.HostEqual(filepath.Base(source), mod.CreatureOverlay) {
		if st, err := os.Stat(overlay); err == nil && !st.IsDir() {
			ovRel, ovRaw, err := s.modAssetDraft(bodiesAssets, overlay, name+"/"+dir+"/"+mod.CreatureOverlay, noSlot)
			if err != nil {
				return nil, err
			}
			files = append(files, modDraftFile{ovRel, ovRaw})
		}
	}
	return files, nil
}

// bodyAddImport stages a host picture or .256 sheet for a new body.
func (s *mapInspectionEdits) bodyAddImport(project *editorModDocument, source string) (pageImport, error) {
	x := s.inspector
	if source == "" {
		return pageImport{}, wordErr("editor.bodies.err.nofile")
	}
	if mod.NamesSheet256(source) {
		held, err := s.heldRows(project, nil, bodyFiles(project)...)
		if err != nil {
			return pageImport{}, err
		}
		name := s.bodyName(held.Bodies.Bodies, filepath.Base(source))
		files, err := s.body256Files(name, data.HeroDirHeroes, source)
		if err != nil {
			return pageImport{}, err
		}
		return pageImport{files: files, edit: func(w *editorWorkspaceState, rels []string) error {
			return s.editBodies(w, func(b *mod.BodyData) error {
				sheet := x.bodiesLook().starter256()
				sheet.Name, sheet.Heroes, sheet.HeroesLight = name, rels[0], rels[0]
				b.Bodies = append(b.Bodies, sheet)
				return nil
			})
		}}, nil
	}
	rel, picture, err := s.modAssetDraft(bodiesAssets, source, modAssetName(source), noSlot)
	if err != nil {
		return pageImport{}, err
	}
	return pageImport{files: []modDraftFile{{rel, picture}}, edit: func(w *editorWorkspaceState, rels []string) error {
		return s.editBodies(w, func(b *mod.BodyData) error {
			sheet := x.bodiesLook().starter()
			sheet.Name, sheet.Heroes, sheet.HeroesLight = s.bodyName(b.Bodies, filepath.Base(source)), rels[0], rels[0]
			b.Bodies = append(b.Bodies, sheet)
			return nil
		})
	}}, nil
}

// importBodyPicture imports the host picture source as the plain or the light
// armour sheet of body i in one draft step; the sheet it replaces leaves the
// mod when no other body names it.
func (s *mapInspectionEdits) importBodyPicture(i int, light bool, source string, replace bool) (*ui.InspectionDocument, error) {
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	project, err := s.projectOrOpen()
	if err != nil {
		return nil, err
	}
	im, err := s.bodyPictureImport(project, i, light, source)
	if err != nil {
		return nil, err
	}
	_, d, err := s.importModFiles(nil, im, replace, func() (*ui.InspectionDocument, error) {
		return s.importBodyPicture(i, light, source, true)
	})
	return d, err
}

// bodyPictureImport stages a host picture or .256 sheet for body i.
func (s *mapInspectionEdits) bodyPictureImport(project *editorModDocument, i int, light bool, source string) (pageImport, error) {
	held, err := s.heldRows(project, nil, bodyFiles(project)...)
	if err != nil {
		return pageImport{}, err
	}
	if i < 0 || i >= len(held.Bodies.Bodies) || held.Bodies.Bodies[i].Off {
		return pageImport{}, wordErr("editor.bodies.err.gone", strconv.Itoa(i))
	}
	cur := held.Bodies.Bodies[i]
	if mod.BodySheetPicture.Names(source) && cur.Is256() != mod.NamesSheet256(source) {
		return pageImport{}, wordErr("editor.bodies.err.format", cur.Name)
	}
	var files []modDraftFile
	if cur.Is256() {
		dir := data.HeroDirHeroes
		if light {
			dir = data.HeroDirHeroesLight
		}
		files, err = s.body256Files(cur.Name, dir, source)
	} else {
		var rel string
		var picture []byte
		rel, picture, err = s.modAssetDraft(bodiesAssets, source, modAssetName(source), noSlot)
		if err == nil {
			files = []modDraftFile{{rel, picture}}
		}
	}
	if err != nil {
		return pageImport{}, err
	}
	return pageImport{files: files, edit: func(w *editorWorkspaceState, rels []string) error {
		rel := rels[0]
		var left []string
		var remaining []mod.BodySheet
		var dropOverlay string
		err := s.editBodies(w, func(b *mod.BodyData) error {
			if i < 0 || i >= len(b.Bodies) || b.Bodies[i].Off {
				return wordErr("editor.bodies.err.gone", strconv.Itoa(i))
			}
			pathRef := &b.Bodies[i].Heroes
			if light {
				pathRef = &b.Bodies[i].HeroesLight
			}
			old := *pathRef
			*pathRef = rel
			left = unusedSheets(b.Bodies, old)
			remaining = slices.Clone(b.Bodies)
			if cur.Is256() && len(rels) == 1 && path.Dir(old) == path.Dir(rel) {
				dropOverlay = path.Join(path.Dir(rel), mod.CreatureOverlay)
			}
			return nil
		})
		if err != nil {
			return err
		}
		k := kindFiles{s: s, w: w}
		if err := dropSheets(k, left, remaining, rel); err != nil {
			return err
		}
		if dropOverlay != "" && strings.HasPrefix(namefold.ModTree(dropOverlay), mod.AssetsFolder+"/"+bodiesAssets+"/") {
			return k.drop(dropOverlay)
		}
		return nil
	}}, nil
}

// unusedSheets are the pictures of old that no body of bodies names.
func unusedSheets(bodies []mod.BodySheet, old ...string) []string {
	var out []string
	for _, p := range old {
		if p != "" && !slices.ContainsFunc(bodies, func(b mod.BodySheet) bool { return b.Heroes == p || b.HeroesLight == p }) {
			out = append(out, p)
		}
	}
	return out
}

// dropSheets drops unused body sheets and .256 outlines, except keep.
func dropSheets(k kindFiles, left []string, bodies []mod.BodySheet, keep string) error {
	for _, p := range left {
		if p == keep || !strings.HasPrefix(namefold.ModTree(p), mod.AssetsFolder+"/"+bodiesAssets+"/") {
			continue
		}
		if err := k.drop(p); err != nil {
			return err
		}
		if !mod.NamesSheet256(p) {
			continue
		}
		dir := path.Dir(p)
		if keep != "" && path.Dir(keep) == dir {
			continue
		}
		usedDir := slices.ContainsFunc(bodies, func(b mod.BodySheet) bool {
			return b.Is256() && (path.Dir(b.Heroes) == dir || path.Dir(b.HeroesLight) == dir)
		})
		if !usedDir {
			if err := k.drop(path.Join(dir, mod.CreatureOverlay)); err != nil {
				return err
			}
		}
	}
	return nil
}

// setBodiesField makes one edit of the bodies page a draft step; a value the
// reader refuses is refused in the page's words.
func (s *mapInspectionEdits) setBodiesField(key, value string) (*ui.InspectionDocument, error) {
	return s.modPageEdit(key, value, s.bodiesEdit)
}

func (s *mapInspectionEdits) bodiesEdit(key, value string) (*ui.InspectionDocument, error) {
	if key == bodiesAddKey {
		return s.addBody(value, false)
	}
	gone := wordErr("editor.bodies.err.gone", key)
	kind, i, field, ok := modRowKey(key)
	if key != bodiesWeaponKey && (!ok || kind != "body" && kind != "weapon") {
		return nil, gone
	}
	if kind == "body" && (field == "picture" || field == "picturelight") {
		return s.importBodyPicture(i, field == "picturelight", value, false)
	}
	return s.editKind(func(k kindFiles) error { return s.bodiesDraft(k, key, value) })
}

// bodiesRows is the bodies page written whole.
var bodiesRows = pageRows{kinds: []pageKind{placedKind("body", func(d mod.Data) int { return len(d.Bodies.Bodies) }),
	placedKind("weapon", func(d mod.Data) int { return len(d.Bodies.Weapons) })},
	draft: (*mapInspectionEdits).bodiesDraft, files: bodyFiles}

// bodiesDraft is the bodies page's edit of key to value in the draft step
// k; a new body or a body's picture imports its picture in the same step.
func (s *mapInspectionEdits) bodiesDraft(k kindFiles, key, value string) error {
	gone := wordErr("editor.bodies.err.gone", key)
	kind, i, field, ok := modRowKey(key)
	var im pageImport
	var err error
	switch {
	case key == bodiesAddKey:
		im, err = s.bodyAddImport(k.w.Project, value)
	case ok && kind == "body" && (field == "picture" || field == "picturelight"):
		im, err = s.bodyPictureImport(k.w.Project, i, field == "picturelight", value)
	case key != bodiesWeaponKey && (!ok || kind != "body" && kind != "weapon"):
		return gone
	default:
		return s.bodyRowDraft(k, key, value, gone)
	}
	if err != nil {
		return err
	}
	return k.importFiles(im)
}

// bodyRowDraft is the bodies page's edit of a body's or a weapon's field,
// or the add of a weapon's body, in the draft step k.
func (s *mapInspectionEdits) bodyRowDraft(k kindFiles, key, value string, gone error) error {
	kind, i, field, _ := modRowKey(key)
	var left []string
	var remaining []mod.BodySheet
	err := s.editBodies(k.w, func(b *mod.BodyData) error {
		var err error
		switch {
		case key == bodiesWeaponKey:
			err = s.giveWeaponBody(b, value, gone)
		case kind == "body" && i < len(b.Bodies):
			left, err = s.editBody(b, i, field, value)
			remaining = slices.Clone(b.Bodies)
		case kind == "weapon" && i < len(b.Weapons):
			err = s.editWeaponBody(b, i, field, value, gone)
		default:
			err = gone
		}
		return err
	})
	if err == nil {
		err = dropSheets(k, left, remaining, "")
	}
	return err
}

// giveWeaponBody adds a weapon body for the weapon row value names, drawn as
// the game draws it until the modder chooses another body.
func (s *mapInspectionEdits) giveWeaponBody(b *mod.BodyData, value string, gone error) error {
	x := s.inspector
	row, err := strconv.Atoi(value)
	if err != nil {
		return gone
	}
	if row == 0 {
		return nil
	}
	if !slices.Contains(x.bodiesFreeRows(b.Weapons), row) {
		return gone
	}
	body := string(x.bodiesLook().list.RowEntry(row))
	if names := x.bodyChoices(b.Bodies, ""); !slices.Contains(names, body) && len(names) > 0 {
		body = names[0]
	}
	b.Weapons = append(b.Weapons, mod.WeaponBody{Row: row, Body: body})
	return nil
}

// editWeaponBody makes the edit of field of weapon body i.
func (s *mapInspectionEdits) editWeaponBody(b *mod.BodyData, i int, field, value string, gone error) error {
	switch field {
	case "remove":
		b.Weapons = slices.Delete(b.Weapons, i, i+1)
	case "body":
		n, err := strconv.Atoi(value)
		names := s.inspector.bodyChoices(b.Bodies, b.Weapons[i].Body)
		if err != nil || n < 1 || n > len(names) {
			return gone
		}
		b.Weapons[i].Body = names[n-1]
	default:
		return gone
	}
	return nil
}

// editBody makes the edit of field of body i and answers the pictures a
// removal leaves unused.
func (s *mapInspectionEdits) editBody(b *mod.BodyData, i int, field, value string) ([]string, error) {
	x := s.inspector
	body := &b.Bodies[i]
	gone := wordErr("editor.bodies.err.gone", field)
	if field == "remove" {
		var users []string
		for _, w := range b.Weapons {
			if w.Body == body.Name {
				users = append(users, x.weaponLabel(w, x.weaponShownNames()))
			}
		}
		if len(users) > 0 {
			return nil, wordErr("editor.bodies.err.used", body.Name, strings.Join(users, ", "))
		}
		old := []string{body.Heroes, body.HeroesLight}
		b.Bodies = slices.Delete(b.Bodies, i, i+1)
		return unusedSheets(b.Bodies, old...), nil
	}
	if field == "name" {
		if !mod.ValidBodyName(value) {
			return nil, wordErr("editor.bodies.err.name")
		}
		if value != body.Name && (slices.ContainsFunc(b.Bodies, func(o mod.BodySheet) bool { return o.Name == value }) || s.shippedBodyName(value)) {
			return nil, wordErr("editor.bodies.err.taken", value)
		}
		for j := range b.Weapons {
			if b.Weapons[j].Body == body.Name {
				b.Weapons[j].Body = value
			}
		}
		body.Name = value
		return nil, nil
	}
	if body.Off {
		return nil, gone
	}
	if field == "weaponlast" {
		n, convErr := strconv.Atoi(value)
		if convErr != nil || n != 1 && n != 2 {
			return nil, gone
		}
		body.WeaponLast = n == 2
		return nil, nil
	}
	if body.Is256() {
		keyName, ok := strings.CutPrefix(field, "class.")
		if !ok || keyName == "" {
			return nil, gone
		}
		return nil, editBodyClassKey(&body.Class, keyName, value, gone)
	}
	number := func(lo, hi int) (int, error) {
		n, err := strconv.Atoi(value)
		if err != nil || n < lo || n > hi {
			return 0, wordErr("editor.bodies.err.number", lo, hi)
		}
		return n, nil
	}
	frames := func(a *mod.BodyAction, lo int) error {
		n, err := number(lo, 64)
		if err != nil {
			return err
		}
		ticks := 4
		if len(a.Ticks) > 0 {
			ticks = a.Ticks[len(a.Ticks)-1]
		} else if lo == 0 {
			ticks = max(1, firstTick(body.Move))
		}
		for len(a.Ticks) < n {
			a.Ticks = append(a.Ticks, ticks)
		}
		a.Ticks, a.Frames = a.Ticks[:n], n
		if n == 0 {
			*a = mod.BodyAction{}
		}
		return nil
	}
	time := func(a *mod.BodyAction) error {
		n, err := number(1, 255)
		if err != nil {
			return err
		}
		for j := range a.Ticks {
			a.Ticks[j] = n
		}
		return nil
	}
	ticks := func(a *mod.BodyAction) error {
		parts := strings.Split(value, ",")
		if len(parts) != a.Frames {
			return gone
		}
		out := make([]int, len(parts))
		for j, p := range parts {
			n, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil || n < 1 || n > 255 {
				return wordErr("editor.bodies.err.number", 1, 255)
			}
			out[j] = n
		}
		a.Ticks = out
		return nil
	}
	var err error
	switch field {
	case "width", "height", "originx", "originy":
		w, h, ox, oy := body.Width, body.Height, body.OriginX, body.OriginY
		var n int
		if n, err = number(0, 512); err != nil {
			return nil, err
		}
		switch field {
		case "width":
			w = n
		case "height":
			h = n
		case "originx":
			ox = n
		default:
			oy = n
		}
		if w < 1 || h < 1 || ox >= w || oy >= h {
			return nil, wordErr("editor.bodies.err.frame")
		}
		body.Width, body.Height, body.OriginX, body.OriginY = w, h, ox, oy
		if s := body.Selection; body.HasSelection && (s[2] > w || s[3] > h) {
			body.HasSelection, body.Selection = false, [4]int{}
		}
	case "directions":
		n, convErr := strconv.Atoi(value)
		if convErr != nil || n != 8 && n != 5 {
			return nil, gone
		}
		body.Directions = n
	case "moveframes":
		err = frames(&body.Move, 1)
	case "movetime":
		err = time(&body.Move)
	case "attackframes":
		err = frames(&body.Attack, 1)
	case "attacktime":
		err = time(&body.Attack)
	case "idleframes":
		err = frames(&body.Idle, 0)
	case "idletime":
		err = time(&body.Idle)
	case "moveticks":
		err = ticks(&body.Move)
	case "attackticks":
		err = ticks(&body.Attack)
	case "idleticks":
		err = ticks(&body.Idle)
	default:
		err = gone
	}
	return nil, err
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
