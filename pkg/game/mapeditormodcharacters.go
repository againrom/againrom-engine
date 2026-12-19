package game

import (
	"errors"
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
		if pic, err := decodeDollPreview(d.PictureBytes); err == nil {
			f.Icons[face] = pic
		}
	}
}

// charactersFields is the Characters page: the mod's characters, each with
// the companion fields of the character that is a companion.
func (s *mapInspectionEdits) charactersFields() []ui.InspectionField {
	out := s.characterRowFields()
	if len(out) == 1 && out[0].Key == "error" {
		return out
	}
	read, err := s.heldRows(s.workspace.Project, s.characterNames, mod.CharactersFile)
	if err != nil {
		return out
	}
	rows := read.Characters.Rows
	groups := s.characterHeadings(rows)
	comp := s.companionsFieldsUnder(func(j mod.CompanionJoin) string {
		return s.companionGroup(rows, groups, j)
	})
	comp = s.heroCompanionFields(comp)
	if len(comp) == 0 {
		return out
	}
	return characterCompanionFields(out, comp)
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
					return base.Humans.EntryName(row) == name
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

func (s *mapInspectionEdits) characterRowFields() []ui.InspectionField {
	x := s.inspector
	if !s.modPageHolds() {
		return nil
	}
	read, err := s.heldRows(s.workspace.Project, s.characterNames, mod.CharactersFile)
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	rows := read.Characters
	if len(rows.Rows) == 0 && !s.characterAdding {
		return []ui.InspectionField{{Key: "begin", Label: x.word("editor.characters.add"),
			Meaning: x.word("editor.characters.add.hint"), Action: true, Column: 1}}
	}
	out := []ui.InspectionField{s.characterSources("new", x.word("editor.characters.add"), x.word("editor.characters.add.hint")),
		s.characterSources("change", x.word("editor.characters.change"), x.word("editor.characters.change.hint"))}
	if s.characterAdding {
		out = append(out, ui.InspectionField{Key: "cancel", Label: x.word("editor.characters.cancel"),
			Meaning: x.word("editor.characters.cancel.hint"), Action: true, Column: 1})
	}
	if read, err = s.heldRows(s.workspace.Project, nil, textFiles()...); err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	sets := read.Strings
	heads := s.characterHeadings(rows.Rows)
	for i, r := range rows.Rows {
		prefix := "character." + strconv.Itoa(i) + "."
		name := heads[i]
		start := len(out)
		if !r.Off {
			hint := x.word("editor.characters.name.hint")
			if r.Target != "" && r.NameKey == "" {
				hint = x.word("editor.characters.name.inherit.hint")
			}
			creature := s.creatureTarget(r)
			if !creature {
				out = append(out, langTextPair(x.editorTextLanguage(), prefix+"name", x.word("editor.characters.name"), hint, func(l string) string { return sets[l][r.NameKey] }, 0)...)
				out = append(out, s.characterFace(prefix+"face", r))
			}
			if r.Target != "" {
				out = append(out, s.characterTemplateFields(prefix, r)...)
			}
		}
		out = append(out, ui.InspectionField{Key: prefix + "remove", Label: x.word("editor.characters.remove"),
			Meaning: x.word("editor.characters.remove.hint"), Action: true, Column: 1})
		for j := start; j < len(out); j++ {
			out[j].Group = name
		}
	}
	return out
}

// templateSource reports that id is a row a Characters choice offers: a
// person's row, and for a change of a game character a creature's too.
func (s *mapInspectionEdits) templateSource(base *mapload.Table, id mapload.Identity, change bool) bool {
	if id.Kind == mapload.UnitCreature {
		return change && base.Units != nil && id.Row < base.Units.Len()
	}
	return base.Humans != nil && id.Row < base.Humans.Len()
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
	rows := base.Humans
	if id.Kind == mapload.UnitCreature {
		rows = base.Units
	}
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

// characterTemplateFields are the rows of a unit template on a game character's
// change: the four statistics, the gear rows of a mission row (weapon, shield,
// armour and the bag, over the install's items and the mod's own) and the gold
// a unit of its rows is placed with. A zero or unchosen row leaves the game's
// value.
func (s *mapInspectionEdits) characterTemplateFields(prefix string, r mod.CharacterRow) []ui.InspectionField {
	x := s.inspector
	var out []ui.InspectionField
	for i, key := range mod.AdjustStats {
		out = append(out, ui.InspectionField{Key: prefix + key, Label: x.word("editor.unit.override." + key),
			Meaning: x.word("editor.characters.stat.hint"), Value: int64(r.Stats[i])})
	}
	for _, f := range s.gearFields(prefix, r.RowGear) {
		if !strings.HasPrefix(f.Key, prefix+"wear") {
			if f.Meaning == "" {
				f.Meaning = x.word("editor.characters.gear.hint")
			}
			out = append(out, f)
		}
	}
	return append(out, ui.InspectionField{Key: prefix + "gold", Label: x.word("editor.mod.gold"),
		Meaning: x.word("editor.characters.gold.hint"), Value: int64(r.Gold)})
}

// templateField reports that field is a row of characterTemplateFields.
func templateField(field string) bool {
	if field == "gold" || slices.Contains(mod.AdjustStats[:], field) {
		return true
	}
	for _, k := range []string{"weapon", "shield", "armour", "pack"} {
		if strings.HasPrefix(field, k) {
			return true
		}
	}
	return false
}

// setTemplateField sets one unit template row of r from its page value.
func (s *mapInspectionEdits) setTemplateField(r *mod.CharacterRow, field, value string) error {
	if r.Target == "" {
		return s.inspector.modGone("editor.characters.err.gone")
	}
	switch i := slices.Index(mod.AdjustStats[:], field); {
	case field == "gold" || i >= 0:
		n, err := strconv.ParseInt(value, 10, 64)
		hi := int64(mod.AdjustMost)
		if field == "gold" {
			hi = mod.MaxTemplateGold
		}
		if err != nil || n < 0 || n > hi {
			return s.inspector.modGone("editor.characters.err.gone")
		}
		if field == "gold" {
			r.Gold = int32(n)
		} else {
			r.Stats[i] = int32(n)
		}
		return nil
	}
	_, err := s.editGear(&r.RowGear, field, value)
	return err
}

func (s *mapInspectionEdits) setCharactersField(key, value string) (*ui.InspectionDocument, error) {
	return s.modPageEdit(key, value, func(k, _ string) (*ui.InspectionDocument, error) {
		if k == companionsAddKey || strings.HasPrefix(k, "join.") {
			return s.companionsEdit(k, value)
		}
		return s.charactersEdit(k, value)
	})
}

func (s *mapInspectionEdits) charactersEdit(key, value string) (*ui.InspectionDocument, error) {
	if key == "begin" || key == "cancel" {
		s.characterAdding = key == "begin"
		return nil, nil
	}
	doc, err := s.editKind(func(k kindFiles) error { return s.charactersDraft(k, key, value) })
	if err == nil && (key == "new" || key == "change") && value != "0" {
		s.characterAdding = false
	}
	return doc, err
}

// charactersRows is the Characters page written whole: its character rows
// and the companion rows under them, with a companion join the campaign
// cannot run refused before a save; a name keeps its spaces, as the page's
// field route gives it.
var charactersRows = pageRows{
	kinds: []pageKind{
		placedKind("character", func(d mod.Data) int { return len(d.Characters.Rows) }),
		placedKind("join", func(d mod.Data) int { return len(d.Companions.Joins) }),
	},
	draft:  (*mapInspectionEdits).charactersPageDraft,
	files:  heldFiles(mod.CharactersFile, mod.CompanionsFile),
	text:   func(s *mapInspectionEdits) rowText { return s.characterNames },
	spaces: true,
	save:   "editor.companions.err.save",
	check:  func(s *mapInspectionEdits, held mod.Data) error { return companionsRows.check(s, held) },
}

// charactersPageDraft writes one row of the Characters page: a companion
// row through the companions edit, any other through the character's.
func (s *mapInspectionEdits) charactersPageDraft(k kindFiles, key, value string) error {
	if key == companionsAddKey || strings.HasPrefix(key, "join.") {
		return s.companionsDraft(k, key, value)
	}
	return s.charactersDraft(k, key, value)
}

// charactersDraft is the Characters page's edit of key to value in the
// draft step k.
func (s *mapInspectionEdits) charactersDraft(k kindFiles, key, value string) error {
	gone := s.inspector.modGone("editor.characters.err.gone")
	return k.editRows(s.characterNames, characterFiles(), func(rows *mod.Data) error {
		return s.editCharacters(k, &rows.Characters, rows.Strings, key, value, gone)
	})
}

// characterFiles are the characters file and the strings files of its names.
func characterFiles() []string { return append([]string{mod.CharactersFile}, textFiles()...) }

// characterNames is the characters page's rowText.
func (s *mapInspectionEdits) characterNames(d *editorModDocument) (func(key string) (string, bool), error) {
	return d.textLookup(s.inspector.pageLanguage())
}

// editCharacters makes the page's edit of key to value on d and sets.
func (s *mapInspectionEdits) editCharacters(k kindFiles, d *mod.CharacterData, sets map[string]mod.Strings, key, value string, gone error) error {
	x := s.inspector
	if key == "new" || key == "change" {
		if value == "0" {
			return nil
		}
		n, err := strconv.ParseInt(value, 10, 64)
		choices := s.characterSources(key, "", "")
		if err != nil || !slices.ContainsFunc(choices.Choices[1:], func(c ui.InspectionChoice) bool { return c.Value == n }) {
			return gone
		}
		id, _ := x.identityOf(n)
		base := x.contextBase().table.Humans
		if id.Kind == mapload.UnitCreature {
			base = x.contextBase().table.Units
		}
		r := mod.CharacterRow{}
		if key == "new" {
			r.Key = mod.RecordKey("character", func(key string) bool {
				return slices.ContainsFunc(d.Rows, func(c mod.CharacterRow) bool { return c.Key == key }) ||
					slices.ContainsFunc(s.modCharacters(), func(c mod.Character) bool { return c.Key == key })
			})
			r.Row = base.EntryName(id.Row)
		} else {
			r.Target = base.EntryName(id.Row)
			if slices.ContainsFunc(d.Rows, func(c mod.CharacterRow) bool { return c.Target == r.Target }) {
				return errors.New(x.word("editor.characters.err.changed"))
			}
			if id.Kind == mapload.UnitCreature {
				def, err := data.NewUnitDef(r.Target, base.EntryParams(id.Row))
				if err != nil {
					return err
				}
				r.Stats[0] = max(1, min(mod.AdjustMost, def.Body))
			} else {
				def, err := data.NewHumanDef(r.Target, base.EntryParams(id.Row))
				if err != nil {
					return err
				}
				r.Face = max(1, min(mod.MaxFace, def.Face))
			}
		}
		if key == "new" {
			values := map[string]string{}
			for _, l := range textLanguages() {
				values[l] = fmt.Sprintf(words.For(l).Text("editor.characters.default"), len(d.Rows)+1)
			}
			r.NameKey = newModText(sets, "character.name", values)
		}
		d.Rows = append(d.Rows, r)
	} else {
		kind, i, field, ok := modRowKey(key)
		if !ok || kind != "character" || field == "" || i >= len(d.Rows) {
			return gone
		}
		r := &d.Rows[i]
		switch {
		case field == "remove":
			for _, m := range k.w.Project.Missions {
				if r.Key != "" && slices.ContainsFunc(m.Party, func(g mod.GuestMember) bool { return g.Character == r.Key }) {
					name := m.Title
					if name == "" {
						name = m.Key
					}
					return fmt.Errorf(x.word("editor.characters.err.used"), name, m.Number)
				}
			}
			d.Rows = slices.Delete(d.Rows, i, i+1)
		case field == "face" && !r.Off:
			n, err := strconv.ParseInt(value, 10, 32)
			f := s.characterFace(key, *r)
			if err != nil || !slices.ContainsFunc(f.Choices, func(c ui.InspectionChoice) bool { return c.Value == n }) {
				return gone
			}
			r.Face = int32(n)
			if r.Target != "" && !r.Changes() {
				d.Rows = slices.Delete(d.Rows, i, i+1)
			}
		case !r.Off && templateField(field):
			if err := s.setTemplateField(r, field, value); err != nil {
				return err
			}
			if r.Target != "" && !r.Changes() {
				d.Rows = slices.Delete(d.Rows, i, i+1)
			}
		case strings.HasPrefix(field, "name.") && !r.Off:
			l := strings.TrimPrefix(field, "name.")
			if !slices.Contains(textLanguages(), l) {
				return gone
			}
			if n := utf8.RuneCountInString(value); n == 0 || n > 40 || strings.TrimSpace(value) == "" {
				return errors.New(x.word("editor.characters.err.name"))
			}
			values := map[string]string{}
			for _, lang := range textLanguages() {
				values[lang] = sets[lang][r.NameKey]
				if values[lang] == "" && lang != l && r.Target != "" && lang == s.inspector.pageLanguage() {
					values[lang] = s.gameCharacterName(r.Target)
				}
			}
			shared := slices.ContainsFunc(d.Rows[:i], func(c mod.CharacterRow) bool { return c.NameKey == r.NameKey }) ||
				slices.ContainsFunc(d.Rows[i+1:], func(c mod.CharacterRow) bool { return c.NameKey == r.NameKey })
			shared = shared || s.keyCitedElsewhere(k.w.Project, r.NameKey, mod.CharactersFile)
			if r.NameKey == "" || shared {
				r.NameKey = newModText(sets, "character.name", values)
				for _, lang := range textLanguages() {
					if values[lang] == "" {
						delete(sets[lang], r.NameKey)
					}
				}
			}
			if sets[l] == nil {
				sets[l] = mod.Strings{}
			}
			sets[l][r.NameKey] = value
		default:
			return gone
		}
	}
	return nil
}

// gameCharacterName is the name the install gives the game character whose
// definition row is target, in UTF-8: its npcnames line, else the row's name.
func (s *mapInspectionEdits) gameCharacterName(target string) string {
	x := s.inspector
	base := x.contextBase().table.Humans
	s.mission()
	for _, id := range x.identities {
		if id.Kind == mapload.UnitCreature || id.Row <= 0 || id.Row >= base.Len() || base.EntryName(id.Row) != target {
			continue
		}
		if e, ok := x.table.NPCCatalog.Entry(id.NPC); ok {
			return x.npcName(e, nil)
		}
	}
	return target
}
