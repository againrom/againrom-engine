package game

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/bmp"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/rules"
	"againrom/pkg/ui"
)

// The keys of W's spells page: the catalog grid, the book, the fold of
// the globals, and the prefixes of the chosen spell's fields and of the
// globals.
const (
	spellsGridKey    = "catalog"
	spellsBookKey    = "book"
	spellsGlobalsKey = "globals"
	spellFieldPrefix = "spell."
	spellGlobalKey   = "global."
	// spellOtherGameKey copies the chosen spell's pictures from the other
	// game's install.
	spellOtherGameKey = spellFieldPrefix + "othergame"
)

// spellsLook is the install's book art, book icon strip and spell names,
// read once for the spells page.
type spellsLook struct {
	art   *ui.BottomHUDArt
	atlas *bmp.Image
	names *TextTable
	// other is the root the open mod's manifest keeps under second-game when
	// it is a valid install of the other game, "" for none; looked for once
	// per stored root (otherKey), otherTried false until then.
	other      string
	otherTried bool
	otherKey   string
	// otherArt is the other install's structure and object classes, loaded
	// once per stored root and reset with other.
	otherArt      otherGameArt
	otherArtTried bool
}

// otherGameArt is what the other game's graphics archive offers a mod.
type otherGameArt struct {
	structures *terrain.StructureSet
	statics    *terrain.StaticSet
	catalog    *ObjectCatalog
	table      *mapload.Table
	// units and unitClasses are the other game's unit classes, drawn and as
	// its registry states them; sounds its sound bank; src its graphics.
	units       *terrain.UnitSet
	unitClasses *data.UnitClasses
	sounds      *SoundBank
	src         terrain.EntrySource
}

// spellsLook is the install's look of the book; empty parts without an
// install.
func (x *MapInspector) spellsLook() *spellsLook {
	if x.spellArt != nil {
		return x.spellArt
	}
	x.spellArt = &spellsLook{}
	if a := x.archives; a != nil && a.Containers != nil {
		x.spellArt.art, _ = LoadBottomHUDArt(a.artSource(), ScreensDescription(a.Base.Profile))
		x.spellArt.atlas = loadSpellAtlas(a.Containers)
		x.spellArt.names = LoadTextTable(a.Containers, SpellNamesTextPath, InstallTextCode(a.Containers, a.Game().Edition()))
	}
	return x.spellArt
}

// spellLabel is catalog spell name as the game names spell number id, in
// the font's bytes; the catalog name, spaced, for a spell the game lacks.
func (x *MapInspector) spellLabel(name string, id int) string {
	if t, ok := x.spellsLook().names.At(id - 1); ok && id > 0 {
		return x.fontUTF8(t)
	}
	return strings.ReplaceAll(name, "_", " ")
}

// spellMarks are the texts the catalog cells without a picture show, one
// per name: the first letter of each word of the name, the first word
// lengthened for the names that would share one.
func spellMarks(names []string) []string {
	words := make([][]string, len(names))
	depth, marks := make([]int, len(names)), make([]string, len(names))
	for i, name := range names {
		for _, w := range strings.Split(rules.SpellKey(name), "_") {
			if w != "" {
				words[i] = append(words[i], w)
			}
		}
		depth[i] = 1
	}
	for {
		count := map[string]int{}
		for i, parts := range words {
			marks[i] = ""
			for j, w := range parts {
				n := 1
				if j == 0 {
					n = depth[i]
				}
				marks[i] += w[:min(len(w), n)]
			}
			count[marks[i]]++
		}
		grew := false
		for i, parts := range words {
			if count[marks[i]] > 1 && len(parts) > 0 && depth[i] < len(parts[0]) {
				depth[i]++
				grew = true
			}
		}
		if !grew {
			return marks
		}
	}
}

// spellsBook is the book the mod's rows d give the game of table base: the
// spell number at each cell, 0 at an empty one, by the one rule the game
// reads a mod's book with; a refusal names the row that breaks it.
func spellsBook(base *mapload.Table, d mod.SpellData) ([]uint16, error) {
	p, _, msg := mapload.ModSpellProfile(base, d)
	if msg != "" {
		return nil, errors.New(msg)
	}
	return p.BookRows(), nil
}

// spellsFields is W's spells page: the chosen spell's fields, the globals
// folded beside them, the catalog of both games' spells and the mod's book
// as the game draws it.
func (s *mapInspectionEdits) spellsFields() []ui.InspectionField {
	return s.spellsPage(false)
}

// spellsPage is the spells page; every shows each spell of the game's
// fields, keyed "spell.<name>.<field>" under its heading, and the globals
// unfolded as "global.all.<field>", where the page shows the chosen spell.
func (s *mapInspectionEdits) spellsPage(every bool) []ui.InspectionField {
	x := s.inspector
	if !s.modPageHolds() {
		return nil
	}
	project, err := s.projectOrOpen()
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	read, err := s.heldRows(project, nil, mod.SpellsFile)
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	base := x.contextBase().table
	g := mapload.SpellGameOf(base)
	rows, err := spellsBook(base, read.Spells)
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	own := s.spellsPageIcons(project, read.Spells, g)
	var out []ui.InspectionField
	if every {
		for _, name := range rules.SpellCatalog() {
			if id, ok := rules.SpellNumber(g, name); ok {
				out = append(out, inGroup(x.spellHead(name, id), s.spellFields(base, read.Spells, own, name, spellFieldPrefix+name+"."))...)
			}
		}
		out = append(out, inGroup(x.word("editor.spells.all"), s.spellGlobalFields(read.Spells.Global, spellGlobalKey+spellsGlobalRow+"."))...)
	} else {
		out = append(s.chosenSpellFields(base, read.Spells, own),
			ui.InspectionField{Key: spellsGlobalsKey, Label: x.word("editor.spells.all"), Action: true, Column: 1})
		if s.spellGlobals {
			out = append(out, s.spellGlobalFields(read.Spells.Global, spellGlobalKey)...)
		}
	}

	look := x.spellsLook()
	ground := spellBookRows(base)
	catalog := rules.SpellCatalog()
	marks := spellMarks(catalog)
	grid := ui.InspectionField{Key: spellsGridKey, Label: x.word("editor.spells.catalog"), Grid: true, Small: true,
		Icons: map[int64]*image.RGBA{}, Marks: map[int64]string{}}
	for i, name := range catalog {
		v := int64(i + 1)
		id, ok := rules.SpellNumber(g, name)
		label := x.spellLabel(name, id)
		if !ok {
			label = fmt.Sprintf(x.word("editor.spells.lacking"), strings.ReplaceAll(name, "_", " "))
			grid.Shut = append(grid.Shut, v)
		}
		grid.Choices = append(grid.Choices, encodedChoice(v, label))
		if pic := cutBookIcon(look.atlas, ground, own, uint16(id)); ok && pic != nil {
			grid.Icons[v] = pic
		}
		grid.Marks[v] = marks[i]
		if ok && slices.Contains(rows, uint16(id)) {
			grid.Ticked = append(grid.Ticked, v)
		}
		if name == s.spell {
			grid.Value = v
		}
	}
	grid.Groups = []ui.InspectionChoiceGroup{{Head: grid.Label}}
	for _, c := range grid.Choices {
		grid.Groups[0].Values = append(grid.Groups[0].Values, c.Value)
	}
	out = append(out, grid)

	book := &ui.InspectionBook{Art: look.art, Grow: fmt.Sprintf(x.word("editor.spells.full"), rules.SpellBookPositions()),
		Caption: x.word("editor.spells.book"),
		Drops: []ui.InspectionDrop{
			{From: ui.DropBook, To: ui.DropBook, Word: "move"},
			{From: ui.DropGrid, To: ui.DropBook, Word: "add"},
			{From: ui.DropBook, To: ui.DropGrid, Word: "remove"},
		}}
	book.Cells, book.Tips = x.bookCells(g, rows, ground, own)
	for _, id := range rows {
		if id != 0 && rules.SpellProfile(g)[id-1].Name == s.spell {
			book.Chosen = uint32(id)
		}
	}
	out = append(out, ui.InspectionField{Key: spellsBookKey, Label: x.word("editor.spells.book"), Book: book})
	return out
}

// bookCells are the cells of a book of game g whose cells hold rows, and
// each cell's tip, as the editor draws a book: the game's name of each
// spell, the icon ground and own give it, the tip naming a spell without a
// picture, and an empty cell's tip. Each cell's spell is known.
func (x *MapInspector) bookCells(g rules.SpellGame, rows, ground []uint16, own map[uint16]*image.RGBA) ([]ui.SpellEntry, []string) {
	look := x.spellsLook()
	cells, tips := make([]ui.SpellEntry, len(rows)), make([]string, len(rows))
	for i, id := range rows {
		if id == 0 {
			tips[i] = x.word("editor.spells.empty")
			continue
		}
		name := rules.SpellProfile(g)[id-1].Name
		label := x.spellLabel(name, int(id))
		cells[i] = ui.SpellEntry{ID: uint32(id), Name: label, Icon: cutBookIcon(look.atlas, ground, own, id)}
		tips[i] = label
		if !slices.Contains(ground, id) && own[id] == nil {
			tips[i] = fmt.Sprintf(x.word("editor.spells.nopicture"), strings.ReplaceAll(name, "_", " "))
		}
	}
	markMovedSpells(cells, rows, ground, own)
	return cells, tips
}

// spellsPageIcons are the book icons the rows d of the open project give,
// by the spell number of game g, read and decoded as the game reads them;
// a picture that does not read gives none.
func (s *mapInspectionEdits) spellsPageIcons(project *editorModDocument, d mod.SpellData, g rules.SpellGame) map[uint16]*image.RGBA {
	var out map[uint16]*image.RGBA
	for _, r := range d.Rows {
		id, ok := rules.SpellNumber(g, r.Target)
		if !ok || !r.Icon.Set {
			continue
		}
		if icon := s.spellsPageIcon(project, r.Icon); icon != nil {
			if out == nil {
				out = map[uint16]*image.RGBA{}
			}
			out[uint16(id)] = icon
		}
	}
	return out
}

// spellsPageIcon is the book icon p names in the open project, nil for one
// that does not read.
func (s *mapInspectionEdits) spellsPageIcon(project *editorModDocument, p mod.SpellPicture) *image.RGBA {
	if m := s.inspector.mod; m != nil {
		p.Dir = m.dir
	}
	b, err := modSpellPicture(mod.SpellIcon, p, project.Files)
	if err != nil {
		return nil
	}
	icon, _ := decodeSpellIcon(b)
	return icon
}

// chosenSpellFields are the fields of the page's chosen spell: each number
// the mod may set, empty while the game's stands, the game's value its
// hint; its book cell and its switch.
func (s *mapInspectionEdits) chosenSpellFields(base *mapload.Table, d mod.SpellData, own map[uint16]*image.RGBA) []ui.InspectionField {
	x := s.inspector
	g := mapload.SpellGameOf(base)
	id, ok := rules.SpellNumber(g, s.spell)
	if s.spell == "" || !ok {
		return []ui.InspectionField{x.pageLine(ui.NoteInfo, "chosen", "", x.word("editor.spells.none")), x.pageLine(ui.NoteHint, "chosen.hint", "", x.word("editor.spells.none.hint"))}
	}
	head := x.spellHead(s.spell, id)
	out := []ui.InspectionField{{Key: "chosen", ReadOnly: true, Text: true, TextValue: head, Lines: []ui.InspectionLine{{Text: head}}}}
	return append(out, s.spellFields(base, d, own, s.spell, spellFieldPrefix)...)
}

// spellsGlobalRow is the id of the globals' row on the spells page read
// whole: their fields are "global.all.<field>".
const spellsGlobalRow = "all"

// spellHead is the heading of catalog spell name, number id of the game.
func (x *MapInspector) spellHead(name string, id int) string {
	// The install's name is in the font's bytes already.
	return fmt.Sprintf(x.word("editor.spells.spell"), x.spellLabel(name, id))
}

// inGroup is fields under the heading group.
func inGroup(group string, fields []ui.InspectionField) []ui.InspectionField {
	for i := range fields {
		fields[i].Group = group
	}
	return fields
}

// spellFields are catalog spell name's fields, keyed prefix and the field:
// each number the mod may set, empty while the game's stands, the game's
// value its hint; its book cell, its pictures and its switch.
func (s *mapInspectionEdits) spellFields(base *mapload.Table, d mod.SpellData, own map[uint16]*image.RGBA, name, prefix string) []ui.InspectionField {
	x := s.inspector
	g := mapload.SpellGameOf(base)
	id, _ := rules.SpellNumber(g, name)
	var out []ui.InspectionField
	var game data.Spell
	if spells, err := data.LoadSpells(base.Spells); err == nil && id <= len(spells) {
		game = spells[id-1]
	}
	row := mod.SpellRow{}
	if i := spellRowIndex(d, name); i >= 0 {
		row = d.Rows[i]
	}
	text := func(v mod.SpellInt) string {
		if !v.Set {
			return ""
		}
		return strconv.Itoa(int(v.Val))
	}
	num := func(key, word, value, inherited string) {
		f := workspaceText(prefix+key, x.word(word), value)
		f.Inherit, f.Inherited = true, inherited
		out = append(out, f)
	}
	num("mana", "editor.spells.mana", text(row.Mana), strconv.Itoa(int(game.ManaCost)))
	num("range", "editor.spells.range", text(row.Range), strconv.Itoa(int(game.MaxRange)))
	num("radius", "editor.spells.radius", text(row.Radius), strconv.Itoa(int(game.Radius)))
	num("duration", "editor.spells.duration", text(row.Duration), strconv.Itoa(int(game.SpellDuration)))
	num("area_duration", "editor.spells.areaduration", text(row.AreaLife), strconv.Itoa(int(game.AreaDuration)))
	out = append(out, s.spellDamageFields(base, d, row, game, prefix)...)
	slot := ""
	if p, ok := rules.GameSpellOf(g, id); ok && p.Slot != 0 {
		slot = strconv.Itoa(int(p.Slot))
	}
	num("book_position", "editor.spells.cell", text(row.BookPosition), slot)
	out = append(out, s.spellPictureFields(row, own[uint16(id)], prefix)...)
	off := ui.InspectionField{Key: prefix + mod.OffField, Label: x.word("editor.spells.state"), Meaning: x.word("editor.spells.off.help"), Value: 1,
		Choices: []ui.InspectionChoice{x.wordChoice(1, "editor.spells.on"), x.wordChoice(2, "editor.spells.off")}}
	if row.Off.Set && row.Off.Val {
		off.Value = 2
	}
	return append(out, off)
}

// spellPictureFields are a spell's pictures, keyed prefix and the field: a
// file picker each for its book icon, the object that flies and the burst,
// the icon icon shows, and the copy from the other game, or the line saying
// the starter lists no install of it.
func (s *mapInspectionEdits) spellPictureFields(row mod.SpellRow, icon *image.RGBA, prefix string) []ui.InspectionField {
	x := s.inspector
	var out []ui.InspectionField
	for _, p := range []struct {
		field string
		v     mod.SpellPicture
		pick  []string
	}{{"icon", row.Icon, []string{"png"}}, {"cast", row.Cast, []string{"16a", "256"}}, {"burst", row.Burst, []string{"16a", "256"}}} {
		f := workspaceText(prefix+p.field, x.word("editor.spells."+p.field), p.v.Path)
		f.Meaning, f.Pick = x.word("editor.spells."+p.field+".help"), p.pick
		out = append(out, f)
		if p.field == "icon" && icon != nil {
			out = append(out, ui.InspectionField{Key: prefix + "icon.look", ReadOnly: true, Picture: icon})
		}
	}
	for _, r := range []struct {
		field string
		row   *mod.SpellSheet
	}{{"cast", row.CastRow}, {"burst", row.BurstRow}} {
		if v := spellSheetText(r.row); v != "" {
			out = append(out, x.dataLine(prefix+r.field+"_row", v, fmt.Sprintf(x.word("editor.spells.sheetrow"), x.word("editor.spells."+r.field), v)))
		}
	}
	if row.Imported.Val {
		out = append(out, x.pageLine(ui.NoteInfo, prefix+"imported", "", x.word("editor.spells.imported")))
	}
	var kept []string
	for _, k := range []struct {
		key string
		set bool
	}{{"rays", row.Rays.Set}, {"effect", row.Effect != nil}, {"heal_hostile", row.HealHostile.Set}, {"self_cast", row.SelfCast.Set},
		{"area_hits", row.AreaHits.Set}, {"power", row.Power.Set}, {"damage_factor", row.DamageFactor.Set}, {"range_bonus", row.RangeBonus.Set},
		{"duration_factor", row.DurationFactor.Set}, {"magnitude", row.Magnitude.Set}} {
		if k.set {
			kept = append(kept, k.key)
		}
	}
	out = append(out, x.keptLines(prefix, kept...)...)
	other := prefix + strings.TrimPrefix(spellOtherGameKey, spellFieldPrefix)
	if _, ok := s.otherGameInstall(); !ok {
		return append(out, x.pageLine(ui.NoteInfo, other, "", x.word("editor.spells.othergame.absent")))
	}
	return append(out, ui.InspectionField{Key: other, Label: x.word("editor.spells.othergame"), Meaning: x.word("editor.spells.othergame.help"), Action: true})
}

// spellGlobalFields are the page's globals in the right column, keyed
// prefix and the field: each ratio and the book's cells.
func (s *mapInspectionEdits) spellGlobalFields(g mod.SpellGlobal, prefix string) []ui.InspectionField {
	x := s.inspector
	var out []ui.InspectionField
	ratio := func(v mod.SpellRatio) string {
		switch {
		case !v.Set:
			return ""
		case v.Den == 1:
			return strconv.FormatInt(v.Num, 10)
		}
		return fmt.Sprintf("%d/%d", v.Num, v.Den)
	}
	for _, r := range spellRatios(&g) {
		f := workspaceText(prefix+r.key, fmt.Sprintf(x.word("editor.spells.multiplier"), x.word(r.word)), ratio(*r.v))
		f.Inherit, f.Inherited, f.Meaning, f.Column = true, "1", x.word("editor.spells.ratio"), 1
		out = append(out, f)
	}
	size := ""
	if g.BookSize.Set {
		size = strconv.Itoa(int(g.BookSize.Val))
	}
	f := workspaceText(prefix+"book_size", x.word("editor.spells.booksize"), size)
	f.Inherit, f.Inherited, f.Column = true, strconv.Itoa(rules.GameProfile(mapload.SpellGameOf(x.contextBase().table)).BookSize), 1
	return append(out, f)
}

// spellRatio is one global ratio of the spells file: its key, the word
// that labels it and the value.
type spellRatio struct {
	key, word string
	v         *mod.SpellRatio
}

// spellRatioWords are the global ratios' keys and the words that label
// them, in the page's order.
var spellRatioWords = [...][2]string{{"damage_mul", "editor.spells.damage"}, {"heal_mul", "editor.spells.heal"},
	{"mana_mul", "editor.spells.mana"}, {"range_mul", "editor.spells.range"},
	{"radius_mul", "editor.spells.radius"}, {"duration_mul", "editor.spells.duration"}}

// spellRatios are the global ratios of g.
func spellRatios(g *mod.SpellGlobal) []spellRatio {
	values := [len(spellRatioWords)]*mod.SpellRatio{&g.Damage, &g.Heal, &g.Mana, &g.Range, &g.Radius, &g.Duration}
	out := make([]spellRatio, len(values))
	for i, w := range spellRatioWords {
		out[i] = spellRatio{w[0], w[1], values[i]}
	}
	return out
}

// spellRowIndex is the place of the row of d naming catalog spell name,
// -1 for none.
func spellRowIndex(d mod.SpellData, name string) int {
	return slices.IndexFunc(d.Rows, func(r mod.SpellRow) bool { return rules.SpellKey(r.Target) == rules.SpellKey(name) })
}

// spellRow is the row of d naming catalog spell name, a new one at the end
// when d has none.
func spellRow(d *mod.SpellData, name string) *mod.SpellRow {
	if i := spellRowIndex(*d, name); i >= 0 {
		return &d.Rows[i]
	}
	d.Rows = append(d.Rows, mod.SpellRow{Target: rules.SpellKey(name)})
	return &d.Rows[len(d.Rows)-1]
}

// placeSpell writes catalog spell name of game g into book cell n: on, at
// n, the row's position left out where n is the game's own cell for it.
func placeSpell(d *mod.SpellData, g rules.SpellGame, name string, n int) {
	r := spellRow(d, name)
	r.Off = mod.SpellBool{}
	r.BookPosition = mod.SpellInt{Set: true, Val: int32(n), Line: r.BookPosition.Line}
	if id, ok := rules.SpellNumber(g, name); ok {
		if p, _ := rules.GameSpellOf(g, id); int(p.Slot) == n {
			r.BookPosition = mod.SpellInt{}
		}
	}
}

// takeSpellOut switches catalog spell name off: out of the book and the
// shops.
func takeSpellOut(d *mod.SpellData, name string) {
	r := spellRow(d, name)
	r.BookPosition = mod.SpellInt{}
	r.Off = mod.SpellBool{Set: true, Val: true, Line: r.Off.Line}
}

// spellRowText is what a gesture wrote for catalog spell name: its row's
// switch and book position as the file spells them, asGame where the row
// leaves both to the game.
func spellRowText(d mod.SpellData, name, asGame string) string {
	i := spellRowIndex(d, name)
	switch {
	case i >= 0 && d.Rows[i].Off.Set && d.Rows[i].Off.Val:
		return rules.SpellKey(name) + ": off = true"
	case i >= 0 && d.Rows[i].BookPosition.Set:
		return fmt.Sprintf("%s: book_position = %d", rules.SpellKey(name), d.Rows[i].BookPosition.Val)
	}
	return rules.SpellKey(name) + ": " + asGame
}

// setSpellsField makes one edit of the spells page. A press on the catalog
// or the book chooses a spell and writes nothing; a drop on the book, the
// Remove button and each field are one draft step of the spells file,
// refused where the game's rule for a mod's book or a row refuses it.
func (s *mapInspectionEdits) setSpellsField(key, value string) (*ui.InspectionDocument, error) {
	return s.modPageEdit(key, value, s.spellsEdit, spellsGridKey, spellsGlobalsKey)
}

func (s *mapInspectionEdits) spellsEdit(key, value string) (*ui.InspectionDocument, error) {
	x := s.inspector
	base := x.contextBase().table
	g := mapload.SpellGameOf(base)
	catalog := rules.SpellCatalog()
	gone := wordErr("editor.spells.err.gone", value)
	project, err := s.projectOrOpen()
	if err != nil {
		return nil, err
	}
	read, err := s.heldRows(project, nil, mod.SpellsFile)
	if err != nil {
		return nil, err
	}
	rows, err := spellsBook(base, read.Spells)
	if err != nil {
		return nil, err
	}
	// cell is the catalog name of the spell at book cell word n, from 1.
	cell := func(word string) (string, bool) {
		n, err := strconv.Atoi(word)
		if err != nil || n < 1 || n > len(rows) || rows[n-1] == 0 {
			return "", false
		}
		return rules.SpellProfile(g)[rows[n-1]-1].Name, true
	}
	position := func(word string) (int, bool) {
		n, err := strconv.Atoi(word)
		return n, err == nil && n >= 1 && n <= len(rows)
	}
	switch key {
	case spellsGridKey:
		v, err := strconv.Atoi(value)
		if err != nil || v < 1 || v > len(catalog) {
			return nil, gone
		}
		s.spell = catalog[v-1]
		return nil, nil
	case spellsGlobalsKey:
		s.spellGlobals = !s.spellGlobals
		return nil, nil
	}
	var touched []string
	var edit func(d *mod.SpellData) error
	// step is a field's or a global's edit, which the page's draft makes.
	var step func(k kindFiles) error
	switch {
	case key == spellsBookKey:
		words := strings.Fields(value)
		switch {
		case len(words) == 2 && words[0] == "choose":
			name, ok := cell(words[1])
			if !ok {
				return nil, nil
			}
			s.spell = name
			return nil, nil
		case len(words) == 3 && words[0] == "move":
			name, ok := cell(words[1])
			to, in := position(words[2])
			if !ok || !in {
				return nil, gone
			}
			from, _ := position(words[1])
			other, held := cell(words[2])
			touched = []string{name}
			if held {
				touched = append(touched, other)
			}
			edit = func(d *mod.SpellData) error {
				placeSpell(d, g, name, to)
				if held {
					placeSpell(d, g, other, from)
				}
				return nil
			}
			s.spell = name
		case len(words) == 3 && words[0] == "add":
			v, err := strconv.Atoi(words[1])
			to, in := position(words[2])
			if err != nil || v < 1 || v > len(catalog) || !in {
				return nil, gone
			}
			name := catalog[v-1]
			if _, ok := rules.SpellNumber(g, name); !ok {
				return nil, wordErr("editor.spells.lacking", strings.ReplaceAll(name, "_", " "))
			}
			touched = []string{name}
			// A held cell gives its spell up: it leaves the book as a drop on
			// the catalog writes it.
			out, held := cell(words[2])
			held = held && out != name
			if held {
				touched = append(touched, out)
			}
			edit = func(d *mod.SpellData) error {
				if held {
					takeSpellOut(d, out)
				}
				placeSpell(d, g, name, to)
				return nil
			}
			s.spell = name
		case len(words) == 3 && words[0] == "remove", value == "remove":
			name := s.spell
			if len(words) == 3 {
				var ok bool
				if name, ok = cell(words[1]); !ok {
					return nil, gone
				}
			} else if id, ok := rules.SpellNumber(g, name); !ok || !slices.Contains(rows, uint16(id)) {
				return nil, wordErr("editor.spells.err.notinbook")
			}
			touched = []string{name}
			edit = func(d *mod.SpellData) error { takeSpellOut(d, name); return nil }
		default:
			return nil, gone
		}
	case strings.HasPrefix(key, spellFieldPrefix):
		name := s.spell
		if _, ok := rules.SpellNumber(g, name); !ok {
			return nil, wordErr("editor.spells.none")
		}
		field := strings.TrimPrefix(key, spellFieldPrefix)
		switch {
		case key == spellOtherGameKey:
			return s.copyOtherGameSpell(base, name, false)
		case value != "" && slices.Contains(spellPictureKeys, field):
			return s.importSpellPicture(base, name, field, value, false)
		}
		step = func(k kindFiles) error { return s.spellsPageDraft(k, spellFieldPrefix+name+"."+field, value) }
	case strings.HasPrefix(key, spellGlobalKey):
		field := strings.TrimPrefix(key, spellGlobalKey)
		step = func(k kindFiles) error { return s.spellsPageDraft(k, spellGlobalKey+spellsGlobalRow+"."+field, value) }
	default:
		return nil, gone
	}
	var doc *ui.InspectionDocument
	if step != nil {
		doc, err = s.editKind(step)
	} else {
		doc, err = s.editSpells(base, edit)
	}
	if err != nil {
		return nil, err
	}
	s.saveNote = ""
	if len(touched) > 0 {
		after, err := s.heldRows(s.workspace.Project, nil, mod.SpellsFile)
		if err == nil {
			var parts []string
			for _, name := range touched {
				parts = append(parts, spellRowText(after.Spells, name, x.word("editor.spells.asgame")))
			}
			s.saveNote = fmt.Sprintf(x.word("editor.spells.written"), strings.Join(parts, "; "))
		}
	}
	return doc, nil
}

// spellsRows is the spells page written whole: each spell of the game is a
// row "spell.<name>", with the fields the page shows it chosen, and the
// globals are the row "global.all".
var spellsRows = pageRows{kinds: []pageKind{
	{name: "spell", ids: func(s *mapInspectionEdits, _ mod.Data) []string {
		g := mapload.SpellGameOf(s.inspector.contextBase().table)
		var ids []string
		for _, name := range rules.SpellCatalog() {
			if _, ok := rules.SpellNumber(g, name); ok {
				ids = append(ids, name)
			}
		}
		return ids
	}},
	{name: strings.TrimSuffix(spellGlobalKey, "."), ids: func(*mapInspectionEdits, mod.Data) []string { return []string{spellsGlobalRow} }},
}, draft: (*mapInspectionEdits).spellsPageDraft, files: heldFiles(mod.SpellsFile),
	every: func(s *mapInspectionEdits) []ui.InspectionField { return s.spellsPage(true) }}

// spellsPageDraft is the spells page's edit of key to value in the draft
// step k: "spell.<name>.<field>" sets the field of spell name as the page
// does with the spell chosen, a picture imported in the same step, and
// "global.all.<field>" a global.
func (s *mapInspectionEdits) spellsPageDraft(k kindFiles, key, value string) error {
	x := s.inspector
	base := x.contextBase().table
	kind, id, field, _ := modRowIDs(key, 1)
	var edit func(d *mod.SpellData) error
	switch {
	case kind+"." == spellFieldPrefix:
		if _, ok := rules.SpellNumber(mapload.SpellGameOf(base), id); !ok {
			return wordErr("editor.spells.none")
		}
		var im pageImport
		var err error
		switch {
		case spellFieldPrefix+field == spellOtherGameKey:
			im, err = s.otherGameImport(base, id)
		case value != "" && slices.Contains(spellPictureKeys, field):
			im, err = s.spellPictureImport(base, id, field, value)
		default:
			edit = func(d *mod.SpellData) error {
				r := spellRow(d, id)
				if err := setSpellRowField(r, field, value); err != nil {
					return err
				}
				completeDamagePair(base, id, r)
				return nil
			}
		}
		if err != nil {
			return err
		}
		if edit == nil {
			return k.importFiles(im)
		}
	case kind+"." == spellGlobalKey && id == spellsGlobalRow:
		edit = func(d *mod.SpellData) error { return setSpellGlobal(&d.Global, field, value) }
	default:
		return wordErr("editor.spells.err.gone", key)
	}
	return spellsDraft(base, edit)(k)
}

// editSpells is one draft step of the spells file: edit changes its rows,
// a row left setting nothing leaves the file, and the rows must pass the
// game's checks for a mod's spell rows and its book.
func (s *mapInspectionEdits) editSpells(base *mapload.Table, edit func(*mod.SpellData) error) (*ui.InspectionDocument, error) {
	return s.editKind(spellsDraft(base, edit))
}

// spellsDraft is the change of the spells file editSpells makes, for a
// draft step of its own or an import's.
func spellsDraft(base *mapload.Table, edit func(*mod.SpellData) error) func(k kindFiles) error {
	return func(k kindFiles) error {
		return k.editRows(nil, []string{mod.SpellsFile}, func(d *mod.Data) error {
			if err := edit(&d.Spells); err != nil {
				return err
			}
			d.Spells.Rows = slices.DeleteFunc(d.Spells.Rows, func(r mod.SpellRow) bool { return r.Bare() })
			if _, err := spellsBook(base, d.Spells); err != nil {
				return err
			}
			if spells, err := data.LoadSpells(base.Spells); err == nil && len(spells) > 0 {
				for _, r := range d.Spells.Rows {
					if _, msg := mapload.ModSpellRefusal(base, r); msg != "" {
						return wordErr("editor.err.library", msg)
					}
				}
			}
			return nil
		})
	}
}

// setSpellRowField sets field of row r to the typed value; empty leaves
// the field to the game.
func setSpellRowField(r *mod.SpellRow, field, value string) error {
	num := func(dst *mod.SpellInt) error {
		if value == "" {
			*dst = mod.SpellInt{}
			return nil
		}
		v, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			return wordErr("editor.err.spell.number", field, value)
		}
		*dst = mod.SpellInt{Set: true, Val: int32(v), Line: dst.Line}
		return nil
	}
	switch field {
	case "mana":
		return num(&r.Mana)
	case "range":
		return num(&r.Range)
	case "radius":
		return num(&r.Radius)
	case "duration":
		return num(&r.Duration)
	case "area_duration":
		return num(&r.AreaLife)
	case "book_position":
		if err := num(&r.BookPosition); err != nil || value == "" {
			return err
		}
		r.Off = mod.SpellBool{}
		return nil
	case "damage_min", "damage_max":
		if value == "" {
			r.DamageMin, r.DamageMax = mod.SpellInt{}, mod.SpellInt{}
			return nil
		}
		if field == "damage_min" {
			return num(&r.DamageMin)
		}
		return num(&r.DamageMax)
	case "damage":
		if value == "" {
			r.DamageMin, r.DamageMax = mod.SpellInt{}, mod.SpellInt{}
			return nil
		}
		lo, hi, ok := strings.Cut(value, "-")
		a, errA := strconv.ParseInt(strings.TrimSpace(lo), 10, 32)
		b, errB := strconv.ParseInt(strings.TrimSpace(hi), 10, 32)
		if !ok || errA != nil || errB != nil {
			return wordErr("editor.err.spell.minmax", value)
		}
		r.DamageMin = mod.SpellInt{Set: true, Val: int32(a), Line: r.DamageMin.Line}
		r.DamageMax = mod.SpellInt{Set: true, Val: int32(b), Line: r.DamageMax.Line}
		return nil
	case "cast_row", "burst_row":
		s, err := spellSheetOf(field, value)
		if err != nil {
			return err
		}
		if field == "cast_row" {
			r.CastRow = s
		} else {
			r.BurstRow = s
		}
		return nil
	case "imported":
		r.Imported = mod.SpellBool{Set: true, Val: true, Line: r.Imported.Line}
		return nil
	case "icon", "cast", "burst":
		if value != "" {
			// A picture enters the mod through its picker, which copies it.
			return spellPictureRefusal(field, value)
		}
		setSpellPicture(r, field, mod.SpellPicture{})
		return nil
	case mod.OffField:
		switch value {
		case "1":
			r.Off = mod.SpellBool{}
		case "2":
			r.Off, r.BookPosition = mod.SpellBool{Set: true, Val: true, Line: r.Off.Line}, mod.SpellInt{}
		default:
			return wordErr("editor.err.spell.choice", field, value)
		}
		return nil
	}
	return wordErr("editor.err.spell.nofield", field)
}

// setSpellGlobal sets global field of g to the typed value: a ratio as
// n or n/d, the book's cells as a whole number; empty leaves it to the
// game.
func setSpellGlobal(g *mod.SpellGlobal, field, value string) error {
	if field == "book_size" {
		if value == "" {
			g.BookSize = mod.SpellInt{}
			return nil
		}
		v, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			return wordErr("editor.err.spell.number", "book_size", value)
		}
		g.BookSize = mod.SpellInt{Set: true, Val: int32(v), Line: g.BookSize.Line}
		return nil
	}
	for _, r := range spellRatios(g) {
		if r.key != field {
			continue
		}
		if value == "" {
			*r.v = mod.SpellRatio{}
			return nil
		}
		n, d, cut := strings.Cut(value, "/")
		num, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		den := int64(1)
		if err == nil && cut {
			den, err = strconv.ParseInt(strings.TrimSpace(d), 10, 64)
		}
		if err != nil || den <= 0 || num <= 0 || num > mod.SpellMaxRatio || den > mod.SpellMaxRatio {
			return wordErr("editor.err.spell.ratio", field, value)
		}
		*r.v = mod.SpellRatio{Set: true, Num: num, Den: den, Line: r.v.Line}
		return nil
	}
	return wordErr("editor.err.spell.noglobal", field)
}

// spellDamageSums are the school skill plus Mind sums the damage line shows.
var spellDamageSums = []int32{30, 60, 100, 130}

// spellDamageFields lay a spell's damage out as its formula: the two base
// columns the mod may set, the constants of the formula read-only, the
// tables the row replaces them with, and the damage at a few sums of school
// skill and Mind.
func (s *mapInspectionEdits) spellDamageFields(base *mapload.Table, d mod.SpellData, row mod.SpellRow, game data.Spell, prefix string) []ui.InspectionField {
	x := s.inspector
	var out []ui.InspectionField
	for _, c := range []struct {
		key  string
		v    mod.SpellInt
		game int32
	}{{"damage_min", row.DamageMin, game.DamageMin}, {"damage_max", row.DamageMax, game.DamageMax}} {
		f := workspaceText(prefix+c.key, x.word("editor.spells."+c.key), "")
		if c.v.Set {
			f.TextValue = strconv.Itoa(int(c.v.Val))
		}
		f.Inherit, f.Inherited = true, strconv.Itoa(int(c.game))
		f.Meaning = x.word("editor.spells." + c.key + ".help")
		out = append(out, f)
	}
	pairs, ok := mapload.ModSpellDamage(base, d, row.Target, spellDamageSums)
	if !ok {
		return out
	}
	for _, c := range []string{"offset", "step", "cap"} {
		label := x.word("editor.spells.damage_" + c)
		line := x.dataLine(prefix+"damage_"+c, "", label+": "+x.word("editor.spells.damage_"+c+".value"))
		line.Meaning = x.word("editor.spells.damage_" + c + ".help")
		out = append(out, line)
	}
	if row.DamageFactor.Set || row.Power.Set || d.Global.DamageFactor.Set || d.Global.Power.Set {
		out = append(out, x.pageLine(ui.NoteInfo, prefix+"damage_tables", "", x.word("editor.spells.damage_tables")))
	}
	line := ""
	for i, p := range pairs {
		if i > 0 {
			line += "; "
		}
		line += fmt.Sprintf("%d: %d-%d", spellDamageSums[i], p[0], p[1])
	}
	return append(out, x.dataLine(prefix+"damage_result", line, fmt.Sprintf(x.word("editor.spells.damage_result"), line)))
}

// completeDamagePair gives a row holding one damage column the game's value
// for the other, raised or lowered to keep the pair in order: the file keeps the pair
// whole. Both columns empty leave the damage to the game.
func completeDamagePair(base *mapload.Table, name string, r *mod.SpellRow) {
	if r.DamageMin.Set == r.DamageMax.Set {
		return
	}
	spells, err := data.LoadSpells(base.Spells)
	n, ok := rules.SpellNumber(mapload.SpellGameOf(base), name)
	if err != nil || !ok || n < 1 || n > len(spells) {
		return
	}
	if !r.DamageMin.Set {
		r.DamageMin = mod.SpellInt{Set: true, Val: min(spells[n-1].DamageMin, r.DamageMax.Val)}
	}
	if !r.DamageMax.Set {
		r.DamageMax = mod.SpellInt{Set: true, Val: max(spells[n-1].DamageMax, r.DamageMin.Val)}
	}
}
