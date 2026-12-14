package game

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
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
// gives; a table left with no row is nil.
type rowsOf[T any] struct {
	list *[]T
	row  func(*T) (*string, *mod.RowGear)
}

func (r rowsOf[T]) Len() int { return len(*r.list) }

func (r rowsOf[T]) Key(i int) string {
	key, _ := r.row(&(*r.list)[i])
	return *key
}

func (r rowsOf[T]) SetKey(i int, key string) {
	k, _ := r.row(&(*r.list)[i])
	*k = key
}

func (r rowsOf[T]) Gear(i int) *mod.RowGear {
	_, g := r.row(&(*r.list)[i])
	return g
}

func (r rowsOf[T]) Add(key string) {
	var v T
	k, _ := r.row(&v)
	*k = key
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
// fields between the character and the gear.
type missionRowTable struct {
	rows                    func(p *editorPackageSpec) rowList
	hero                    bool
	most, least             int
	label, leader, add      string
	shown                   func(n int) bool
	full, last, none, field string
	fields                  func(s *mapInspectionEdits, p *editorPackageSpec, at int, prefix string) []ui.InspectionField
	edit                    func(s *mapInspectionEdits, p *editorPackageSpec, at int, field, value string) (bool, error)
}

// missionRowTables are the tables of ui.ModMissionRowTables, in its order:
// the party's members, then the adjust's entries.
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
		// The start gifts of the mod's document registers: a register's
		// folder ("R") or an entry ("R.E"), split by commas.
		return append(out, ui.InspectionField{Key: prefix + "documents", Label: x.word("editor.mod.adjustdocuments"), Text: true,
			TextValue: strings.Join(p.Adjust[at].Documents, ", "), Column: 1, Parent: prefix, Meaning: x.word("editor.mod.help.adjustdocuments")})
	},
	edit: func(s *mapInspectionEdits, p *editorPackageSpec, at int, field, value string) (bool, error) {
		if field == "documents" {
			var gifts []string
			for _, g := range strings.Split(value, ",") {
				if g = strings.TrimSpace(g); g == "" {
					continue
				}
				if _, _, ok := mod.DocumentGift(g); !ok {
					return true, errors.New(s.inspector.word("editor.mod.err.adjustdocuments"))
				}
				gifts = append(gifts, g)
			}
			p.Adjust[at].Documents = gifts
			return true, nil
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
		if done, err := s.editGear(l.Gear(at), field, value); done {
			return err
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
		for _, action := range []string{"up", "down", "remove"} {
			out = append(out, ui.InspectionField{Key: prefix + action, Label: x.modFieldLabel(action), Column: 1, Parent: prefix, Action: true})
		}
	}
	if n := l.Len(); t.shown(n) && (t.most == 0 || n < t.most) {
		out = append(out, ui.InspectionField{Key: name + ".0.add", Label: x.word(t.add), Column: 1, Action: true})
	}
	return out
}

// gearFields are a row's gear fields under prefix: the weapon and shield
// cells, the armour choice (the character's own, or all eight cells set)
// with the eight cells when set, and the items worn and put into the pack,
// split by commas.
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
	for _, l := range []struct {
		key   string
		items []string
	}{{"wear", g.Wear}, {"pack", g.Pack}} {
		out = append(out, ui.InspectionField{Key: prefix + l.key, Label: x.word("editor.mod.adjust" + l.key), Text: true, TextValue: strings.Join(l.items, ", "), Column: 1, Parent: prefix})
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
// wear and pack take item names split by commas. False for a field that is
// no gear field.
func (s *mapInspectionEdits) editGear(g *mod.RowGear, field, value string) (bool, error) {
	word := s.inspector.word
	switch {
	case field == "wear" || field == "pack":
		var items []string
		for _, name := range strings.Split(value, ",") {
			if name = strings.TrimSpace(name); name != "" {
				items = append(items, name)
			}
		}
		if field == "wear" {
			g.Wear = items
		} else {
			g.Pack = items
		}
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
