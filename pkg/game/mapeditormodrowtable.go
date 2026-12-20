package game

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// rowList is a table's rows of per-character rows as its one editor moves
// them: each row's character key and gear.
type rowList interface {
	Len() int
	Key(i int) string
	SetKey(i int, key string)
	Gear(i int) *mod.RowGear
	Add(key string)
	Delete(i int)
	Swap(i, j int)
}

// rowsOf is the rowList of a slice of rows whose character key and gear row
// gives, both nil for a row with neither; a table left with no row is nil.
type rowsOf[T any] struct {
	list *[]T
	row  func(*T) (*string, *mod.RowGear)
}

func (r rowsOf[T]) Len() int { return len(*r.list) }

func (r rowsOf[T]) Key(i int) string {
	key, _ := r.row(&(*r.list)[i])
	if key == nil {
		return ""
	}
	return *key
}

func (r rowsOf[T]) SetKey(i int, key string) {
	if k, _ := r.row(&(*r.list)[i]); k != nil {
		*k = key
	}
}

func (r rowsOf[T]) Gear(i int) *mod.RowGear {
	_, g := r.row(&(*r.list)[i])
	return g
}

func (r rowsOf[T]) Add(key string) {
	var v T
	if k, _ := r.row(&v); k != nil {
		*k = key
	}
	*r.list = append(*r.list, v)
}

func (r rowsOf[T]) Delete(i int) {
	*r.list = slices.Delete(*r.list, i, i+1)
	if len(*r.list) == 0 {
		*r.list = nil
	}
}

func (r rowsOf[T]) Swap(i, j int) { (*r.list)[i], (*r.list)[j] = (*r.list)[j], (*r.list)[i] }

// missionRowTable is one table of per-character rows of the Missions page,
// as its one editor shows and edits it: rows are its rows of the mission
// row; hero, that its character choice offers the main hero (-1); most, the
// rows Add stops at (0 none); least, the rows Remove keeps; label, the word
// of a row's character field, which leader adds to on the first row ("" for
// none); add, the word of its Add button, and shown, whether Add shows over
// n rows; full, last, none and field, the words of its refusals (no room,
// the last row, no such row, no such field); fields and edit, its own
// fields between the character and the gear. A table with newRow names no
// character and carries no gear: its own fields are the whole row, newRow
// makes the row Add appends, and campaign shows it on campaign and
// replacing rows only.
type missionRowTable struct {
	rows                    func(p *editorPackageSpec) rowList
	hero                    bool
	most, least             int
	label, leader, add      string
	shown                   func(n int) bool
	full, last, none, field string
	fields                  func(s *mapInspectionEdits, p *editorPackageSpec, at int, prefix string) []ui.InspectionField
	edit                    func(s *mapInspectionEdits, p *editorPackageSpec, at int, field, value string) (bool, error)
	newRow                  func(p *editorPackageSpec)
	campaign                bool
}

// missionRowTables are the tables of ui.ModMissionRowTables, in its order:
// the party's members, the adjust's entries, then the AutoGetMission list's
// variants.
var missionRowTables = [len(ui.ModMissionRowTables)]missionRowTable{{
	rows: func(p *editorPackageSpec) rowList {
		return rowsOf[mod.GuestMember]{&p.Party, func(g *mod.GuestMember) (*string, *mod.RowGear) { return &g.Character, &g.RowGear }}
	},
	most: mod.MaxGuestParty, least: 1,
	label: "editor.mod.member", leader: "editor.mod.leader", add: "editor.mod.addmember",
	shown: func(n int) bool { return n > 0 },
	full:  "editor.mod.err.partyfull", last: "editor.mod.err.lastmember", none: "editor.mod.err.nomember", field: "editor.mod.err.partykey",
	fields: func(s *mapInspectionEdits, p *editorPackageSpec, at int, prefix string) []ui.InspectionField {
		x := s.inspector
		levels := []ui.InspectionChoice{x.wordChoice(0, "editor.mod.default")}
		for level := 1; level <= mod.MaxGuestLevel; level++ {
			levels = append(levels, x.textChoice(int64(level), strconv.Itoa(level)))
		}
		return []ui.InspectionField{{Key: prefix + "level", Label: x.word("editor.mod.level"), Value: int64(p.Party[at].Level), Choices: levels, Column: 1, Parent: prefix}}
	},
	edit: func(s *mapInspectionEdits, p *editorPackageSpec, at int, field, value string) (bool, error) {
		if field != "level" {
			return false, nil
		}
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 || n > mod.MaxGuestLevel {
			return true, errors.New(s.inspector.word("editor.mod.err.level"))
		}
		p.Party[at].Level = n
		return true, nil
	},
}, {
	rows: func(p *editorPackageSpec) rowList {
		return rowsOf[mod.Adjustment]{&p.Adjust, func(a *mod.Adjustment) (*string, *mod.RowGear) { return &a.Character, &a.RowGear }}
	},
	hero:  true,
	label: "editor.mod.adjust", add: "editor.mod.addadjust",
	shown: func(int) bool { return true },
	none:  "editor.mod.err.noadjust", field: "editor.mod.err.adjustfield",
	fields: func(s *mapInspectionEdits, p *editorPackageSpec, at int, prefix string) []ui.InspectionField {
		x := s.inspector
		var out []ui.InspectionField
		for i, key := range adjustNumberKeys() {
			word := "editor.unit.override." + key
			if i >= len(mod.AdjustStats) {
				word = "editor.unit.override.skill." + key
			}
			v, _ := p.Adjust[at].Number(key)
			out = append(out, ui.InspectionField{Key: prefix + key, Label: x.word(word), Text: true, TextValue: v.String(), Column: 1, Parent: prefix,
				Meaning: x.word("editor.mod.help.adjustvalue")})
		}
		return append(out, s.adjustDocumentFields(prefix, at, p)...)
	},
	edit: func(s *mapInspectionEdits, p *editorPackageSpec, at int, field, value string) (bool, error) {
		if field == "documents" || strings.HasPrefix(field, "documents") {
			return true, s.editAdjustDocuments(p, at, field, value)
		}
		v, _ := p.Adjust[at].Number(field)
		if v == nil {
			return false, nil
		}
		n, err := mod.ParseAdjustValue(value)
		if err != nil {
			return true, fmt.Errorf("%s %v", field, err)
		}
		*v = n
		return true, nil
	},
}, {
	rows: func(p *editorPackageSpec) rowList {
		return rowsOf[mod.AutoLink]{&p.Links, func(*mod.AutoLink) (*string, *mod.RowGear) { return nil, nil }}
	},
	most: 4, label: "editor.mod.link", add: "editor.mod.addlink",
	shown: func(int) bool { return true },
	full:  "editor.mod.err.linksfull", none: "editor.mod.err.nolink", field: "editor.mod.err.linkfield",
	fields: func(s *mapInspectionEdits, p *editorPackageSpec, at int, prefix string) []ui.InspectionField {
		x := s.inspector
		l := p.Links[at]
		mission := s.successorField(s.CampaignGraph(), p.Number, &l.Mission)
		mission.Key, mission.Label, mission.Column = prefix+"mission", fmt.Sprintf("%s %d", x.word("editor.mod.link"), at+1), 1
		mission.Choices = slices.DeleteFunc(mission.Choices, func(c ui.InspectionChoice) bool { return c.Value <= 0 })
		out := []ui.InspectionField{mission}
		for _, w := range []struct{ key, word string }{{"class", l.Class}, {"sex", l.Sex}} {
			f := x.heroField(w.key, w.word)
			f.Key, f.Parent = prefix+w.key, prefix
			out = append(out, f)
		}
		return out
	},
	edit: func(s *mapInspectionEdits, p *editorPackageSpec, at int, field, value string) (bool, error) {
		l := &p.Links[at]
		switch field {
		case "mission":
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || n < 1 || n > 65535 {
				return true, errors.New(s.inspector.word("editor.graph.err.successor"))
			}
			l.Mission = n
		case "class", "sex":
			word, ok := s.inspector.editorTables().heroWord(field, value)
			if !ok {
				return true, fmt.Errorf(s.inspector.word("editor.mod.err.linkfield"), field)
			}
			if field == "class" {
				l.Class = word
			} else {
				l.Sex = word
			}
		default:
			return false, nil
		}
		return true, nil
	},
	// The first Add makes the number one variant for each class; a later
	// one adds a variant to the same mission for the modder to narrow.
	newRow: func(p *editorPackageSpec) {
		if len(p.Links) == 0 {
			n := 0
			if p.AutoGetMission != nil && *p.AutoGetMission > 0 {
				n = *p.AutoGetMission
			}
			p.AutoGetMission = nil
			p.Links = []mod.AutoLink{{Mission: n, Class: herokind.Fighter}, {Mission: n, Class: herokind.Mage}}
			return
		}
		p.Links = append(p.Links, mod.AutoLink{Mission: p.Links[len(p.Links)-1].Mission})
	},
	campaign: true,
}}

// missionRowTableOf is the table key's field or button belongs to.
func missionRowTableOf(key string) (string, missionRowTable, bool) {
	name := ui.ModMissionRowTable(key)
	at := slices.Index(ui.ModMissionRowTables[:], name)
	if at < 0 {
		return "", missionRowTable{}, false
	}
	return name, missionRowTables[at], true
}

// editRowTable sets the field or presses the button key names in its table
// of p: add names the main hero (where the table offers him), else the
// first catalog character no row names; character takes a choice of the
// table's character field or a key; remove, up and down take out or move
// the row; the table's own fields, then the gear (editGear), take the rest.
// The game's mod reader checks the row the edit leaves.
func (s *mapInspectionEdits) editRowTable(p *editorPackageSpec, key, value string) error {
	word := s.inspector.word
	_, t, known := missionRowTableOf(key)
	_, id, field, ok := modRowIDs(key, 1)
	if !known || !ok || field == "" || strings.Contains(field, ".") {
		return errors.New(word("editor.mod.err.partyfield"))
	}
	at, err := strconv.Atoi(id)
	if err != nil {
		return err
	}
	l := t.rows(p)
	named := func(key string, skip int) bool {
		for i := range l.Len() {
			if i != skip && l.Key(i) == key {
				return true
			}
		}
		return false
	}
	if field == "add" {
		if t.most > 0 && l.Len() >= t.most {
			return fmt.Errorf(word(t.full), t.most)
		}
		if t.newRow != nil {
			t.newRow(p)
			return nil
		}
		key, err := s.firstFreeKey(t.hero, func(key string) bool { return named(key, -1) })
		if err != nil {
			return err
		}
		l.Add(key)
		return nil
	}
	if at < 0 || at >= l.Len() {
		return errors.New(word(t.none))
	}
	switch field {
	case "character":
		key, err := s.catalogKey(value, t.hero, func(key string) bool { return named(key, at) })
		if err != nil {
			return err
		}
		l.SetKey(at, key)
	case "remove":
		if l.Len() <= t.least {
			return errors.New(word(t.last))
		}
		l.Delete(at)
	case "up", "down":
		j := at + 1
		if field == "up" {
			j = at - 1
		}
		if j >= 0 && j < l.Len() {
			l.Swap(at, j)
		}
	default:
		if done, err := t.edit(s, p, at, field, value); done {
			return err
		}
		if g := l.Gear(at); g != nil {
			if done, err := s.editGear(g, field, value); done {
				return err
			}
		}
		return fmt.Errorf(word(t.field), field)
	}
	return nil
}

// rowTableFields are the Missions page's rows of table name of p: each
// row's character (with the main hero, -1, where the table offers him), the
// table's own fields, the gear (gearFields), and Up, Down and Remove; then
// the table's Add.
func (s *mapInspectionEdits) rowTableFields(name string, t missionRowTable, p *editorPackageSpec) []ui.InspectionField {
	x := s.inspector
	l := t.rows(p)
	var out []ui.InspectionField
	for n := range l.Len() {
		prefix := fmt.Sprintf("%s.%d.", name, n)
		if t.newRow != nil {
			out = append(out, t.fields(s, p, n, prefix)...)
			out = append(out, s.rowActions(prefix)...)
			continue
		}
		choices, value := s.catalogChoices(l.Key(n))
		if t.hero {
			if l.Key(n) == mod.PartyHero {
				value = -1
			}
			choices = append([]ui.InspectionChoice{x.wordChoice(-1, "editor.testparty.hero")}, choices...)
		}
		label := fmt.Sprintf("%s %d", x.word(t.label), n+1)
		if n == 0 && t.leader != "" {
			label += " / " + x.word(t.leader)
		}
		out = append(out, ui.InspectionField{Key: prefix + "character", Label: label, Value: value, Choices: choices, Column: 1})
		out = append(out, t.fields(s, p, n, prefix)...)
		out = append(out, s.gearFields(prefix, *l.Gear(n))...)
		out = append(out, s.rowActions(prefix)...)
	}
	if n := l.Len(); t.shown(n) && (t.most == 0 || n < t.most) {
		out = append(out, ui.InspectionField{Key: name + ".0.add", Label: x.word(t.add), Column: 1, Action: true})
	}
	return out
}

// rowActions are a row's Up, Down and Remove under prefix.
func (s *mapInspectionEdits) rowActions(prefix string) []ui.InspectionField {
	var out []ui.InspectionField
	for _, action := range []string{"up", "down", "remove"} {
		out = append(out, ui.InspectionField{Key: prefix + action, Label: s.inspector.modFieldLabel(action), Column: 1, Parent: prefix, Action: true})
	}
	return out
}

// gearFields are a row's gear fields under prefix: the weapon and shield
// cells, the armour choice (the character's own, or all eight cells set)
// with the eight cells when set, and the items worn and put into the pack,
// each an item picker with its chosen items listed for removal.
func (s *mapInspectionEdits) gearFields(prefix string, g mod.RowGear) []ui.InspectionField {
	x := s.inspector
	var out []ui.InspectionField
	for _, cell := range []struct {
		key   string
		value *string
	}{{"weapon", g.Weapon}, {"shield", g.Shield}} {
		out = append(out, s.partyItemField(prefix, cell.key, cell.key, cell.value))
	}
	armour := int64(0)
	if g.Armour != nil {
		armour = 1
	}
	out = append(out, ui.InspectionField{Key: prefix + "armour", Label: x.word("editor.mod.armour"), Value: armour, Column: 1, Parent: prefix, Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.mod.template"), x.wordChoice(1, "editor.mod.override")}})
	if g.Armour != nil {
		for cell := range data.HumanCellCount - data.HumanCellArmour {
			name := ""
			if cell < len(g.Armour) {
				name = g.Armour[cell]
			}
			out = append(out, s.partyItemField(prefix, "armour"+strconv.Itoa(cell), "armour", &name))
		}
	}
	choices, byName := s.gearItemChoices()
	for _, l := range []struct {
		key   string
		label string
		items []string
	}{{"wear", "editor.mod.adjustwear", g.Wear}, {"pack", "editor.mod.adjustpack", g.Pack}} {
		out = append(out, s.gearItemListFields(prefix, l.key, l.label, l.items, choices, byName)...)
	}
	for i := range out {
		out[i].Meaning = x.modFieldHelp("gear." + strings.TrimPrefix(out[i].Key, prefix))
	}
	return out
}

// editGear sets field of gear g to value as a row's gear fields do: weapon,
// shield and armour<N> take an item code of the item catalogue or an item
// name, 0 or "" to empty the cell, and weapon and shield -1 to keep the
// character's own; armour 1 sets all eight armour cells, 0 keeps his own;
// wear and pack add an item by its code, or take a comma-separated list of
// item names as the text field wrote it, and their numbered fields replace
// or remove one item. False for a field that is no gear field.
func (s *mapInspectionEdits) editGear(g *mod.RowGear, field, value string) (bool, error) {
	word := s.inspector.word
	switch {
	case field == "wear" || field == "pack":
		list := &g.Wear
		if field == "pack" {
			list = &g.Pack
		}
		return true, s.editGearList(list, field, value)
	case strings.HasPrefix(field, "wear") || strings.HasPrefix(field, "pack"):
		name, suffix := field[:4], field[4:]
		if name != "wear" && name != "pack" {
			return false, nil
		}
		if _, err := strconv.Atoi(suffix); err != nil {
			return false, nil
		}
		list := &g.Wear
		if name == "pack" {
			list = &g.Pack
		}
		return true, s.editGearListItem(list, name, suffix, value)
	case field == "armour":
		switch value {
		case "0":
			g.Armour = nil
		case "1":
			if g.Armour == nil {
				g.Armour = []string{}
			}
		default:
			return true, errors.New(word("editor.mod.err.armour"))
		}
	case field == "weapon" || field == "shield" || strings.HasPrefix(field, "armour"):
		kind, cell := field, data.HumanCellWeapon
		if kind == "shield" {
			cell = data.HumanCellShield
		}
		if strings.HasPrefix(kind, "armour") {
			n, err := strconv.Atoi(strings.TrimPrefix(kind, "armour"))
			if err != nil || n < 0 || n >= data.HumanCellCount-data.HumanCellArmour {
				return true, errors.New(word("editor.mod.err.armourcell"))
			}
			cell, kind = data.HumanCellArmour+n, "armour"
		}
		if value == "-1" && kind != "armour" {
			if kind == "weapon" {
				g.Weapon = nil
			} else {
				g.Shield = nil
			}
			return true, nil
		}
		name := value
		if n, err := strconv.ParseInt(value, 10, 64); err == nil {
			name = ""
			if n != 0 {
				var ok bool
				if name, ok = s.partyItemName(kind, n); !ok {
					return true, fmt.Errorf(word("editor.mod.err.item"), kind)
				}
			}
		}
		if s.inspector.table != nil {
			if err := mapload.CheckCharacterCells(s.inspector.table, map[int]string{cell: name}); err != nil {
				return true, err
			}
		}
		switch kind {
		case "weapon":
			g.Weapon = &name
		case "shield":
			g.Shield = &name
		default:
			for len(g.Armour) <= cell-data.HumanCellArmour {
				g.Armour = append(g.Armour, "")
			}
			g.Armour[cell-data.HumanCellArmour] = name
		}
	default:
		return false, nil
	}
	return true, nil
}

// A document gift choice and an adjust item choice take numeric values that
// no id or item code shares; these bounds keep them apart.
const (
	documentGiftStep = 100
	adjustGearMost   = 16
)

// documentGiftCode is the choice value of a register's folder (entry 0) or
// one of its entries.
func documentGiftCode(register, entry int32) int64 {
	return int64(register)*documentGiftStep + int64(entry)
}

// documentGift is the gift string a choice value names.
func documentGift(code int64) (string, bool) {
	if code < documentGiftStep {
		return "", false
	}
	register, entry := int32(code/documentGiftStep), int32(code%documentGiftStep)
	gift := strconv.Itoa(int(register))
	if entry > 0 {
		gift += "." + strconv.Itoa(int(entry))
	}
	if _, _, ok := mod.DocumentGift(gift); !ok {
		return "", false
	}
	return gift, true
}

// choiceSnippet cuts text to at most n runes on its first line.
func choiceSnippet(text string, n int) string {
	text = strings.TrimSpace(strings.SplitN(text, "\n", 2)[0])
	r := []rune(text)
	if len(r) > n {
		return string(r[:n-1]) + "..."
	}
	return text
}

// documentGiftChoices are the open mod's document registers and their
// entries as choices for an adjust documents picker.
func (s *mapInspectionEdits) documentGiftChoices() []ui.InspectionChoice {
	x := s.inspector
	project, err := s.projectOrOpen()
	if err != nil {
		return nil
	}
	held, err := s.heldRows(project, s.screenStructure, documentFiles()...)
	if err != nil {
		return nil
	}
	lang := x.pageLanguage()
	text := func(k string) string { return held.Strings[lang][k] }
	var out []ui.InspectionChoice
	for _, r := range held.Documents.Registers {
		name := text(r.NameKey)
		if name == "" {
			name = fmt.Sprintf(x.word("editor.documents.newname"), r.ID)
		}
		out = append(out, x.textChoice(documentGiftCode(r.ID, 0), fmt.Sprintf("%s (%d)", name, r.ID)))
		for _, e := range r.Entries {
			label := text(e.TextKey)
			if label == "" && e.Picture != "" {
				label = e.Picture
			}
			label = choiceSnippet(label, 40)
			entry := fmt.Sprintf("%s %d", name, e.ID)
			if label != "" {
				entry += ": " + label
			}
			out = append(out, x.textChoice(documentGiftCode(r.ID, e.ID), entry))
		}
	}
	return out
}

// adjustDocumentFields are the Documents picker of adjust row at: an add
// choice of the mod's registers and entries, then each current gift with the
// choice that removes or replaces it.
func (s *mapInspectionEdits) adjustDocumentFields(prefix string, at int, p *editorPackageSpec) []ui.InspectionField {
	x := s.inspector
	choices := s.documentGiftChoices()
	add := append([]ui.InspectionChoice{x.wordChoice(0, "editor.mod.adjustdocuments.choose")}, choices...)
	help := x.word("editor.mod.help.adjustdocuments")
	out := []ui.InspectionField{{Key: prefix + "documents", Label: x.word("editor.mod.adjustdocuments"),
		TextValue: strings.Join(p.Adjust[at].Documents, ", "), Column: 1, Parent: prefix, Choices: add, Meaning: help}}
	for j, gift := range p.Adjust[at].Documents {
		value := int64(0)
		itemChoices := append([]ui.InspectionChoice{x.wordChoice(0, "editor.mod.adjustdocuments.remove")}, choices...)
		if register, entry, ok := mod.DocumentGift(gift); ok {
			value = documentGiftCode(register, entry)
			if !slices.ContainsFunc(choices, func(c ui.InspectionChoice) bool { return c.Value == value }) {
				itemChoices = append(itemChoices, x.textChoice(value, gift))
			}
		} else {
			value = -1
			itemChoices = append(itemChoices, x.textChoice(value, gift))
		}
		out = append(out, ui.InspectionField{Key: prefix + "documents" + strconv.Itoa(j+1),
			Label: fmt.Sprintf(x.word("editor.mod.adjustdocuments.gift"), j+1), Value: value, Column: 1, Parent: prefix,
			Choices: itemChoices, Meaning: help})
	}
	return out
}

// parseDocumentGifts reads the comma-separated gift list the old documents
// field wrote.
func (s *mapInspectionEdits) parseDocumentGifts(value string) ([]string, error) {
	var gifts []string
	for _, g := range strings.Split(value, ",") {
		if g = strings.TrimSpace(g); g == "" {
			continue
		}
		if _, _, ok := mod.DocumentGift(g); !ok {
			return nil, errors.New(s.inspector.word("editor.mod.err.adjustdocuments"))
		}
		gifts = append(gifts, g)
	}
	return gifts, nil
}

// editAdjustDocuments edits the Documents picker of adjust row at: the
// picker adds a gift or removes one, and the old comma-separated list
// replaces the gifts as the text field did.
func (s *mapInspectionEdits) editAdjustDocuments(p *editorPackageSpec, at int, field, value string) error {
	x := s.inspector
	if at < 0 || at >= len(p.Adjust) {
		return errors.New(x.word("editor.mod.err.noadjust"))
	}
	docs := &p.Adjust[at].Documents
	if field == "documents" {
		if value == "0" {
			return nil
		}
		if value == "" {
			*docs = nil
			return nil
		}
		if n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil {
			if gift, ok := documentGift(n); ok {
				*docs = append(*docs, gift)
				return nil
			}
			if n >= documentGiftStep {
				return errors.New(x.word("editor.mod.err.adjustdocuments"))
			}
		}
		gifts, err := s.parseDocumentGifts(value)
		if err != nil {
			return err
		}
		*docs = gifts
		return nil
	}
	suffix, ok := strings.CutPrefix(field, "documents")
	if !ok {
		return fmt.Errorf(x.word("editor.mod.err.adjustfield"), field)
	}
	n, err := strconv.Atoi(suffix)
	if err != nil || n < 1 || n > len(*docs) {
		return fmt.Errorf(x.word("editor.mod.err.adjustfield"), field)
	}
	j := n - 1
	if value == "0" {
		*docs = slices.Delete(*docs, j, j+1)
		return nil
	}
	if code, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil {
		if gift, ok := documentGift(code); ok {
			(*docs)[j] = gift
			return nil
		}
	}
	if _, _, ok := mod.DocumentGift(strings.TrimSpace(value)); ok {
		(*docs)[j] = strings.TrimSpace(value)
		return nil
	}
	return errors.New(x.word("editor.mod.err.adjustdocuments"))
}

// gearItemChoices are the item catalog as the sack picker offers it, labelled
// with the display name in engine text, with the stored item-table name of
// each code.
func (s *mapInspectionEdits) gearItemChoices() ([]ui.InspectionChoice, map[string]int64) {
	x := s.inspector
	catalog := x.recordCatalog("item")
	byName := map[string]int64{}
	choices := make([]ui.InspectionChoice, 0, len(catalog))
	for _, c := range catalog {
		if name, ok := s.itemGearName(c.Value); ok {
			if _, held := byName[name]; !held {
				byName[name] = c.Value
			}
		}
		label := c.Label
		if shown, ok := s.itemGearDisplay(c.Value); ok {
			label = fmt.Sprintf("%d: %s", c.Value, shown)
		}
		choices = append(choices, encodedChoice(c.Value, label))
	}
	return choices, byName
}

// itemGearName is the item-table name a code is stored as in a mod's adjust
// gear: the name the weapon and shield cells store, so the game sorts a worn
// item into its cell.
func (s *mapInspectionEdits) itemGearName(code int64) (string, bool) {
	x := s.inspector
	if x.table == nil || code <= 0 || code > 65535 {
		return "", false
	}
	for _, kind := range []string{"weapon", "shield", "armour"} {
		if name, ok := s.partyItemName(kind, code); ok && name != "" {
			return name, true
		}
	}
	c := data.ItemCode(code)
	if c.Family() == data.ItemCarried && x.table.MagicItems != nil {
		if row := int(uint8(c)); row > 0 && row < x.table.MagicItems.Len() {
			if name := x.fontUTF8(mapload.ItemDisplayName(x.table, mapload.ItemSubject{Code: c, Keyless: true,
				Rows: &mapload.ItemRows{Table: mapload.ItemRowMagic, Row: row}})); name != "" {
				return name, true
			}
		}
	}
	return "", false
}

// itemGearDisplay is the item's display name decoded to engine text: the
// install's shipped name in its own code page becomes UTF-8.
func (s *mapInspectionEdits) itemGearDisplay(code int64) (string, bool) {
	x := s.inspector
	if x.table == nil || code <= 0 || code > 65535 {
		return "", false
	}
	raw := x.fontUTF8(mapload.ItemDisplayName(x.table, mapload.ItemSubject{Code: data.ItemCode(code), Form: mapload.ItemNameEditorList}))
	if raw == "" {
		return "", false
	}
	return raw, true
}

// gearItemListFields are one adjust wear or pack list as the sack picker
// shows its items: an add choice of the item catalog, then each chosen item
// with the choice that removes or replaces it.
func (s *mapInspectionEdits) gearItemListFields(prefix, key, label string, items []string, choices []ui.InspectionChoice, byName map[string]int64) []ui.InspectionField {
	x := s.inspector
	add := append([]ui.InspectionChoice{x.wordChoice(0, "editor.inventory.choose")}, choices...)
	out := []ui.InspectionField{{Key: prefix + key, Label: x.word(label), TextValue: strings.Join(items, ", "),
		Column: 1, Parent: prefix, Choices: add, Groups: x.itemGroups, Pictures: s.itemPictures}}
	for j, name := range items {
		itemChoices := append([]ui.InspectionChoice{x.wordChoice(0, "editor.inventory.remove")}, choices...)
		value := int64(-1)
		if code, ok := byName[name]; ok {
			value = code
		} else if name != "" {
			itemChoices = append(itemChoices, x.textChoice(value, name))
		}
		out = append(out, ui.InspectionField{Key: prefix + key + strconv.Itoa(j+1), Label: fmt.Sprintf("%s %d", x.word(label), j+1),
			Value: value, Column: 1, Parent: prefix, Choices: itemChoices, Groups: x.itemGroups, Pictures: s.itemPictures})
	}
	return out
}

// editGearList edits the add field of wear or pack: an item code adds that
// item, the old comma-separated list replaces the list, and an empty value
// clears it.
func (s *mapInspectionEdits) editGearList(list *[]string, key, value string) error {
	x := s.inspector
	v := strings.TrimSpace(value)
	if v == "0" {
		return nil
	}
	if v == "" {
		*list = nil
		return nil
	}
	if code, err := strconv.ParseInt(v, 10, 64); err == nil {
		item, ok := s.itemGearName(code)
		if !ok {
			return fmt.Errorf(x.word("editor.mod.err.adjustitem"), key, v)
		}
		if len(*list) >= adjustGearMost {
			return fmt.Errorf(x.word("editor.mod.err.adjustitems"), adjustGearMost)
		}
		*list = append(*list, item)
		return nil
	}
	var items []string
	for _, name := range strings.Split(value, ",") {
		if name = strings.TrimSpace(name); name != "" {
			items = append(items, name)
		}
	}
	if len(items) > adjustGearMost {
		return fmt.Errorf(x.word("editor.mod.err.adjustitems"), adjustGearMost)
	}
	*list = items
	return nil
}

// editGearListItem replaces one item of wear or pack by an item code or
// removes it with 0.
func (s *mapInspectionEdits) editGearListItem(list *[]string, key, suffix, value string) error {
	x := s.inspector
	index, err := strconv.Atoi(suffix)
	if err != nil || index < 1 || index > len(*list) {
		return fmt.Errorf(x.word("editor.mod.err.adjustfield"), key+suffix)
	}
	j := index - 1
	v := strings.TrimSpace(value)
	if v == "0" {
		*list = slices.Delete(*list, j, j+1)
		return nil
	}
	if code, err := strconv.ParseInt(v, 10, 64); err == nil {
		item, ok := s.itemGearName(code)
		if !ok {
			return fmt.Errorf(x.word("editor.mod.err.adjustitem"), key, v)
		}
		(*list)[j] = item
		return nil
	}
	if v == "" {
		return fmt.Errorf(x.word("editor.mod.err.adjustitem"), key, value)
	}
	(*list)[j] = v
	return nil
}
