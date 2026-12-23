package game

import (
	"encoding/binary"
	"fmt"
	"image"
	"maps"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// cellMoveOf is the cell event of m's game that moves a unit to the
// event's target, 0 for none or no model.
func cellMoveOf(m *mapedit.Editor) uint32 {
	if m == nil {
		return 0
	}
	return scriptprofile.VocabularyOf(m.Profile().Ops).CellMove
}

// castView is what a type-9 record's view reads from its map's format: the
// cell move (cellMoveOf) and the row's trap and unit spell words.
type castView struct {
	move uint32
	trap string
	book string
	// heldAt is the row's powerHeldAt.
	heldAt uint16
}

func castViewOf(m *mapedit.Editor) castView {
	return castView{move: cellMoveOf(m), trap: rowFor(m).trapWord, book: rowFor(m).bookWord, heldAt: rowFor(m).powerHeldAt}
}

// castWords are the words of a type-9 record's label. The field names come
// from the field tables, which key each cell by its mapedit.CellRole.
var castWords = struct {
	Unknown, Trap, Tile, Structure, Unit, Book, Caster, Unbound string
	Mode                                                        [4]string
}{
	Unknown: "editor.cast.unknown", Trap: "editor.cast.trap", Tile: "editor.cast.tile", Structure: "editor.cast.structure",
	Unit: "editor.cast.unit", Book: "editor.cast.book", Caster: "editor.cast.caster", Unbound: "editor.cast.unbound",
	Mode: [4]string{"editor.cast.mode0", "editor.cast.mode1", "editor.cast.mode2", "editor.cast.mode3"},
}

var cellSpellTemplates = []struct {
	kind   uint16
	word   string
	target ui.RecordKind
	check  mapedit.FieldCheck
}{
	{kind: 0, word: "editor.cast.where.cell"},
	{kind: 8, word: "editor.cast.where.unit", target: ui.KindUnit, check: mapedit.CheckScriptUnit},
	{kind: 4, word: "editor.cast.where.structure", target: ui.KindStructure, check: mapedit.CheckScriptStructure},
}

func cellSpellTemplateIndex(kind uint16) int {
	if mapedit.IsTrapKind(kind) {
		kind = 0
	}
	for i, t := range cellSpellTemplates {
		if t.kind == kind {
			return i
		}
	}
	return -1
}

func (s *mapInspectionEdits) cellSpellPalette(view *alm.Map) ui.InspectionNewStep {
	out := ui.InspectionNewStep{Templates: make(map[int64]ui.InspectionSpellTemplate)}
	for _, t := range cellSpellTemplates {
		v := int64(mapedit.SpellConstructor(t.kind))
		if len(s.model.SpellTemplateFields(int(v))) == 0 {
			continue // the format's field table sets no record of the kind
		}
		out.Choices = append(out.Choices, s.inspector.wordChoice(v, t.word))
		out.Templates[v] = ui.InspectionSpellTemplate{Constructor: v, Target: t.target}
	}
	out.Value = out.Choices[0].Value
	for i := range view.Enchantments {
		fields, err := s.model.Fields(mapedit.KindEnchantment, i)
		if err != nil || len(fields) == 0 || fields[0].Key != "spell" {
			continue
		}
		v := int64(i)
		kind, _ := spellTemplateKindIn(view, v)
		template := cellSpellTemplateIndex(kind)
		if template < 0 {
			continue
		}
		t := cellSpellTemplates[template]
		out.Choices = append(out.Choices, ui.InspectionChoice{Value: v,
			Label: fmt.Sprintf("#%d: %s", i, s.inspector.inspectionEnchantment(i, view.Enchantments[i], view, 0, castViewOf(s.model)).Label)})
		out.Templates[v] = ui.InspectionSpellTemplate{
			Constructor: int64(mapedit.SpellConstructor(t.kind)), Target: t.target,
		}
	}
	return out
}

// inspectionEnchantment is the view of type-9 record i of m. cast.move is
// the game's cell event that moves a unit to the record's target
// (scriptprofile.Vocabulary.CellMove), 0 for none: a cell record of that
// event reads as a teleport from its cell to its target.
func (x *MapInspector) inspectionEnchantment(i int, e alm.Enchantment, m *alm.Map, setSize int, cast castView) ui.InspectionRecord {
	r := ui.InspectionRecord{Kind: ui.KindEnchantment, Section: 9, Index: i, Label: fmt.Sprintf("item recipe %d / tag %d", i+1, e.Tag),
		Details: []string{fmt.Sprintf("X/Y raw: %d / %d", e.X, e.Y), fmt.Sprintf("A/B/C: %d / %d / %d", e.A, e.B, e.C), fmt.Sprintf("Spell raw: %d", e.SpellRaw), fmt.Sprintf("Elements: %v", e.Elements)}}
	if e.X == 0 && e.Y == 0 {
		return r
	}
	word := x.word
	spell := fmt.Sprintf("%d", uint16(e.SpellRaw))
	for _, c := range x.recordCatalog("spell") {
		if c.Value == int64(uint16(e.SpellRaw)) {
			spell = c.Label
			break
		}
	}
	r.Label = fmt.Sprintf(word(castWords.Unknown), e.A)
	power, held := uint16(e.SpellRaw>>16), false
	if cast.heldAt != 0 {
		power, held = alm.HeldPowerOf(power)
	}
	switch {
	case mapedit.IsTrapKind(e.A) && len(e.Elements) >= 2:
		r.Cell, r.Size, r.Spatial = image.Pt(int(e.X), int(e.Y)), image.Pt(1, 1), true
		for _, cell := range e.Elements[:2] {
			r.LinkedCells = append(r.LinkedCells, image.Pt(int(cell.Kind), int(cell.Low)))
		}
		from, to := castWords.Tile, castWords.Tile
		if e.A&1 != 0 {
			from = castWords.Structure
		}
		if e.A&2 != 0 {
			to = castWords.Unit
		}
		r.Label = fmt.Sprintf(word(castWords.Trap), word(from), word(to), spell, power)
		if cast.trap != "" {
			source, target := e.Elements[0], e.Elements[1]
			r.Label = fmt.Sprintf(x.word(cast.trap), spell, uint8(e.SpellRaw>>16), uint8(source.Kind), uint8(source.Low), uint8(target.Kind), uint8(target.Low))
		}
		if move := cast.move; move != 0 && uint32(uint8(e.SpellRaw)) == move {
			target := e.Elements[1]
			r.Label = fmt.Sprintf(x.word("editor.cast.teleport"), e.X, e.Y, uint8(target.Kind), uint8(target.Low))
		}
	case e.A == 8:
		r.UnitBook = true
		r.Cell, r.Spatial = image.Pt(int(e.X), int(e.Y)), true
		r.Label = fmt.Sprintf(word(castWords.Book), uint32(e.B)|uint32(e.C)<<16, spell, uint16(e.SpellRaw>>16))
		if cast.book != "" {
			r.Label = fmt.Sprintf(x.word(cast.book), uint32(e.B)|uint32(e.C)<<16, spell)
		}
		if m != nil {
			for _, u := range m.Units {
				if uint32(u.UnitID) == uint32(e.B)|uint32(e.C)<<16 {
					r.Cell, r.Spatial = image.Pt(int(u.X>>8), int(u.Y>>8)), true
					break
				}
			}
		}
		r.FixedCell = true
	case e.A == 4:
		r.Cell, r.Spatial = image.Pt(int(e.X), int(e.Y)), true
		r.Label = fmt.Sprintf(word(castWords.Caster), uint32(e.B)|uint32(e.C)<<16, spell, power, e.Tag)
		if m != nil {
			for _, o := range m.Objects {
				if structureBindingID(o) == uint32(e.B)|uint32(e.C)<<16 {
					r.Cell, r.Spatial = image.Pt(int(o.X>>8), int(o.Y>>8)), true
					break
				}
			}
		}
		r.FixedCell = true
	}
	if r.Spatial {
		r.Size, r.Marker = image.Pt(1, 1), spell
	}
	if held && e.A != 8 {
		r.Label = fmt.Sprintf(word("editor.cast.heldlabel"), r.Label, power, uint16(e.SpellRaw>>16))
	}
	if !spellBound(m, e) {
		r.Label = fmt.Sprintf(word(castWords.Unbound), r.Label)
	}
	r.SetSize = setSize
	if setSize > 0 {
		note := fmt.Sprintf(x.word("editor.cast.set"), setSize)
		r.Label += " / " + note
	}
	return r
}

// trapCellFree refuses cell to a trap of kind when another trap, other than
// record skip (-1: none), already stands on it: the game keeps one cell event
// per cell. Cell 0,0 is the item-recipe cell and holds no trap.
func trapCellFree(m *mapedit.Editor, cell image.Point, kind uint16, skip int) error {
	if cell == (image.Point{}) || !mapedit.IsTrapKind(kind) {
		return nil
	}
	view, err := m.Map()
	if err != nil {
		return err
	}
	for i, e := range view.Enchantments {
		if i != skip && mapedit.IsTrapKind(e.A) && int(e.X) == cell.X && int(e.Y) == cell.Y {
			return wordErr("editor.err.trapcelltaken")
		}
	}
	return nil
}

func (s *mapInspectionEdits) spellCellAllowed(m *mapedit.Editor, index int, f mapedit.Field) error {
	rec, err := m.Record(mapedit.KindEnchantment, index)
	if err != nil {
		return err
	}
	x, y := binary.LittleEndian.Uint32(rec[4:]), binary.LittleEndian.Uint32(rec[8:])
	if x == 0 && y == 0 {
		return wordErr("editor.err.spellcell")
	}
	if f.Cell.Trigger() {
		if err := trapCellFree(m, image.Pt(int(x), int(y)), binary.LittleEndian.Uint16(rec[12:]), index); err != nil {
			return err
		}
	}
	return s.admitCell(m, image.Pt(int(x), int(y)), wordRef("editor.cell.spell"), ui.KindEnchantment, admitField)
}

func spellTemplateKind(m *mapedit.Editor, v int64) (uint16, bool) {
	if v < 0 {
		return spellTemplateKindIn(nil, v)
	}
	view, err := m.Map()
	if err != nil {
		return 0, false
	}
	return spellTemplateKindIn(view, v)
}

func spellTemplateKindIn(view *alm.Map, v int64) (uint16, bool) {
	if v < 0 {
		for _, t := range cellSpellTemplates {
			if v == int64(mapedit.SpellConstructor(t.kind)) {
				return t.kind, true
			}
		}
		return 0, false
	}
	if view == nil || v >= int64(len(view.Enchantments)) {
		return 0, false
	}
	return view.Enchantments[v].A, true
}

// spellCheck is the object reference check of a unit spell or casting
// structure record, and false for a kind that names no object.
func spellCheck(kind uint16) (mapedit.FieldCheck, bool) {
	if i := cellSpellTemplateIndex(kind); i >= 0 && cellSpellTemplates[i].target != "" {
		return cellSpellTemplates[i].check, true
	}
	return 0, false
}

// spellBound reports that a unit spell or casting structure record's id
// names an object, as the game looks it up (ALM-T9BIND-334); a record of
// another kind is bound.
func spellBound(m *alm.Map, e alm.Enchantment) bool {
	check, ok := spellCheck(e.A)
	if !ok || e.X == 0 && e.Y == 0 || m == nil {
		return true
	}
	return scriptReferenceCount(check, m, int64(uint32(e.B)|uint32(e.C)<<16), true) > 0
}

// spellRecordBound is spellBound of record index of m.
func spellRecordBound(m *mapedit.Editor, index int) error {
	view, err := m.Map()
	if err != nil || index < 0 || index >= len(view.Enchantments) {
		return err
	}
	if !spellBound(view, view.Enchantments[index]) {
		return wordErr("editor.err.spellnoobject", index)
	}
	return nil
}

// firstSpellObject is the id of the first object a new record of kind can
// name, 0 for none.
func firstSpellObject(m *alm.Map, kind uint16) int64 {
	switch kind {
	case 8:
		if len(m.Units) > 0 {
			return int64(m.Units[0].UnitID)
		}
	case 4:
		if len(m.Objects) > 0 {
			return int64(structureBindingID(m.Objects[0]))
		}
	}
	return 0
}

// structureBindingID is the id a casting structure record names its
// structure by: the structure's id word sign-extended (ALM-T9BIND-334).
func structureBindingID(o alm.Object) uint32 {
	return uint32(int32(int16(o.Field12)))
}

// objectSpells are the spell records of k's record index, in file order: a
// structure's casting records (kind 4) and a unit's spell entries (which
// need no cell) whose id is the object's, as the original editor's delete
// selects them (ALM-EDITDEL-299); no item recipe (cell 0,0).
func objectSpells(m *mapedit.Editor, k mapedit.Kind, index int) ([]int, error) {
	if !slices.Contains(rowFor(m).castOwners, k) {
		return nil, nil
	}
	view, err := m.Map()
	if err != nil {
		return nil, err
	}
	var out []int
	switch {
	case k == mapedit.KindStructure && index >= 0 && index < len(view.Objects):
		id := structureBindingID(view.Objects[index])
		for j, e := range view.Enchantments {
			if e.A == 4 && (e.X != 0 || e.Y != 0) && uint32(e.B)|uint32(e.C)<<16 == id {
				out = append(out, j)
			}
		}
	case k == mapedit.KindUnit && index >= 0 && index < len(view.Units):
		for _, at := range view.UnitSpellRecords(view.Units[index].UnitID) {
			out = append(out, at...)
		}
		slices.Sort(out)
	}
	return out, nil
}

type spellCells map[int]image.Point

// spellsOnObject are the spell records of k's record index that stand on its
// cells foot, each moved by step with it. One whose cell was put elsewhere
// stays: the game casts from that cell (ALM-362).
func spellsOnObject(m *mapedit.Editor, k mapedit.Kind, index int, foot image.Rectangle, step image.Point) (spellCells, error) {
	spells, err := objectSpells(m, k, index)
	if err != nil || len(spells) == 0 {
		return nil, err
	}
	view, err := m.Map()
	if err != nil {
		return nil, err
	}
	out := spellCells{}
	for _, j := range spells {
		if at := image.Pt(int(view.Enchantments[j].X), int(view.Enchantments[j].Y)); at != (image.Point{}) && at.In(foot) {
			out[j] = at.Add(step)
		}
	}
	return out, nil
}

func (c spellCells) place(m *mapedit.Editor) error {
	for _, j := range slices.Sorted(maps.Keys(c)) {
		if err := m.Move(mapedit.KindEnchantment, j, uint32(c[j].X)<<8, uint32(c[j].Y)<<8); err != nil {
			return err
		}
	}
	return nil
}

// deleteObject removes record index of kind k as one history entry. A
// structure or unit takes its cell spells (objectSpells) with it, each
// through the record codec's Delete, which renumbers the later item links
// (ALM-EDITLINK-298), so one Undo restores every byte. A refused part
// leaves m as it was.
func deleteObject(m *mapedit.Editor, k mapedit.Kind, index int) error {
	spells, err := objectSpells(m, k, index)
	if err != nil {
		return err
	}
	mark := m.Mark()
	// The spells go first: a unit's delete can shift their indices.
	for j := len(spells) - 1; j >= 0 && err == nil; j-- {
		err = m.Delete(mapedit.KindEnchantment, spells[j])
	}
	if err == nil {
		err = m.Delete(k, index)
	}
	if err != nil {
		for m.Mark() > mark {
			m.Undo()
		}
		return err
	}
	m.Squash(mark)
	return nil
}

// spellObjectAllowed refuses a unit spell or casting structure record whose
// id names no single object. The game binds the record by its id alone, so
// the cell is not compared (ALM-T9BIND-334).
func spellObjectAllowed(m *mapedit.Editor, kind uint16, link uint32) error {
	check, ok := spellCheck(kind)
	if !ok {
		return nil
	}
	view, err := m.Map()
	if err != nil {
		return err
	}
	return checkScriptReference(check, m.Profile(), view, int64(link), true)
}
