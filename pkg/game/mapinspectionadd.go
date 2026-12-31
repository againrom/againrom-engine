package game

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// The host of palette placement and the add command. Each kind is a row of
// newRecordKinds: the existing host call that adds it, the values that call
// takes, and the record kind every other value is a field of. AddRecord runs
// the call and then the fields as SetFields does, on one model and as one
// history entry.

// newRecordKind is how one kind of new record is added: the record kind the
// values add does not take are fields of ("" for none), the keys add needs,
// the keys it also takes, and whether the record stands on a cell.
type newRecordKind struct {
	edit     ui.RecordKind
	required []string
	optional []string
	spatial  bool
	add      func(s *mapInspectionEdits, r ui.InspectionNewRecord) (int, error)
	// checked are keys AddRecord checks even when r holds no value of them.
	checked []string
	// area adds one record on every cell of r.Area and checks that area; a
	// kind without it refuses an area. Nil too for whole.
	area *newRecordArea
	// whole is a kind AddRecord adds in one call of its own, outside the
	// model change and the field step; the other callers refuse the kind.
	whole func(s *mapInspectionEdits, r ui.InspectionNewRecord) (*ui.InspectionDocument, error)
}

// newRecordArea is how a kind of new record fills an area of cells.
type newRecordArea struct {
	check func(s *mapInspectionEdits, r ui.InspectionNewRecord) error
	add   func(s *mapInspectionEdits, m *mapedit.Editor, k newRecordKind, r ui.InspectionNewRecord, index *int) (bool, error)
}

var trapArea = &newRecordArea{
	check: (*mapInspectionEdits).checkTrapArea,
	add:   (*mapInspectionEdits).addTrapArea,
}

var newRecordKinds = map[ui.RecordKind]newRecordKind{
	ui.KindEnchantment: {edit: ui.KindEnchantment, required: []string{"template"}, optional: []string{"link"}, spatial: true,
		add: (*mapInspectionEdits).addTrap, checked: []string{"spell"}, area: trapArea},
	ui.KindMessage: {whole: func(s *mapInspectionEdits, _ ui.InspectionNewRecord) (*ui.InspectionDocument, error) {
		return s.NewMessage(ui.InspectionMessageOwner{Kind: ui.KindMessage})
	}},
	ui.KindUnit: {edit: ui.KindUnit, required: []string{"identity"}, spatial: true,
		add: func(s *mapInspectionEdits, r ui.InspectionNewRecord) (int, error) {
			identity, err := s.resolveOther(otherCreatureKind, recordValue(r, "identity"))
			if err != nil {
				return -1, err
			}
			_, err = s.AddUnitIdentity(r.Cell, identity)
			return s.newIndex(s.batch, ui.KindUnit), err
		}},
	ui.KindStructure: {edit: ui.KindStructure, required: []string{"kind"}, spatial: true,
		add: func(s *mapInspectionEdits, r ui.InspectionNewRecord) (int, error) {
			kind, err := s.resolveOther(otherStructureKind, recordValue(r, "kind"))
			if err != nil {
				return -1, err
			}
			if _, err := s.AddStructure(r.Cell, kind); err != nil {
				return -1, err
			}
			return s.newIndex(s.batch, ui.KindStructure), nil
		}},
	// A sack is added with its first item; each other item is the
	// sack's "additem" field, as the sack's popup adds one.
	ui.KindSack: {edit: ui.KindSack, required: []string{"item"}, spatial: true,
		add: func(s *mapInspectionEdits, r ui.InspectionNewRecord) (int, error) {
			items := recordValues(r, "item")
			if _, err := s.AddSack(r.Cell, items[0]); err != nil {
				return -1, err
			}
			for _, item := range items[1:] {
				if _, err := s.SetFields(ui.KindSack, s.batch.Count(mapedit.KindLoot)-1, []ui.InspectionFieldValue{{Key: "additem", Value: item}}); err != nil {
					return -1, err
				}
			}
			return s.newIndex(s.batch, ui.KindSack), nil
		}},
	ui.KindPlayer: {edit: ui.KindPlayer, add: func(s *mapInspectionEdits, r ui.InspectionNewRecord) (int, error) {
		_, err := s.AddPlayer()
		return s.newIndex(s.batch, ui.KindPlayer), err
	}},
	ui.KindTrigger:   {edit: ui.KindTrigger, add: addScriptOf(ui.KindTrigger)},
	ui.KindAction:    {edit: ui.KindAction, add: addScriptOf(ui.KindAction)},
	ui.KindCondition: {edit: ui.KindCondition, add: addScriptOf(ui.KindCondition)},
}

// addTrap is the add call of a new trap: addCellSpell on a cell no other
// type-9 record holds.
func (s *mapInspectionEdits) addTrap(r ui.InspectionNewRecord) (int, error) {
	if kind, ok := spellTemplateKind(s.batch, recordValue(r, "template")); ok {
		if err := trapCellFree(s.batch, r.Cell, kind, -1); err != nil {
			return -1, err
		}
	}
	return s.addCellSpell(r)
}

// addCellSpell is the add call of a new type-9 record on s.batch: a copy of
// the record or the constructor r's template names, on r's cell, bound to
// r's link.
func (s *mapInspectionEdits) addCellSpell(r ui.InspectionNewRecord) (int, error) {
	v := recordValue(r, "template")
	kind, ok := spellTemplateKind(s.batch, v)
	if !ok {
		return -1, wordErr("editor.err.spelltemplate")
	}
	if err := s.admitCell(s.batch, r.Cell, wordRef("editor.cell.spell"), ui.KindEnchantment, admitAdd); err != nil {
		return -1, err
	}
	link := recordValue(r, "link")
	if link < 0 || link > math.MaxUint32 {
		return -1, wordErr("editor.err.objectid")
	}
	if err := spellObjectAllowed(s.batch, kind, uint32(link)); err != nil {
		return -1, err
	}
	return s.batch.AddSpellFrom(int(v), uint32(r.Cell.X), uint32(r.Cell.Y), uint32(link))
}

func addScriptOf(kind ui.RecordKind) func(*mapInspectionEdits, ui.InspectionNewRecord) (int, error) {
	return func(s *mapInspectionEdits, _ ui.InspectionNewRecord) (int, error) {
		_, err := s.AddScript(kind)
		return s.newIndex(s.batch, kind), err
	}
}

// takes reports a key the kind's add call takes rather than a field.
func (k newRecordKind) takes(key string) bool {
	return slices.Contains(k.required, key) || slices.Contains(k.optional, key)
}

// complete reports that r holds every value the kind's add call needs.
func (k newRecordKind) complete(r ui.InspectionNewRecord) bool {
	if k.spatial && !r.HasCell {
		return false
	}
	for _, key := range k.required {
		if len(recordValues(r, key)) == 0 {
			return false
		}
	}
	return true
}

func recordValues(r ui.InspectionNewRecord, key string) []int64 {
	var out []int64
	for _, v := range r.Values {
		if v.Key == key && !v.Text {
			out = append(out, v.Value)
		}
	}
	return out
}

// recordValue is r's value of key, 0 when it holds none.
func recordValue(r ui.InspectionNewRecord, key string) int64 {
	if v := recordValues(r, key); len(v) > 0 {
		return v[0]
	}
	return 0
}

func newRecordKindOf(kind ui.RecordKind) (newRecordKind, error) {
	k, ok := newRecordKinds[kind]
	if !ok || k.whole != nil {
		return newRecordKind{}, fmt.Errorf("the editor adds no %s record", strings.ToLower(kind.String()))
	}
	return k, nil
}

// AddRecord adds the new record r as one edit: its kind's add call, then
// every value the call does not take as a field of the new record.
func (s *mapInspectionEdits) AddRecord(r ui.InspectionNewRecord) (_ *ui.InspectionDocument, said error) {
	if !s.row().offersAdd(r.Kind) {
		return nil, s.refuse()
	}
	defer s.worded(&said)
	if w := newRecordKinds[r.Kind]; w.whole != nil {
		return w.whole(s, r)
	}
	k, err := newRecordKindOf(r.Kind)
	if err != nil {
		return nil, err
	}
	if !k.complete(r) {
		return nil, wordErr("editor.err.newvalue", strings.ToLower(r.Kind.String()))
	}
	for _, key := range k.checked {
		if err := s.checkNewValue(r, key); err != nil {
			return nil, err
		}
	}
	for _, v := range r.Values {
		if err := s.checkNewValue(r, v.Key); err != nil {
			return nil, err
		}
	}
	index := -1
	next, err := s.change(func(m *mapedit.Editor) (bool, error) {
		if !r.Area.Empty() {
			if k.area == nil {
				return false, s.checkTrapArea(r)
			}
			return k.area.add(s, m, k, r, &index)
		}
		var err error
		index, err = s.addOn(m, k, r)
		return err == nil, err
	})
	if next != nil {
		next.AddedRecord = ui.RecordRef{Kind: k.edit, Index: index}
	}
	return next, err
}

// addOn runs r's calls on m and folds them into one history entry.
func (s *mapInspectionEdits) addOn(m *mapedit.Editor, k newRecordKind, r ui.InspectionNewRecord) (int, error) {
	index := -1
	err := s.batchOn(m, func() error {
		var err error
		if index, err = k.add(s, r); err != nil {
			return err
		}
		if k.edit != "" {
			var fields []ui.InspectionFieldValue
			for _, v := range r.Values {
				if !k.takes(v.Key) {
					v.Key = addFieldKey(m, k.edit, v.Key)
					fields = append(fields, v)
				}
			}
			if len(fields) > 0 {
				if _, err := s.SetFields(k.edit, index, fields); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return -1, err
	}
	return index, nil
}

// batchOn runs calls with every edit call of these edits writing m, and
// folds what they wrote into one history entry of m. A refused call leaves
// what the calls before it wrote unfolded; the caller drops m.
func (s *mapInspectionEdits) batchOn(m *mapedit.Editor, calls func() error) error {
	mark, was := m.Mark(), s.batch
	s.batch = m
	defer func() { s.batch = was }()
	if err := calls(); err != nil {
		return err
	}
	m.Squash(mark)
	return nil
}

// newIndex is the index of the record the kind's add call appended to m.
func (s *mapInspectionEdits) newIndex(m *mapedit.Editor, kind ui.RecordKind) int {
	ek, err := editKind(kind)
	if err != nil {
		return -1
	}
	return m.Count(ek) - 1
}

// trialAdd runs r's calls on a copy of the model, which it then drops, and
// returns the copy and the new record's index. When checkPlacement refuses
// the new record's footprint, the copy holding it comes back with the
// refusal.
func (s *mapInspectionEdits) trialAdd(k newRecordKind, r ui.InspectionNewRecord) (*mapedit.Editor, int, error) {
	m := s.model.Clone()
	index, err := s.addOn(m, k, r)
	var refusal placementRefusal
	if errors.As(err, &refusal) {
		return m, -1, err
	}
	if err != nil {
		return nil, -1, err
	}
	return m, index, nil
}

// CheckNewRecord refuses the value r holds for key: its own range and
// reference, and, once r holds every value its add call needs, the whole
// record as AddRecord would add it.
func (s *mapInspectionEdits) CheckNewRecord(r ui.InspectionNewRecord, key string) (said error) {
	if !s.row().offersAdd(r.Kind) {
		return s.refuse()
	}
	defer s.worded(&said)
	k, err := newRecordKindOf(r.Kind)
	if err != nil {
		return err
	}
	if err := s.checkNewValue(r, key); err != nil {
		return err
	}
	if !k.complete(r) {
		return nil
	}
	if !r.Area.Empty() {
		if k.area == nil {
			return s.checkTrapArea(r)
		}
		return k.area.check(s, r)
	}
	defer s.keepMod()()
	_, _, err = s.trialAdd(k, r)
	return err
}

// checkNewValue is the range and reference check of r's values of key.
func (s *mapInspectionEdits) checkNewValue(r ui.InspectionNewRecord, key string) error {
	if r.Kind == ui.KindEnchantment && key == "spell" && recordValue(r, key) == 0 {
		return wordErr("editor.err.spellnone")
	}
	view, err := s.model.Map()
	if err != nil {
		return err
	}
	if err := playableAreaError(view, admissionFor(s.model, r.Kind, admitAdd)); err != nil {
		return err
	}
	for _, v := range recordValues(r, key) {
		switch key {
		case "identity":
			if _, other := otherCreatureKind.class(v); other {
				if err := otherCreatureKind.check(s, v); err != nil {
					return err
				}
				break
			}
			if _, ok := s.identityOf(v); r.Kind == ui.KindUnit && !ok {
				return wordErr("editor.err.identity")
			}
		case "owner":
			if v < 1 || v > math.MaxUint32 {
				return wordErr("editor.err.owner", v)
			}
			if err := rosterSlotError(view, uint32(v)); err != nil {
				return err
			}
		case "kind":
			if _, other := otherStructureKind.class(v); other {
				if err := otherStructureKind.check(s, v); err != nil {
					return err
				}
				break
			}
			if err := s.inspector.checkStructureKind(v); err != nil {
				return err
			}
		case "item":
			if !s.inspector.itemCodeBound(v) {
				return wordErr("editor.err.itemcode", v)
			}
			if err := s.inspector.checkItem(v); err != nil {
				return err
			}
		}
	}
	if key == "cell" && r.HasCell {
		return s.admitCell(s.model, r.Cell, wordRef("editor.cell.plain"), r.Kind, admitAdd)
	}
	return nil
}

// NewRecordStep offers step key of the new record r: the choices it may
// take, given the values before it, and the value it starts at. A field of
// the new record starts at the value its kind's bare add call writes.
func (s *mapInspectionEdits) NewRecordStep(r ui.InspectionNewRecord, key string) ui.InspectionNewStep {
	if steps := s.row().newSteps; steps != nil && !steps[key] {
		return ui.InspectionNewStep{Absent: true}
	}
	var out ui.InspectionNewStep
	first := func() {
		if len(out.Choices) > 0 {
			out.Value = out.Choices[0].Value
		}
	}
	switch key {
	case "link":
		if view, err := s.model.Map(); err == nil {
			i := recordValue(r, "template")
			if i >= 0 && i < int64(len(view.Enchantments)) {
				rec := view.Enchantments[i]
				if rec.A == 4 || rec.A == 8 {
					out.Value = int64(uint32(rec.B) | uint32(rec.C)<<16)
				}
			} else if kind, ok := spellTemplateKindIn(view, i); ok {
				out.Value = firstSpellObject(view, kind)
			}
		}
	case "template":
		view, err := s.model.Map()
		if err != nil {
			return out
		}
		return s.cellSpellPalette(view)
	case "castkind", "range", "power":
		// The steps are those of the record the chosen spell makes.
		var sets []mapedit.FieldSet
		if spell := recordValues(r, "spell"); len(spell) > 0 {
			sets = append(sets, mapedit.FieldSet{Key: "spell", Value: spell[0]})
		}
		for _, f := range s.model.SpellTemplateFields(int(recordValue(r, "template")), sets...) {
			if f.Key != key {
				continue
			}
			out.Value, out.Text = s.newFieldDefault(r, key)
			out.Label = s.inspector.word(f.Label)
			out.Bounds = &ui.InspectionStepBounds{Min: f.Min, Max: f.Max}
			if key == "castkind" {
				out.Choices = s.RecordChoices(ui.KindEnchantment, -1, key)
			}
			return out
		}
		out.Absent = true
	case "identity":
		out.Choices, out.Shut = s.inspector.identityChoices(s.mission())
		out.Groups = s.inspector.identityGroups(out.Choices)
		s.otherCreatureGroup(&out)
		for _, c := range out.Choices {
			if !slices.Contains(out.Shut, c.Value) {
				out.Value = c.Value
				break
			}
		}
	case "kind":
		x := s.inspector
		out.Palettes, _ = structurePalettes(x.structures, x.table, x.editorTables())
		other := s.otherStructureChoices()
		written := s.otherWritten(otherStructureKind)
		var installed, added []int64
		for _, c := range s.RecordChoices(ui.KindStructure, -1, "kind") {
			if out.Palettes[c.Value] == ui.PaletteNone {
				// A list of the catalog leaves no row out.
				out.Palettes[c.Value] = x.editorCatalog().unlisted
			}
			if out.Palettes[c.Value] == ui.PaletteNone {
				continue
			}
			// A mod row copied from the other game's class lists under that
			// class alone, in the group the other game's classes make.
			if _, copied := written[c.Value]; copied {
				continue
			}
			out.Choices = append(out.Choices, c)
			installed = append(installed, c.Value)
		}
		for _, o := range other {
			v := otherStructureKind.value(o.id)
			name := x.word("editor.structures.add.name")
			if set, ok := s.otherGameStructures(); ok {
				if c := set.Classes[o.id]; c != nil && strings.TrimSpace(c.Name) != "" {
					name = strings.TrimSpace(c.Name)
				}
			}
			out.Palettes[v] = o.palette
			out.Choices = append(out.Choices, x.textChoice(v, fmt.Sprintf("%d: %s", o.id, name)))
			added = append(added, v)
		}
		if len(added) > 0 {
			out.Groups = []ui.InspectionChoiceGroup{{Values: installed},
				{Head: x.word("editor.structures.othergame"), Values: added}}
		}
		first()
	case "item":
		out = s.fieldChoiceOffer(fieldChoiceAsk{kind: ui.KindSack, index: -1, key: "item"})
	case "cell":
	default:
		out.Value, out.Text = s.newFieldDefault(r, key)
		switch key {
		case "spell":
			out.Choices, out.Pictures = s.RecordChoices(ui.KindEnchantment, -1, key), s.spellPictures
		case "owner":
			out.Choices = s.RecordChoices(r.Kind, -1, "owner")
			if view, err := s.model.Map(); err == nil {
				out.Value = int64(newRecordOwner(view, r.Kind))
			}
		case "group":
			out.Value = s.newUnitGroup(r)
		case "facing":
			offer := s.fieldChoiceOffer(fieldChoiceAsk{kind: ui.KindUnit, index: -1, key: key})
			out.Choices, out.ChoicePad = offer.Choices, offer.ChoicePad
		case "control":
			out.Choices = []ui.InspectionChoice{s.inspector.wordChoice(0, "editor.add.control.human"), s.inspector.wordChoice(1, "editor.add.control.computer")}
		case "once":
			out.Choices = []ui.InspectionChoice{s.inspector.wordChoice(1, "editor.trigger.once.yes"), s.inspector.wordChoice(0, "editor.trigger.once.no")}
		}
	}
	return out
}

// newFieldDefault is the value field key of a new record of r's kind takes
// from its bare add call, made with r's values for that call, on the first
// playable cell before a cell is chosen.
func (s *mapInspectionEdits) newFieldDefault(r ui.InspectionNewRecord, key string) (int64, string) {
	return s.otherDefault(r, key, func() (int64, string) { return s.readFieldDefault(r, key) })
}

func (s *mapInspectionEdits) readFieldDefault(r ui.InspectionNewRecord, key string) (int64, string) {
	defer s.keepMod()()
	k, err := newRecordKindOf(r.Kind)
	if err != nil || k.edit == "" {
		return 0, ""
	}
	bare := ui.InspectionNewRecord{Kind: r.Kind, Cell: r.Cell, HasCell: true}
	if view, err := s.model.Map(); err == nil && !r.HasCell {
		bare.Cell = mapload.Playable(view).Min
	}
	for _, v := range r.Values {
		if k.takes(v.Key) {
			bare.Values = append(bare.Values, v)
		}
	}
	if !k.complete(bare) {
		return 0, ""
	}
	// A footprint refusal still leaves the bare record on the copy, whose
	// fields are the defaults.
	m, index, err := s.trialAdd(k, bare)
	var refusal placementRefusal
	if errors.As(err, &refusal) {
		index, err = s.newIndex(m, k.edit), nil
	}
	if err != nil {
		return 0, ""
	}
	ek, _ := editKind(k.edit)
	fields, err := m.Fields(ek, index)
	if err != nil {
		return 0, ""
	}
	fieldKey := addFieldKey(m, k.edit, key)
	for _, f := range fields {
		if f.Key != fieldKey {
			continue
		}
		if f.Text != nil {
			text, _ := m.TextFieldValue(ek, index, fieldKey)
			return 0, text
		}
		v, _ := m.FieldValue(ek, index, fieldKey)
		return v, ""
	}
	return 0, ""
}

func addFieldKey(m *mapedit.Editor, kind ui.RecordKind, key string) string {
	if kind == ui.KindStructure && key == "placement" {
		if word := m.StructureWordKey(); word != "" {
			return word
		}
	}
	return key
}

// newUnitGroup is the group the record builder starts a new unit
// in, given the values the record holds before the step (identity and
// owner): the lowest group no unit of the map carries, so that a new unit
// is a script group of its own until it is given another.
func (s *mapInspectionEdits) newUnitGroup(r ui.InspectionNewRecord) int64 {
	owner := int64(-1)
	for _, v := range r.Values {
		if v.Key == "owner" {
			owner = v.Value
		}
	}
	return s.freeGroup(owner)
}

// freeGroup is the lowest group number no unit of owner's group key carries
// and no script parameter or outpost names; a negative owner names no key, so
// every unit of the map counts.
func (s *mapInspectionEdits) freeGroup(owner int64) int64 {
	view, err := s.model.Map()
	if err != nil {
		return 1
	}
	row := s.row()
	used := map[int64]bool{}
	for _, u := range view.AuthoredUnits {
		if owner < 0 || row.groupOwner(int64(u.Owner)) == row.groupOwner(owner) {
			used[int64(u.GroupID)] = true
		}
	}
	named, err := s.model.NamedGroups()
	if err != nil {
		return 1
	}
	for g := range named {
		used[int64(g)] = true
	}
	n := int64(1)
	for used[n] {
		n++
	}
	return n
}

const sharedStructurePicture = "beeh"

// ownStructurePortrait is the info picture that is class c's own: nil for the
// placeholder many classes share, for none and for one made from the map art.
func ownStructurePortrait(c *terrain.StructureClass) *image.RGBA {
	if c.Picture == sharedStructurePicture || c.SpritePortrait {
		return nil
	}
	return c.Portrait
}

// NewRecordPreview is a unit class's standing sprite, a structure kind's
// information picture (map art for the grid's shared picture), or an object.
func (s *mapInspectionEdits) NewRecordPreview(kind ui.RecordKind, key string, value int64) *image.RGBA {
	x := s.inspector
	switch key {
	case "object":
		return s.BrushObjectIcon(int(value))
	case "identity":
		return s.identityPicture(value)
	case "identity-grid":
		return s.identityPicturesOf([]ui.InspectionChoice{{Value: value}}, true)[value]
	case "class":
		if value < math.MinInt16 || value > math.MaxInt16 {
			return nil
		}
		return s.unitPreview(x.unitClass(int16(value)), 0)
	case "kind", "kind-grid":
		if id, ok := otherStructureKind.class(value); ok {
			set, ok := s.otherGameStructures()
			if !ok {
				return nil
			}
			c, ok := otherStructureClass(set, id)
			if !ok {
				return nil
			}
			return s.otherStructurePreview(set, id, c)
		}
		if x.structures == nil || value <= 0 || value >= int64(len(x.structures.Classes)) {
			return nil
		}
		if c := x.structures.Classes[value]; c != nil {
			_, inTable := mapload.StructureMaxHealth(x.table, byte(value))
			palette, _ := editorPalette(structurePaletteInput(c, inTable, x.editorTables()))
			if key == "kind-grid" && (structureGridMapPalettes[palette] || ownStructurePortrait(c) == nil) {
				if pic := structureGridPicture(x.structures, value, c); pic != nil {
					return pic
				}
				if c.PreviewFrame != nil {
					return c.PreviewFrame.RGBA()
				}
				return nil
			}
			return c.Portrait
		}
	}
	return nil
}

// structureGridPicture is the picture the palette grid shows of class value
// of set: the class's own frames placed on a small grid as the map draws
// them. Nil when no frame places.
func structureGridPicture(set *terrain.StructureSet, value int64, c *terrain.StructureClass) *image.RGBA {
	w, h := max(3, c.TileWidth), max(2, c.TileHeight)
	g := terrain.Grid{Width: w, Height: h, Structures: []terrain.StructureRecord{{Key: uint32(value), VariableWidth: w, VariableHeight: h}}}
	places, _, _ := terrain.StructurePlacements(g, set, nil, 0)
	var bounds image.Rectangle
	for _, p := range places {
		bounds = bounds.Union(p.Rect())
	}
	if bounds.Empty() {
		return nil
	}
	pic := image.NewRGBA(image.Rectangle{Max: bounds.Size()})
	for _, p := range places {
		at := p.TopLeft.Sub(bounds.Min)
		terrain.BlitStatic(pic, p.Frame, at.X, at.Y)
	}
	return pic
}

// otherStructurePreview is the palette picture of the other game's structure
// class id of set: its registry picture where its palette takes one, else
// its frames placed as the map draws them.
func (s *mapInspectionEdits) otherStructurePreview(set *terrain.StructureSet, id int, c *terrain.StructureClass) *image.RGBA {
	x := s.inspector
	art, _ := s.otherGameArt()
	_, inTable := mapload.StructureMaxHealth(art.table, byte(id))
	palette, _ := editorPalette(structurePaletteInput(c, inTable, x.editorTables()))
	if own := ownStructurePortrait(c); !structureGridMapPalettes[palette] && own != nil {
		return own
	}
	return structureGridPicture(set, int64(id), c)
}

// unitPreview is class sheet c's first frame at tier in the direction a
// placed unit faces by default, as the map draws it; nil for a sheet with
// none.
func (s *mapInspectionEdits) unitPreview(c *terrain.UnitClass, tier int) *image.RGBA {
	frames := c.TierFrames(tier)
	if len(frames) == 0 {
		return nil
	}
	idx, _ := terrain.SelectUnitFrame(c.Anim, len(frames), false, 0, 0, 0)
	return frames[idx].RGBA()
}

var _ ui.InspectionNewRecords = (*mapInspectionEdits)(nil)

// AddKinds are the record kinds the map's row assembles.
func (s *mapInspectionEdits) AddKinds() []ui.RecordKind {
	return s.row().adds
}
