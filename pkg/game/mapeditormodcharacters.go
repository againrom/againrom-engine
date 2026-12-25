package game

import (
	"cmp"
	"fmt"
	"image"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

func (s *mapInspectionEdits) characterSources(key, label, meaning string) ui.InspectionField {
	x := s.inspector
	choices, _ := x.identityChoices(s.mission())
	f := ui.InspectionField{Key: key, Label: label, Meaning: meaning,
		Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.characters.choose."+key)}}
	base := x.contextBase().table
	for _, c := range choices {
		id, ok := x.identityOf(c.Value)
		if !ok || base == nil || id.Row <= 0 || !s.templateSource(base, id, key == "change") {
			continue
		}
		f.Choices = append(f.Choices, c)
	}
	f.Groups, f.Pictures, f.IconTip = x.identityGroups(f.Choices[1:]), s.identityPictures, true
	return f
}

func (s *mapInspectionEdits) characterFace(key string, r mod.CharacterRow) ui.InspectionField {
	x := s.inspector
	f := ui.InspectionField{Key: key, Label: x.word("editor.characters.face"), Meaning: x.word("editor.characters.face.hint"), IconTip: true, Strip: true,
		Value: int64(r.Face), Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.characters.inherit")}}
	t := x.table
	if r.Target != "" {
		t = x.contextBase().table
	}
	if t == nil || t.Humans == nil {
		return f
	}
	name := r.Row
	if r.Target != "" {
		name = r.Target
	}
	rows := characterRows(t.Humans, name)
	if len(rows) == 0 {
		return f
	}
	if r.Kind != "" {
		if row, ok := characterKindRow(t.Humans, r.Kind, t.Humans.EntryName(rows[0])); ok {
			rows = []int{row}
		}
	}
	d, err := data.NewHumanDef(t.Humans.EntryName(rows[0]), t.Humans.EntryParams(rows[0]))
	if err != nil {
		return f
	}
	dir, face := data.FigureFor(d.TypeID, d.Face, d.Gender)
	f.Choices = append(f.Choices, x.figureFaceChoices(dir)...)
	f.Icons = maps.Clone(x.recordPictures[fmt.Sprintf("face:%s", dir)])
	if f.Icons == nil {
		f.Icons = map[int64]*image.RGBA{}
	}
	f.Icons[0] = f.Icons[int64(face)]
	s.addModDolls(&f, dir)
	return f
}

// addModDolls adds to the face choice f one choice per doll of the open mod
// drawn in figure folder dir, with its picture from the mod's own bytes, read
// on every call so a doll added or removed shows at once.
func (s *mapInspectionEdits) addModDolls(f *ui.InspectionField, dir data.FigureDir) {
	project, err := s.projectOrOpen()
	if err != nil {
		return
	}
	held, err := s.heldRows(project, nil, mod.DollsFile)
	if err != nil {
		return
	}
	for _, d := range held.Dolls.Dolls {
		face := int64(d.Face)
		if d.Figure != string(dir) || slices.ContainsFunc(f.Choices, func(c ui.InspectionChoice) bool { return c.Value == face }) {
			continue
		}
		f.Choices = append(f.Choices, s.inspector.textChoice(face, strconv.Itoa(int(d.Face))))
		if pic, err := modPictureRGBA(d.PictureBytes, dollPictureRule()); err == nil {
			f.Icons[face] = pic
		}
	}
}

// charactersPlaced puts the companion fields of the page's fields out, from
// the first on, under the character that is a companion.
func charactersPlaced(at *fieldAt, out shown) shown {
	first := slices.IndexFunc(out, func(f ui.InspectionField) bool {
		return f.Key == companionsAddKey || strings.HasPrefix(f.Key, "join.")
	})
	return characterCompanionFields(slices.Clip(out[:first]), at.s.heroCompanionFields(out[first:]))
}

// headings are the headings of the page's character rows.
func (at *fieldAt) headings() []string {
	return once(at, "headings", func() []string { return at.s.characterHeadings(at.d.Characters.Rows) })
}

// heroJoins are the starting hero and the install's own companions of the
// join catalog; none for the first game.
func (s *mapInspectionEdits) heroJoins() (int, []int) {
	return newTownInstall(s.inspector.table, data.BodyList{}, Campaign{}, nil).joins().heroCompanions()
}

// heroCompanionFields puts the install's own companions of a game whose party
// has a starting hero (the second game's Iglez and Daina, the join rows of its
// edition) under that hero as read-only lines, ahead of comp, whose joins
// the group already holds; the first game has none and comp stays as it is.
func (s *mapInspectionEdits) heroCompanionFields(comp []ui.InspectionField) []ui.InspectionField {
	x := s.inspector
	hero, ids := s.heroJoins()
	if len(ids) == 0 {
		return comp
	}
	group := s.characterLabel(hero)
	out := []ui.InspectionField{x.pageLine(ui.NoteNone, "install.head", group, x.word("editor.companions.companion"))}
	for _, id := range ids {
		out = append(out, x.pageLine(ui.NoteInfo, "install."+strconv.Itoa(id), group, s.characterLabel(id)))
	}
	for _, f := range comp {
		if f.Group == group && strings.HasSuffix(f.Key, ".head") {
			continue
		}
		out = append(out, f)
	}
	return out
}

// characterHeadings are the character rows' headings: the row's own name, a
// changed game character's target, and a place number where two would read
// alike.
func (s *mapInspectionEdits) characterHeadings(rows []mod.CharacterRow) []string {
	x := s.inspector
	heads, same := make([]string, len(rows)), map[string]int{}
	for i, r := range rows {
		name := r.Name
		if name == "" {
			name = fmt.Sprintf(x.word("editor.characters.default"), i+1)
			if r.Target != "" {
				name = r.Target
			}
		}
		if r.Target != "" {
			name = fmt.Sprintf(x.word("editor.characters.changed"), name)
		}
		heads[i], same[name] = name, same[name]+1
	}
	for i := range heads {
		if same[heads[i]] > 1 {
			heads[i] = fmt.Sprintf("%s (%d)", heads[i], i+1)
		}
	}
	return heads
}

// companionGroup is the character heading a companion join shows under: the
// row of the character it names, else, where the game's party has a starting hero, that hero's label, else
// the game character's own label.
func (s *mapInspectionEdits) companionGroup(rows []mod.CharacterRow, groups []string, j mod.CompanionJoin) string {
	x := s.inspector
	base := x.contextBase().table
	if base == nil {
		base = x.table
	}
	if base != nil && base.Humans != nil {
		if name := x.npcRowName(int64(j.Companion)); name != "" {
			for i, r := range rows {
				target := r.Target
				if target == "" {
					target = r.Row
				}
				if target != "" && slices.ContainsFunc(characterRows(base.Humans, target), func(row int) bool {
					return data.SameName(base.Humans.EntryName(row), name)
				}) {
					return groups[i]
				}
			}
		}
	}
	if hero, _ := s.heroJoins(); hero != 0 {
		return s.characterLabel(hero)
	}
	return s.characterLabel(j.Companion)
}

// characterCompanionFields places the companion fields under the character
// row they belong to, and after the rows no character holds.
func characterCompanionFields(out, comp []ui.InspectionField) []ui.InspectionField {
	var order []string
	groups := map[string][]ui.InspectionField{}
	var top []ui.InspectionField
	for _, f := range comp {
		if f.Group == "" {
			top = append(top, f)
			continue
		}
		if _, ok := groups[f.Group]; !ok {
			order = append(order, f.Group)
		}
		groups[f.Group] = append(groups[f.Group], f)
	}
	for _, g := range order {
		at := -1
		for i := range out {
			if out[i].Group == g {
				at = i
			}
		}
		if at < 0 {
			continue
		}
		list := groups[g]
		delete(groups, g)
		next := make([]ui.InspectionField, 0, len(out)+len(list))
		next = append(next, out[:at+1]...)
		next = append(next, list...)
		next = append(next, out[at+1:]...)
		out = next
	}
	for _, g := range order {
		out = append(out, groups[g]...)
	}
	return append(out, top...)
}

// templateSource reports that id is a row a Characters choice offers: a
// person's row, and for a change of a game character a creature's too.
func (s *mapInspectionEdits) templateSource(base *mapload.Table, id mapload.Identity, change bool) bool {
	tg := templateKindTarget[id.Kind]
	rows := tg.rows(base)
	return (change || !tg.changeOnly) && rows != nil && id.Row < rows.Len()
}

// creatureTarget reports that the edit r names creature rows: its target is
// no person's row but a Units row's.
func (s *mapInspectionEdits) creatureTarget(r mod.CharacterRow) bool {
	t := s.inspector.contextBase().table
	return r.Target != "" && t != nil && t.Humans != nil && t.Units != nil &&
		len(characterRows(t.Humans, r.Target)) == 0 && len(characterRows(t.Units, r.Target)) != 0
}

// templateGold is the gold the open mod's unit template gives a unit placed
// as id: the last change of a definition row of that unit that sets it; 0
// when no mod is open or the template sets none. Gold is a value of the unit's
// own loot record in a map, which no definition row holds, so it applies at
// placement only.
func (s *mapInspectionEdits) templateGold(id mapload.Identity) int32 {
	if s.workspace == nil || s.workspace.Project == nil {
		return 0
	}
	base := s.inspector.contextBase().table
	if base == nil {
		return 0
	}
	rows := templateKindTarget[id.Kind].rows(base)
	if rows == nil || id.Row < 1 || id.Row >= rows.Len() {
		return 0
	}
	held, err := s.heldRows(s.workspace.Project, s.characterNames, mod.CharactersFile)
	if err != nil {
		return 0
	}
	var gold int32
	for _, r := range held.Characters.Rows {
		if r.Target != "" && r.Gold != 0 && slices.Contains(characterRows(rows, r.Target), id.Row) {
			gold = r.Gold
		}
	}
	return gold
}

type characterAt = recordAt[mod.CharacterRow]

// charactersRows is the Characters page: its adders, its character rows and
// the companion rows under them. A companion join the campaign cannot run is
// refused before a save.
var charactersRows = pageRows{files: heldFiles(mod.CharactersFile, mod.CompanionsFile), save: "editor.companions.err.save",
	writes:  append(characterFiles(), mod.CompanionsFile),
	text:    func(s *mapInspectionEdits) rowText { return s.characterNames },
	check:   func(s *mapInspectionEdits, held mod.Data) error { return companionsRows.check(s, held) },
	arrange: charactersPlaced,
	records: []pageRecords{
		&recordKind[mod.Data]{words: "editor.characters.", find: pageData, gone: characterGone, writes: characterFiles(), rows: []fieldRow[mod.Data]{
			{key: "begin", word: "add", press: characterAdding(true), show: func(at *pageAt) shown { return at.only(!at.charactersOpen(), at.action) }},
			{key: "new", word: "add", set: newCharacter, show: func(at *pageAt) shown { return at.only(at.charactersOpen(), at.characterChoice) }},
			{key: "change", set: newCharacter, show: func(at *pageAt) shown { return at.only(at.charactersOpen(), at.characterChoice) }},
			{key: "cancel", press: characterAdding(false), show: func(at *pageAt) shown { return at.only(at.s.characterAdding, at.action) }},
		}},
		&recordKind[mod.CharacterRow]{pageKind: pageKind{name: "character"}, words: "editor.characters.", gone: characterGone, writes: characterFiles(),
			list:  func(at *fieldAt) *[]mod.CharacterRow { return &at.d.Characters.Rows },
			isOff: func(r *mod.CharacterRow) bool { return r.Off },
			head:  func(at *characterAt) string { return at.headings()[at.i] },
			rows: slices.Concat([]fieldRow[mod.CharacterRow]{
				{key: "name.", spaces: true, set: setCharacterName, show: func(at *characterAt) shown {
					if at.r.Target != "" && at.r.NameKey == "" {
						at.hint = "editor.characters.name.inherit.hint"
					}
					return at.only(!at.s.creatureTarget(*at.r), func() shown {
						return at.langs(func(l string) string { return at.d.Strings[l][at.r.NameKey] })
					})
				}},
				{key: "face", show: func(at *characterAt) shown {
					return at.only(!at.s.creatureTarget(*at.r), func() shown { return shown{at.s.characterFace(at.key, *at.r)} })
				}, set: templateSetter(func(at *characterAt) error {
					n, err := strconv.ParseInt(at.value, 10, 32)
					if err != nil || !hasChoice(at.s.characterFace(at.key, *at.r), n) {
						return at.gone
					}
					at.r.Face = int32(n)
					return nil
				})},
			}, templateRows(), []fieldRow[mod.CharacterRow]{{key: "remove", off: true, show: (*characterAt).action, set: removeCharacter}}),
		},
		joinRecords(func(at *joinAt) string {
			return at.s.companionGroup(at.d.Characters.Rows, at.headings(), *at.r)
		}, fieldRow[mod.CompanionJoin]{key: "head", word: "companion", help: "editor.characters.companions", off: true, show: func(at *joinAt) shown {
			// Each group of conditions is headed once.
			heads, group := once(&at.fieldAt, "heads", func() map[string]bool { return map[string]bool{} }), at.kind.head(at)
			if heads[group] {
				return nil
			}
			heads[group] = true
			head := at.line(ui.NoteNone, at.label())
			head[0].Label, head[0].Meaning = at.label(), at.help()
			return head
		}}),
		joinAdder,
	}}

func characterGone(string) error { return wordErr("editor.characters.err.gone") }

// characterAdding shows or hides the choices of a character to add.
func characterAdding(on bool) func(at *fieldAt) (*ui.InspectionDocument, error) {
	return func(at *fieldAt) (*ui.InspectionDocument, error) {
		err := at.s.modPageGate()
		if err == nil {
			at.s.characterAdding = on
		}
		return nil, err
	}
}

// charactersOpen reports that the page shows its choices of a character to
// add.
func (at *fieldAt) charactersOpen() bool {
	return at.s.characterAdding || len(at.d.Characters.Rows) != 0
}

// characterChoice is the choice of a character to add or change.
func (at *fieldAt) characterChoice() shown {
	return shown{at.s.characterSources(at.key, at.label(), at.help())}
}

// hasChoice reports that v is a choice of f.
func hasChoice(f ui.InspectionField, v int64) bool {
	return slices.ContainsFunc(f.Choices, func(c ui.InspectionChoice) bool { return c.Value == v })
}

// templateSetter is set of a character's row; a changed game character's goes
// when it changes nothing.
func templateSetter(set func(at *characterAt) error) func(at *characterAt) error {
	return func(at *characterAt) error {
		if err := set(at); err != nil || at.r.Target == "" || at.r.Changes() {
			return err
		}
		return removeRecord(at)
	}
}

// templateRows are the rows of a unit template on a game character's change. A
// zero or unchosen row leaves the game's value.
func templateRows() []fieldRow[mod.CharacterRow] {
	changes := func(r *mod.CharacterRow) bool { return r.Target != "" }
	number := func(key, word, help string, most int64, of func(r *mod.CharacterRow) *int32) fieldRow[mod.CharacterRow] {
		return fieldRow[mod.CharacterRow]{key: key, word: word, help: help, when: changes,
			show: func(at *characterAt) shown { return at.choice(int64(*of(at.r))) },
			set: templateSetter(func(at *characterAt) error {
				n, err := strconv.ParseInt(at.value, 10, 64)
				if err != nil || n < 0 || n > most {
					return at.gone
				}
				*of(at.r) = int32(n)
				return nil
			})}
	}
	var out []fieldRow[mod.CharacterRow]
	for i, key := range mod.AdjustStats {
		out = append(out, number(key, "editor.unit.override."+key, "editor.characters.stat.hint", int64(mod.AdjustMost), func(r *mod.CharacterRow) *int32 { return &r.Stats[i] }))
	}
	for _, f := range lift(func(r *mod.CharacterRow) *mod.RowGear { return &r.RowGear }, slices.Concat(gearRows(), gearListRows("pack", "editor.mod.adjustpack", func(g *mod.RowGear) *[]string { return &g.Pack }))) {
		show := f.show
		f.when, f.set = changes, templateSetter(f.set)
		// A row without a show of its own is an action alone.
		if show != nil {
			f.show = func(at *characterAt) shown {
				out := show(at)
				for i := range out {
					out[i].Meaning = cmp.Or(out[i].Meaning, at.x.word("editor.characters.gear.hint"))
				}
				return out
			}
		}
		out = append(out, f)
	}
	return append(out, number("gold", "editor.mod.gold", "editor.characters.gold.hint", mod.MaxTemplateGold, func(r *mod.CharacterRow) *int32 { return &r.Gold }))
}

// newCharacter adds a character made from the one chosen, or a change of the
// game's own.
func newCharacter(at *pageAt) error {
	if at.value == "0" {
		return nil
	}
	s, d := at.s, &at.d.Characters
	n, err := strconv.ParseInt(at.value, 10, 64)
	choices := s.characterSources(at.key, "", "")
	choices.Choices = choices.Choices[1:]
	if err != nil || !hasChoice(choices, n) {
		return at.gone
	}
	id, _ := at.x.identityOf(n)
	tg := templateKindTarget[id.Kind]
	base := tg.rows(at.x.contextBase().table)
	r := mod.CharacterRow{}
	if at.key == "new" {
		r.Key = mod.RecordKey("character", func(key string) bool {
			return slices.ContainsFunc(d.Rows, func(c mod.CharacterRow) bool { return c.Key == key }) ||
				slices.ContainsFunc(s.modCharacters(), func(c mod.Character) bool { return c.Key == key })
		})
		r.Row = base.EntryName(id.Row)
		values := map[string]string{}
		for _, l := range textLanguages() {
			values[l] = fmt.Sprintf(words.For(l).Text("editor.characters.default"), len(d.Rows)+1)
		}
		r.NameKey = newModText(at.d.Strings, "character.name", values)
	} else {
		r.Target = base.EntryName(id.Row)
		if slices.ContainsFunc(d.Rows, func(c mod.CharacterRow) bool { return data.SameName(c.Target, r.Target) }) {
			return wordErr("editor.characters.err.changed")
		}
		if err := tg.seed(&r, r.Target, base.EntryParams(id.Row)); err != nil {
			return err
		}
	}
	d.Rows = append(d.Rows, r)
	s.characterAdding = false
	return nil
}

// removeCharacter takes the row out; one a mission's party names stays.
func removeCharacter(at *characterAt) error {
	for _, m := range at.project.Missions {
		if at.r.Key != "" && slices.ContainsFunc(m.Party, func(g mod.GuestMember) bool { return g.Character == at.r.Key }) {
			return wordErr("editor.characters.err.used", cmp.Or(m.Title, m.Key), m.Number)
		}
	}
	return removeRecord(at)
}

// setCharacterName writes the character's name in the language of the key. A
// name another row or file cites is not changed under it.
func setCharacterName(at *characterAt) error {
	return langText{gone: at.gone,
		bad: func(_, value string) error {
			if n := utf8.RuneCountInString(value); n == 0 || n > 40 || strings.TrimSpace(value) == "" {
				return wordErr("editor.characters.err.name")
			}
			return nil
		},
		store: keyText{sets: at.d.Strings, key: &at.r.NameKey, base: "character.name",
			shared: func(key string) bool {
				rows := *at.list
				cites := func(c mod.CharacterRow) bool { return c.NameKey == key }
				return slices.ContainsFunc(rows[:at.i], cites) || slices.ContainsFunc(rows[at.i+1:], cites) ||
					at.s.keyCitedElsewhere(at.project, key, mod.CharactersFile)
			},
			seed: func(lang string) string {
				if lang != at.rest && at.r.Target != "" && lang == at.x.pageLanguage() {
					return at.s.gameCharacterName(at.r.Target)
				}
				return ""
			}}.set,
	}.set(at.rest, at.value)
}

// characterFiles are the characters file and the strings files of its names.
func characterFiles() []string { return append([]string{mod.CharactersFile}, textFiles()...) }

// characterNames is the characters page's rowText.
func (s *mapInspectionEdits) characterNames(d *editorModDocument) (func(key string) (string, bool), error) {
	return d.textLookup(s.inspector.pageLanguage())
}

// gameCharacterName is the name the install gives the game character whose
// definition row is target, in UTF-8: its npcnames line, else the row's name.
func (s *mapInspectionEdits) gameCharacterName(target string) string {
	x := s.inspector
	base := x.contextBase().table.Humans
	s.mission()
	for _, id := range x.identities {
		if id.Kind == mapload.UnitCreature || id.Row <= 0 || id.Row >= base.Len() || !data.SameName(base.EntryName(id.Row), target) {
			continue
		}
		if e, ok := x.table.NPCCatalog.Entry(id.NPC); ok {
			return x.npcName(e, nil)
		}
	}
	return target
}
