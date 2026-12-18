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
		if !ok || id.Kind == mapload.UnitCreature || id.Row <= 0 || base == nil || base.Humans == nil || id.Row >= base.Humans.Len() {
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

// charactersFields is the Characters page: the mod's characters, then the
// companion section, whose rows the companions file holds.
func (s *mapInspectionEdits) charactersFields() []ui.InspectionField {
	out := s.characterRowFields()
	if len(out) == 1 && out[0].Key == "error" {
		return out
	}
	comp := s.companionsFields()
	if len(comp) == 0 {
		return out
	}
	x := s.inspector
	return append(append(out, x.pageLine(ui.NoteInfo, "companions.head", "", x.word("editor.characters.companions"))), comp...)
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
	// A row is headed by its name; the place number is added only where two
	// rows would read alike.
	heads, same := make([]string, len(rows.Rows)), map[string]int{}
	for i, r := range rows.Rows {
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
		heads[i] = name
		same[name]++
	}
	for i, r := range rows.Rows {
		prefix := "character." + strconv.Itoa(i) + "."
		name := heads[i]
		if same[name] > 1 {
			name = fmt.Sprintf("%s (%d)", name, i+1)
		}
		start := len(out)
		if !r.Off {
			hint := x.word("editor.characters.name.hint")
			if r.Target != "" && r.NameKey == "" {
				hint = x.word("editor.characters.name.inherit.hint")
			}
			out = append(out, langTextPair(x.editorTextLanguage(), prefix+"name", x.word("editor.characters.name"), hint, func(l string) string { return sets[l][r.NameKey] }, 0)...)
			out = append(out, s.characterFace(prefix+"face", r))
		}
		out = append(out, ui.InspectionField{Key: prefix + "remove", Label: x.word("editor.characters.remove"),
			Meaning: x.word("editor.characters.remove.hint"), Action: true, Column: 1})
		for j := start; j < len(out); j++ {
			out[j].Group = name
		}
	}
	return out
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

// charactersRows is the Characters page written whole; a name keeps its
// spaces, as the page's field route gives it.
var charactersRows = pageRows{kinds: []pageKind{placedKind("character", func(d mod.Data) int { return len(d.Characters.Rows) })},
	draft: (*mapInspectionEdits).charactersDraft,
	files: heldFiles(mod.CharactersFile), text: func(s *mapInspectionEdits) rowText { return s.characterNames }, spaces: true}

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
			def, err := data.NewHumanDef(r.Target, base.EntryParams(id.Row))
			if err != nil {
				return err
			}
			r.Face = max(1, min(mod.MaxFace, def.Face))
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
			if r.Target != "" && r.Face == 0 && r.NameKey == "" && r.Kind == "" && len(r.Strip) == 0 {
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
