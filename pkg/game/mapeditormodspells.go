package game

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"againrom/pkg/data"
	"againrom/pkg/formats/bmp"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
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
	// sheets are the sheets this game's own unit classes draw, read once.
	sheets map[string]bool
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
	// archives are the install's five archives, faces what its dolls and
	// speakers offer, listed at the first look.
	archives *Archives
	faces    *otherFaces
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

// spellLabel is catalog spell name as game t names spell number id, in the
// font's bytes, a brought one as the mod does; the catalog name, spaced, for a
// spell the game lacks.
func (x *MapInspector) spellLabel(table *mapload.Table, name string, id int) string {
	if own := table.BroughtSpellName(id); own != "" {
		return own
	}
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

// spellsRows is the spells page: the chosen spell's fields and tables, the
// globals and the catalog. Read and written whole it has every spell of the
// game, keyed "spell.<name>.<field>", and the globals as "global.all.<field>".
var spellsRows = pageRows{noted: true, files: heldFiles(mod.SpellsFile), after: spellsHold,
	full: func(s *mapInspectionEdits, key string) string {
		if key == spellFieldPrefix+spellEntryField {
			key = spellFieldPrefix + s.spellTable + "." + strconv.Itoa(s.spellStep)
		}
		if field, ok := strings.CutPrefix(key, spellFieldPrefix); ok {
			return spellFieldPrefix + cmp.Or(s.spell, "-") + "." + field
		}
		if field, ok := strings.CutPrefix(key, spellGlobalKey); ok {
			return spellGlobalKey + spellsGlobalRow + "." + field
		}
		return key
	},
	arrange: func(page *fieldAt, out shown) shown {
		if _, err := page.spellsBook(); err != nil {
			return shown{page.x.pageLine(ui.NoteWarning, "error", "", err.Error())}
		}
		if t, ok := spellTableOf(page.spellTables(page.s.spell), page.s.spellTable); ok && !page.every {
			return page.s.spellTableView(page.spellTable(), t, page.spellNumber(page.s.spell))
		}
		if name := page.s.spell; !page.every && name != "" && page.spellNumber(name) == 0 {
			// A spell the game lacks has nothing to edit before it is brought.
			out = slices.DeleteFunc(out, func(f ui.InspectionField) bool {
				return strings.HasPrefix(f.Key, spellFieldPrefix) && f.Key != spellOtherGameKey
			})
		}
		return out
	},
	records: []pageRecords{
		pageOwn("editor.spells.", fieldRow[mod.Data]{key: "chosen", word: "none", show: func(at *pageAt) shown {
			if at.every {
				return nil
			}
			id := at.spellNumber(at.s.spell)
			if id == 0 && at.bringable(at.s.spell) {
				head := at.x.spellHead(at.spellTable(), at.s.spell, 0)
				return append(shown{{Key: at.key, ReadOnly: true, Text: true, TextValue: head, Lines: []ui.InspectionLine{{Text: head}}}},
					at.x.pageLine(ui.NoteHint, "chosen.hint", "", at.x.word("editor.spells.bring.hint")))
			}
			if id == 0 {
				return append(at.says(), at.x.pageLine(ui.NoteHint, "chosen.hint", "", at.x.word("editor.spells.none.hint")))
			}
			head := at.x.spellHead(at.spellTable(), at.s.spell, id)
			return shown{{Key: at.key, ReadOnly: true, Text: true, TextValue: head, Lines: []ui.InspectionLine{{Text: head}}}}
		}}),
		&recordKind[mod.SpellRow]{words: "editor.spells.", none: "editor.spells.none", lacks: "editor.err.spell.nofield",
			pageKind: pageKind{name: "spell", ids: func(s *mapInspectionEdits, d mod.Data) []string {
				g := mapload.SpellGameOf(s.inspector.contextBase().table)
				return slices.DeleteFunc(slices.Clone(rules.SpellCatalog()), func(name string) bool {
					return heldSpellNumber(g, d.Spells, name) == 0
				})
			}},
			one: func(at *fieldAt) (string, string) { return at.s.spell, spellFieldPrefix },
			head: func(at *spellAt) string {
				if !at.every {
					return ""
				}
				return at.x.spellHead(at.spellTable(), at.id, at.spellNumber(at.id))
			},
			own: ownSpell,
			// The row of the spell, made when a step sets one the mod lacks.
			find: func(at *fieldAt) *mod.SpellRow {
				i := spellRowIndex(at.d.Spells, at.id)
				switch {
				case at.spellNumber(at.id) == 0 && !at.bringable(at.id):
					return nil
				case at.k.w != nil:
					return spellRow(&at.d.Spells, at.id)
				case i >= 0:
					return &at.d.Spells.Rows[i]
				}
				return &mod.SpellRow{}
			},
			rows: spellRows()},
		pageOwn("editor.spells.", fieldRow[mod.Data]{key: spellTableKey, press: spellTableTurn, show: func(at *pageAt) shown {
			return at.only(!at.every, func() shown { return at.s.spellTableButtons(at.spellTables(at.s.spell)) })
		}}, fieldRow[mod.Data]{key: spellsGlobalsKey, word: "all", show: func(at *pageAt) shown { return at.only(!at.every, at.action) },
			press: func(at *fieldAt) (*ui.InspectionDocument, error) {
				at.s.spellGlobals = !at.s.spellGlobals
				return nil, nil
			}}),
		&recordKind[mod.SpellGlobal]{words: "editor.spells.", lacks: "editor.err.spell.noglobal",
			pageKind: pageKind{name: strings.TrimSuffix(spellGlobalKey, "."), ids: func(*mapInspectionEdits, mod.Data) []string { return []string{spellsGlobalRow} }},
			one: func(at *fieldAt) (string, string) {
				if at.s.spellGlobals {
					return spellsGlobalRow, spellGlobalKey
				}
				return "", spellGlobalKey
			},
			head: func(at *recordAt[mod.SpellGlobal]) string {
				if !at.every {
					return ""
				}
				return at.x.word("editor.spells.all")
			},
			own: ownSpellRules,
			find: func(at *fieldAt) *mod.SpellGlobal {
				if at.id != spellsGlobalRow {
					return nil
				}
				return &at.d.Spells.Global
			},
			rows: spellGlobalRows()},
		pageOwn("editor.spells.", fieldRow[mod.Data]{key: spellsGridKey, show: showSpellCatalog, press: func(at *fieldAt) (*ui.InspectionDocument, error) {
			catalog := rules.SpellCatalog()
			v, err := at.whole(1, len(catalog), wordErr("editor.spells.err.gone", at.value))
			if err == nil {
				at.s.spell, at.s.spellTable = catalog[v-1], ""
			}
			return nil, err
		}}, fieldRow[mod.Data]{key: spellsBookKey, show: showSpellBook, press: bookGesture}),
	}}

type spellAt = recordAt[mod.SpellRow]

// spellGame is the game whose spells the page shows, spellNumber the number of
// catalog spell name in it, 0 for none, spellsBook the mod's book (spellsBook)
// and spellTables the tables of a spell.
func (at *fieldAt) spellGame() rules.SpellGame { return mapload.SpellGameOf(at.x.contextBase().table) }

func (at *fieldAt) spellNumber(name string) int {
	return heldSpellNumber(at.spellGame(), at.d.Spells, name)
}

// heldSpellNumber is the number of catalog spell name in game g under the
// mod's rows d: the game's, or the one of a spell d brings; 0 for none.
func heldSpellNumber(g rules.SpellGame, d mod.SpellData, name string) int {
	if id, ok := rules.SpellNumber(g, name); ok && name != "" {
		return id
	}
	if i := spellRowIndex(d, name); i >= 0 && d.Rows[i].Brings() {
		if id, ok := rules.BroughtSpellNumber(g, name); ok {
			return id
		}
	}
	return 0
}

// bringable reports a spell only the other game has that the mod can bring.
func (at *fieldAt) bringable(name string) bool {
	_, ok := rules.BroughtSpellNumber(at.spellGame(), name)
	return ok
}

// spellTable is the game's table with the spells the page's rows bring.
func (at *fieldAt) spellTable() *mapload.Table {
	return at.x.contextBase().table.BringSpells(at.d.Spells)
}

func (at *fieldAt) spellsBook() ([]uint16, error) {
	type book struct {
		rows []uint16
		err  error
	}
	b := once(at, "book", func() book {
		rows, err := spellsBook(at.x.contextBase().table, at.d.Spells)
		return book{rows, err}
	})
	return b.rows, b.err
}

func (at *fieldAt) spellTables(name string) []mapload.ModSpellTable {
	return once(at, "tables "+name, func() []mapload.ModSpellTable {
		return mapload.ModSpellTables(at.spellTable(), at.d.Spells, name)
	})
}

// spellIcons are the book icons the mod's rows give (spellsPageIcons), and
// gameSpell the game's own numbers of the spell.
func (at *fieldAt) spellIcons() map[uint16]*image.RGBA {
	return once(at, "icons", func() map[uint16]*image.RGBA { return at.s.spellsPageIcons(at.project, at.d.Spells, at.spellGame()) })
}

func (at *fieldAt) gameSpell() data.Spell {
	spells := once(at, "spells", func() []data.Spell {
		table := at.spellTable()
		if table == nil {
			return nil
		}
		spells, _ := data.LoadSpells(table.Spells)
		return spells
	})
	if id := at.spellNumber(at.id); id >= 1 && id <= len(spells) {
		return spells[id-1]
	}
	return data.Spell{}
}

// showSpellCatalog is the grid of both games' spells: one the game lacks is
// shut, one the mod's book holds ticked.
func showSpellCatalog(at *pageAt) shown {
	x := at.x
	rows, _ := at.spellsBook()
	ground, catalog := spellBookRows(x.contextBase().table), rules.SpellCatalog()
	marks := spellMarks(catalog)
	grid := ui.InspectionField{Key: at.key, Label: at.label(), Grid: true, Small: true,
		Icons: map[int64]*image.RGBA{}, Marks: map[int64]string{}}
	for i, name := range catalog {
		v := int64(i + 1)
		id := at.spellNumber(name)
		label := x.spellLabel(at.spellTable(), name, id)
		if id == 0 && at.bringable(name) {
			label = fmt.Sprintf(x.word("editor.spells.bring"), strings.ReplaceAll(name, "_", " "))
		} else if id == 0 {
			label = fmt.Sprintf(x.word("editor.spells.lacking"), strings.ReplaceAll(name, "_", " "))
			grid.Shut = append(grid.Shut, v)
		}
		grid.Choices = append(grid.Choices, encodedChoice(v, label))
		if pic := cutBookIcon(x.spellsLook().atlas, ground, at.spellIcons(), uint16(id)); id != 0 && pic != nil {
			grid.Icons[v] = pic
		}
		grid.Marks[v] = marks[i]
		if id != 0 && slices.Contains(rows, uint16(id)) {
			grid.Ticked = append(grid.Ticked, v)
		}
		if name == at.s.spell {
			grid.Value = v
		}
	}
	grid.Groups = []ui.InspectionChoiceGroup{{Head: grid.Label}}
	for _, c := range grid.Choices {
		grid.Groups[0].Values = append(grid.Groups[0].Values, c.Value)
	}
	return shown{grid}
}

// showSpellBook is the mod's book, whose cells and the catalog's drop on one
// another.
func showSpellBook(at *pageAt) shown {
	x := at.x
	rows, _ := at.spellsBook()
	book := &ui.InspectionBook{Art: x.spellsLook().art, Grow: fmt.Sprintf(x.word("editor.spells.full"), rules.SpellBookPositions()),
		Caption: at.label(),
		Drops: []ui.InspectionDrop{
			{From: ui.DropBook, To: ui.DropBook, Word: "move"},
			{From: ui.DropGrid, To: ui.DropBook, Word: "add"},
			{From: ui.DropBook, To: ui.DropGrid, Word: "remove"},
		}}
	book.Cells, book.Tips = x.bookCells(at.spellTable(), rows, spellBookRows(x.contextBase().table), at.spellIcons())
	for _, id := range rows {
		if id != 0 && int(id) == at.spellNumber(at.s.spell) {
			book.Chosen = uint32(id)
		}
	}
	return shown{{Key: at.key, Label: at.label(), Book: book}}
}

// bookCells are the cells of a book of game table t whose cells hold rows, and
// each cell's tip, as the editor draws a book: the game's name of each
// spell, the icon ground and own give it, the tip naming a spell without a
// picture, and an empty cell's tip. Each cell's spell is known.
func (x *MapInspector) bookCells(t *mapload.Table, rows, ground []uint16, own map[uint16]*image.RGBA) ([]ui.SpellEntry, []string) {
	look := x.spellsLook()
	cells, tips := make([]ui.SpellEntry, len(rows)), make([]string, len(rows))
	for i, id := range rows {
		if id == 0 {
			tips[i] = x.word("editor.spells.empty")
			continue
		}
		spell, _ := rules.GameSpellOf(mapload.SpellGameOf(t), int(id))
		name := spell.Name
		label := x.spellLabel(t, name, int(id))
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
		id := heldSpellNumber(g, d, r.Target)
		if id == 0 || !r.Icon.Set {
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
	icon, _ := modPictureRGBA(b, spellIconRule())
	return icon
}

// spellsGlobalRow is the id of the globals' row on the spells page read
// whole: their fields are "global.all.<field>".
const spellsGlobalRow = "all"

// spellHead is the heading of catalog spell name, number id of game t.
func (x *MapInspector) spellHead(t *mapload.Table, name string, id int) string {
	// The install's name is in the font's bytes already.
	return fmt.Sprintf(x.word("editor.spells.spell"), x.spellLabel(t, name, id))
}

// inGroup is fields under the heading group.
func inGroup(group string, fields []ui.InspectionField) []ui.InspectionField {
	for i := range fields {
		fields[i].Group = group
	}
	return fields
}

// spellRows are a spell's fields: each number the mod may set, empty while the
// game's stands, the game's value its hint; its damage laid out as its
// formula, its book cell, its pictures, its switch and, read whole, its tables.
func spellRows() []fieldRow[mod.SpellRow] {
	num := func(key, word string, lo, hi int64, of func(r *mod.SpellRow) *mod.SpellInt, game func(at *spellAt) string) fieldRow[mod.SpellRow] {
		return fieldRow[mod.SpellRow]{key: key, word: word, show: func(at *spellAt) shown { return withBounds(at.inherits(spellIntText(*of(at.r)), game(at)), lo, hi) },
			set: func(at *spellAt) error { return setSpellInt(of(at.r), key, at.value) }}
	}
	of := func(v func(g data.Spell) int32) func(at *spellAt) string {
		return func(at *spellAt) string { return strconv.Itoa(int(v(at.gameSpell()))) }
	}
	// An empty column empties both; one alone takes the other from the game.
	damage := func(f fieldRow[mod.SpellRow]) fieldRow[mod.SpellRow] {
		set := f.set
		f.set = func(at *spellAt) error {
			if at.value == "" {
				at.r.DamageMin, at.r.DamageMax = mod.SpellInt{}, mod.SpellInt{}
				return nil
			}
			if err := set(at); err != nil {
				return err
			}
			completeDamagePair(at.spellTable(), at.id, at.r)
			return nil
		}
		return f
	}
	position := num("book_position", "cell", 1, int64(rules.SpellBookPositions()), func(r *mod.SpellRow) *mod.SpellInt { return &r.BookPosition }, func(at *spellAt) string {
		if p, ok := rules.GameSpellOf(at.spellGame(), at.spellNumber(at.id)); ok && p.Slot != 0 {
			return strconv.Itoa(int(p.Slot))
		}
		return ""
	})
	setPosition := position.set
	position.set = func(at *spellAt) error {
		err := setPosition(at)
		if err == nil && at.value != "" {
			at.r.Off = mod.SpellBool{}
		}
		return err
	}
	rows := []fieldRow[mod.SpellRow]{
		{key: "name", show: func(at *spellAt) shown {
			return at.only(at.r.Brings(), func() shown { return at.typed(at.r.Name.Val) })
		}, set: func(at *spellAt) error {
			at.r.Name = mod.SpellChoice{Set: at.value != "", Val: at.value, Line: at.r.Name.Line}
			if n := utf8.RuneCountInString(at.value); n > mod.SpellMaxName {
				return wordErr("editor.spells.err.name", n, mod.SpellMaxName)
			}
			return nil
		}},
		// The cells of a brought spell's row, for a reader of the whole page.
		{key: "table", show: func(at *spellAt) shown {
			v := strings.TrimSpace(strings.Trim(fmt.Sprint(at.r.Table), "[]") + " " + at.r.Effects.Val)
			return at.only(at.every && at.r.Brings(), func() shown { return at.data(v, at.label()+": "+v) })
		}},
		num("mana", "", 0, mod.SpellMaxMana, func(r *mod.SpellRow) *mod.SpellInt { return &r.Mana }, of(func(g data.Spell) int32 { return int32(g.ManaCost) })),
		num("range", "", 0, mod.SpellMaxRange, func(r *mod.SpellRow) *mod.SpellInt { return &r.Range }, of(func(g data.Spell) int32 { return int32(g.MaxRange) })),
		num("radius", "", 0, mod.SpellMaxRadius, func(r *mod.SpellRow) *mod.SpellInt { return &r.Radius }, of(func(g data.Spell) int32 { return int32(g.Radius) })),
		num("duration", "", 0, mod.SpellMaxDuration, func(r *mod.SpellRow) *mod.SpellInt { return &r.Duration }, of(func(g data.Spell) int32 { return int32(g.SpellDuration) })),
		num("area_duration", "areaduration", 0, mod.SpellMaxAreaLife, func(r *mod.SpellRow) *mod.SpellInt { return &r.AreaLife }, of(func(g data.Spell) int32 { return int32(g.AreaDuration) })),
		damage(num("damage_min", "", 0, mod.SpellMaxDamage, func(r *mod.SpellRow) *mod.SpellInt { return &r.DamageMin }, of(func(g data.Spell) int32 { return int32(g.DamageMin) }))),
		damage(num("damage_max", "", 0, mod.SpellMaxDamage, func(r *mod.SpellRow) *mod.SpellInt { return &r.DamageMax }, of(func(g data.Spell) int32 { return int32(g.DamageMax) }))),
		damage(fieldRow[mod.SpellRow]{key: "damage", set: func(at *spellAt) error {
			lo, hi, ok := strings.Cut(at.value, "-")
			a, errA := strconv.ParseInt(strings.TrimSpace(lo), 10, 32)
			b, errB := strconv.ParseInt(strings.TrimSpace(hi), 10, 32)
			if !ok || errA != nil || errB != nil {
				return wordErr("editor.err.spell.minmax", at.value)
			}
			at.r.DamageMin = mod.SpellInt{Set: true, Val: int32(a), Line: at.r.DamageMin.Line}
			at.r.DamageMax = mod.SpellInt{Set: true, Val: int32(b), Line: at.r.DamageMax.Line}
			return nil
		}}),
		{key: "damage_", show: showSpellDamage},
		position,
	}
	rows = append(append(rows, spellPictureRows()...), fieldRow[mod.SpellRow]{key: mod.OffField, word: "state", help: "off.help", show: func(at *spellAt) shown {
		v := int64(1)
		if at.r.Off.Set && at.r.Off.Val {
			v = 2
		}
		return at.choice(v, at.x.wordChoice(1, "editor.spells.on"), at.x.wordChoice(2, "editor.spells.off"))
	}, set: func(at *spellAt) error {
		n, err := at.whole(1, 2, wordErr("editor.err.spell.choice", mod.OffField, at.value))
		if err != nil {
			return err
		}
		line := at.r.Off.Line
		if at.r.Off = (mod.SpellBool{}); n == 2 {
			at.r.Off, at.r.BookPosition = mod.SpellBool{Set: true, Val: true, Line: line}, mod.SpellInt{}
		}
		return nil
	}})
	for i := range (mod.SpellGlobal{}).Formulas() {
		f := rules.SpellFormula(i)
		rows = append(rows, fieldRow[mod.SpellRow]{key: f.String(), show: func(at *spellAt) shown {
			t, ok := spellTableOf(at.spellTables(at.id), f.String())
			return at.only(ok && at.every, func() shown { return shown{at.s.spellTableText(t, at.prefix)} })
		}, set: func(at *spellAt) error {
			return setSpellTable(at.spellTable(), &at.d.Spells, at.id, f, -1, at.value)
		}}, fieldRow[mod.SpellRow]{key: f.String() + ".", set: func(at *spellAt) error {
			n, err := strconv.Atoi(at.rest)
			if err != nil || n < 0 {
				return wordErr("editor.err.spell.nofield", f.String()+"."+at.rest)
			}
			return setSpellTable(at.spellTable(), &at.d.Spells, at.id, f, n, at.value)
		}})
	}
	return rows
}

func spellIntText(v mod.SpellInt) string {
	if !v.Set {
		return ""
	}
	return strconv.Itoa(int(v.Val))
}

// spellPictureRows are a spell's pictures: a file picker each, the registry
// rows they draw by, what the page keeps, and the copy from the other game, or
// the line saying the mod names no install of it.
func spellPictureRows() []fieldRow[mod.SpellRow] {
	sheets := []string{"16a", "256"}
	return []fieldRow[mod.SpellRow]{
		spellPicture("icon", func(r *mod.SpellRow) string { return r.Icon.Path }, "png"),
		{key: "icon.look", show: func(at *spellAt) shown { return at.look(at.spellIcons()[uint16(at.spellNumber(at.id))]) }},
		spellPicture("cast", func(r *mod.SpellRow) string { return r.Cast.Path }, sheets...),
		spellPicture("burst", func(r *mod.SpellRow) string { return r.Burst.Path }, sheets...),
		spellSound("cast_sound", func(r *mod.SpellRow) string { return r.CastSound.Path }),
		spellSound("burst_sound", func(r *mod.SpellRow) string { return r.BurstSound.Path }),
		pictureSheetRow("cast", func(r *mod.SpellRow) **mod.SpellSheet { return &r.CastRow }),
		pictureSheetRow("burst", func(r *mod.SpellRow) **mod.SpellSheet { return &r.BurstRow }),
		{key: "imported", show: func(at *spellAt) shown {
			return at.only(at.r.Imported.Val, func() shown { return at.line(ui.NoteInfo, at.label()) })
		}, set: func(at *spellAt) error {
			at.r.Imported = mod.SpellBool{Set: true, Val: true, Line: at.r.Imported.Line}
			return nil
		}},
		{key: "kept", show: func(at *spellAt) shown {
			var kept []string
			for _, k := range []struct {
				key string
				set bool
			}{{"rays", at.r.Rays.Set}, {"effect", at.r.Effect != nil}, {"heal_hostile", at.r.HealHostile.Set}, {"self_cast", at.r.SelfCast.Set},
				{"area_hits", at.r.AreaHits.Set}} {
				if k.set {
					kept = append(kept, k.key)
				}
			}
			return at.x.keptLines(at.prefix, kept...)
		}},
		{key: strings.TrimPrefix(spellOtherGameKey, spellFieldPrefix), show: func(at *spellAt) shown {
			if _, ok := at.s.otherGameInstall(); !ok {
				return at.line(ui.NoteInfo, at.x.word("editor.spells.othergame.absent"))
			}
			return at.button()
		}, file: importOtherGameSpell},
		// A brought spell leaves the mod whole, its files with the last row
		// that names them.
		{key: "remove", off: true, show: func(at *spellAt) shown {
			return at.only(at.r.Brings(), at.action)
		}, set: func(at *spellAt) error {
			files := spellFiles(*at.r)
			at.d.Spells.Rows = slices.DeleteFunc(at.d.Spells.Rows, func(r mod.SpellRow) bool { return rules.SpellKey(r.Target) == rules.SpellKey(at.id) })
			for _, rel := range files {
				if !spellFileFree(at.d.Spells, rel) {
					continue
				}
				if err := at.k.drop(rel); err != nil {
					return err
				}
			}
			return nil
		}},
	}
}

// spellFiles are the pictures and sounds row r names.
func spellFiles(r mod.SpellRow) (out []string) {
	for _, p := range append(r.Pictures(), r.Sounds()...) {
		out = append(out, p.Picture.Path)
	}
	return out
}

// spellFileFree reports a draft asset of the spell folder no row of d names.
func spellFileFree(d mod.SpellData, rel string) bool {
	return mod.HeldDraft(rel) && strings.HasPrefix(namefold.ModTree(rel), mod.AssetsFolder+"/spells/") &&
		!slices.ContainsFunc(d.Rows, func(r mod.SpellRow) bool {
			return slices.ContainsFunc(spellFiles(r), func(o string) bool { return namesFile(rel, o) })
		})
}

// spellPicture is the picture field of a spell, chosen among files of pick.
func spellPicture(field string, of func(r *mod.SpellRow) string, pick ...string) fieldRow[mod.SpellRow] {
	return fieldRow[mod.SpellRow]{key: field, show: func(at *spellAt) shown { return at.typed(of(at.r), pick...) },
		set:  func(at *spellAt) error { setSpellPicture(at.r, field, mod.SpellPicture{}); return nil },
		file: func(at *spellAt) (pageImport, error) { return importSpellPicture(at, field) }}
}

// spellSound is the sound field of a brought spell, a spell of the game keeping
// the install's.
func spellSound(field string, of func(r *mod.SpellRow) string) fieldRow[mod.SpellRow] {
	row := spellPicture(field, of, "wav")
	picker := row.show
	row.show = func(at *spellAt) shown {
		return at.only(at.r.Brings(), func() shown { return picker(at) })
	}
	return row
}

// pictureSheetRow is the registry row the picture field draws by, shown while it
// has one.
func pictureSheetRow(field string, of func(r *mod.SpellRow) **mod.SpellSheet) fieldRow[mod.SpellRow] {
	return fieldRow[mod.SpellRow]{key: field + "_row", word: field, show: func(at *spellAt) shown {
		v := spellSheetText(*of(at.r))
		return at.only(v != "", func() shown { return at.data(v, fmt.Sprintf(at.x.word("editor.spells.sheetrow"), at.label(), v)) })
	}, set: func(at *spellAt) error {
		sheet, err := spellSheetOf(field+"_row", at.value)
		if err == nil {
			*of(at.r) = sheet
		}
		return err
	}}
}

// spellGlobalRows are the page's globals in the right column: each ratio, as n
// or n/d, and the book's cells; empty leaves one to the game.
func spellGlobalRows() []fieldRow[mod.SpellGlobal] {
	type globalAt = recordAt[mod.SpellGlobal]
	ratio := func(key, word string, of func(g *mod.SpellGlobal) *mod.SpellRatio) fieldRow[mod.SpellGlobal] {
		return fieldRow[mod.SpellGlobal]{key: key, word: word, help: "ratio", show: func(at *globalAt) shown {
			text := ""
			if v := of(at.r); v.Set {
				if text = strconv.FormatInt(v.Num, 10); v.Den != 1 {
					text = fmt.Sprintf("%d/%d", v.Num, v.Den)
				}
			}
			f := at.inherits(text, "1")
			f[0].Label, f[0].Column = fmt.Sprintf(at.x.word("editor.spells.multiplier"), at.label()), 1
			return f
		}, set: func(at *globalAt) error {
			v := of(at.r)
			if at.value == "" {
				*v = mod.SpellRatio{}
				return nil
			}
			n, d, cut := strings.Cut(at.value, "/")
			num, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
			den := int64(1)
			if err == nil && cut {
				den, err = strconv.ParseInt(strings.TrimSpace(d), 10, 64)
			}
			if err != nil || den <= 0 || num <= 0 || num > mod.SpellMaxRatio || den > mod.SpellMaxRatio {
				return wordErr("editor.err.spell.ratio", key, at.value)
			}
			*v = mod.SpellRatio{Set: true, Num: num, Den: den, Line: v.Line}
			return nil
		}}
	}
	return []fieldRow[mod.SpellGlobal]{
		ratio("damage_mul", "damage", func(g *mod.SpellGlobal) *mod.SpellRatio { return &g.Damage }),
		ratio("heal_mul", "heal", func(g *mod.SpellGlobal) *mod.SpellRatio { return &g.Heal }),
		ratio("mana_mul", "mana", func(g *mod.SpellGlobal) *mod.SpellRatio { return &g.Mana }),
		ratio("range_mul", "range", func(g *mod.SpellGlobal) *mod.SpellRatio { return &g.Range }),
		ratio("radius_mul", "radius", func(g *mod.SpellGlobal) *mod.SpellRatio { return &g.Radius }),
		ratio("duration_mul", "duration", func(g *mod.SpellGlobal) *mod.SpellRatio { return &g.Duration }),
		{key: "book_size", word: "booksize", show: func(at *globalAt) shown {
			f := withBounds(at.inherits(spellIntText(at.r.BookSize), strconv.Itoa(rules.GameProfile(at.spellGame()).BookSize)), 1, int64(rules.SpellBookPositions()))
			f[0].Column = 1
			return f
		}, set: func(at *globalAt) error { return setSpellInt(&at.r.BookSize, "book_size", at.value) }},
	}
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

// bookGesture is a gesture on the mod's book, a step of its own or a choice:
// "choose N", "move N M", "add V N" from the catalog, "remove N", and "remove"
// for the chosen spell. The page then says what the step wrote.
func bookGesture(at *fieldAt) (*ui.InspectionDocument, error) {
	s, x, g := at.s, at.x, at.spellGame()
	if err := s.modPageGate(); err != nil {
		return nil, err
	}
	catalog := rules.SpellCatalog()
	gone := wordErr("editor.spells.err.gone", at.value)
	rows, err := at.spellsBook()
	if err != nil {
		return nil, err
	}
	// cell is the catalog name of the spell at book cell word n, from 1.
	cell := func(word string) (string, bool) {
		n, err := strconv.Atoi(word)
		if err != nil || n < 1 || n > len(rows) || rows[n-1] == 0 {
			return "", false
		}
		spell, ok := rules.GameSpellOf(g, int(rows[n-1]))
		return spell.Name, ok
	}
	position := func(word string) (int, bool) {
		n, err := strconv.Atoi(word)
		return n, err == nil && n >= 1 && n <= len(rows)
	}
	var touched []string
	var edit func(d *mod.SpellData)
	words := strings.Fields(at.value)
	switch {
	case len(words) == 2 && words[0] == "choose":
		if name, ok := cell(words[1]); ok {
			s.spell = name
		}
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
		edit = func(d *mod.SpellData) {
			placeSpell(d, g, name, to)
			if held {
				placeSpell(d, g, other, from)
			}
		}
		s.spell = name
	case len(words) == 3 && words[0] == "add":
		v, err := strconv.Atoi(words[1])
		to, in := position(words[2])
		if err != nil || v < 1 || v > len(catalog) || !in {
			return nil, gone
		}
		name := catalog[v-1]
		if at.spellNumber(name) == 0 {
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
		edit = func(d *mod.SpellData) {
			if held {
				takeSpellOut(d, out)
			}
			placeSpell(d, g, name, to)
		}
		s.spell = name
	case len(words) == 3 && words[0] == "remove", at.value == "remove":
		name := s.spell
		if len(words) == 3 {
			var ok bool
			if name, ok = cell(words[1]); !ok {
				return nil, gone
			}
		} else if id := at.spellNumber(name); id == 0 || !slices.Contains(rows, uint16(id)) {
			return nil, wordErr("editor.spells.err.notinbook")
		}
		touched = []string{name}
		edit = func(d *mod.SpellData) { takeSpellOut(d, name) }
	default:
		return nil, gone
	}
	doc, err := s.editKind(func(k kindFiles) error {
		return at.page.edits(k, nil, func(d *mod.Data) error { edit(&d.Spells); return nil })
	})
	if err != nil {
		return nil, err
	}
	if after, err := s.heldRows(s.workspace.Project, nil, mod.SpellsFile); err == nil {
		var parts []string
		for _, name := range touched {
			parts = append(parts, spellRowText(after.Spells, name, x.word("editor.spells.asgame")))
		}
		s.saveNote = fmt.Sprintf(x.word("editor.spells.written"), strings.Join(parts, "; "))
	}
	return doc, nil
}

// spellsHold ends a step on the spells file: a row left setting nothing leaves
// the file, and the rows must pass the game's checks for a mod's spell rows and
// its book.
func spellsHold(k kindFiles, d *mod.Data) error {
	base := k.s.inspector.contextBase().table
	d.Spells.Rows = slices.DeleteFunc(d.Spells.Rows, func(r mod.SpellRow) bool { return r.Bare() })
	if _, err := spellsBook(base, d.Spells); err != nil {
		return err
	}
	base = base.BringSpells(d.Spells)
	if spells, err := data.LoadSpells(base.Spells); err == nil && len(spells) > 0 {
		for _, r := range d.Spells.Rows {
			if _, msg := mapload.ModSpellRefusal(base, r); msg != "" {
				return wordErr("editor.err.library", msg)
			}
		}
	}
	k.s.saveNote = ""
	return nil
}

// setSpellInt sets the number dst of field to the typed value; empty leaves it
// to the game.
func setSpellInt(dst *mod.SpellInt, field, value string) error {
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

// spellDamageSums are the school skill plus Mind sums the damage line shows.
var spellDamageSums = []int32{30, 60, 100, 130}

// showSpellDamage lays a spell's damage out as its formula beside the two base
// columns: the constants of the formula read-only, the tables the row replaces
// them with, and the damage at a few sums of school skill and Mind.
func showSpellDamage(at *spellAt) shown {
	x, g := at.x, at.d.Spells.Global
	pairs, ok := mapload.ModSpellDamage(at.spellTable(), at.d.Spells, at.r.Target, spellDamageSums)
	if !ok {
		return nil
	}
	var out shown
	for _, c := range []string{"offset", "step", "cap"} {
		word := "editor.spells.damage_" + c
		line := x.dataLine(at.key+c, "", x.word(word)+": "+x.word(word+".value"))
		line.Meaning = x.word(word + ".help")
		out = append(out, line)
	}
	if at.r.DamageFactor.Set || at.r.Power.Set || g.DamageFactor.Set || g.Power.Set {
		out = append(out, x.pageLine(ui.NoteInfo, at.key+"tables", "", x.word("editor.spells.damage_tables")))
	}
	line := ""
	for i, p := range pairs {
		if i > 0 {
			line += "; "
		}
		line += fmt.Sprintf("%d: %d-%d", spellDamageSums[i], p[0], p[1])
	}
	return append(out, x.dataLine(at.key+"result", line, fmt.Sprintf(x.word("editor.spells.damage_result"), line)))
}

// completeDamagePair gives a row holding one damage column the game's value
// for the other, raised or lowered to keep the pair in order: the file keeps the pair
// whole. Both columns empty leave the damage to the game.
func completeDamagePair(base *mapload.Table, name string, r *mod.SpellRow) {
	if r.DamageMin.Set == r.DamageMax.Set {
		return
	}
	spells, err := data.LoadSpells(base.Spells)
	n, ok := mapload.ModSpellNumber(base, name)
	if err != nil || !ok || n < 1 || int(n) > len(spells) {
		return
	}
	if !r.DamageMin.Set {
		r.DamageMin = mod.SpellInt{Set: true, Val: min(spells[n-1].DamageMin, r.DamageMax.Val)}
	}
	if !r.DamageMax.Set {
		r.DamageMax = mod.SpellInt{Set: true, Val: max(spells[n-1].DamageMax, r.DamageMin.Val)}
	}
}
