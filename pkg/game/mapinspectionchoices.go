package game

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/shopstock"
	"againrom/pkg/ui"
)

// fieldChoiceAsk is an editor field whose choices are asked.
type fieldChoiceAsk struct {
	kind   ui.RecordKind
	index  int
	key    string
	script *alm.Script
}

// fieldChoiceRow serves its kinds (none: every kind; scripted: the script
// node kinds) and its field (a key prefix when prefix).
type fieldChoiceRow struct {
	kinds    []ui.RecordKind
	scripted bool
	field    string
	prefix   bool
	script   bool
	pad      []image.Point
	items    bool
	supply   func(s *mapInspectionEdits, a fieldChoiceAsk) []ui.InspectionChoice
}

// fieldChoiceRows is the field-choice registry, asked in order.
var fieldChoiceRows = []fieldChoiceRow{
	{scripted: true, field: "value", prefix: true, script: true, supply: scriptParameterChoices},
	{scripted: true, field: "opcode", script: true, supply: scriptOperationChoices},
	{scripted: true, field: "type", prefix: true, script: true, supply: enumerationChoices(mapload.ScriptParameterNames[:])},
	{scripted: true, field: "cmp", prefix: true, script: true, supply: enumerationChoices(mapload.ScriptComparisons[:])},
	{scripted: true, field: "once", script: true, supply: fixedChoices(fixedChoice{0, "Repeat while true"}, fixedChoice{1, "At most once"})},
	{kinds: []ui.RecordKind{ui.KindTrigger}, field: "left", prefix: true, script: true, supply: scriptLinkChoices},
	{kinds: []ui.RecordKind{ui.KindTrigger}, field: "right", prefix: true, script: true, supply: scriptLinkChoices},
	{kinds: []ui.RecordKind{ui.KindTrigger}, field: "action", prefix: true, script: true, supply: scriptLinkChoices},
	{scripted: true, prefix: true, script: true, supply: noChoices},
	{kinds: []ui.RecordKind{ui.KindEnchantment}, field: "castkind", supply: castKindChoices},
	{kinds: []ui.RecordKind{ui.KindEnchantment}, field: "spell", supply: castSpellChoices},
	{kinds: []ui.RecordKind{ui.KindUnit}, field: "definition", supply: unitDefinitionChoices},
	{kinds: []ui.RecordKind{ui.KindStructure}, field: "kind", supply: structureKindChoices},
	{kinds: []ui.RecordKind{ui.KindStructure}, field: "identity", supply: noChoices},
	{field: "owner", supply: ownerChoices},
	{field: "face", supply: faceChoices},
	{field: "sex", supply: wordChoices("editor.unit.look.male", "editor.unit.look.female")},
	{kinds: []ui.RecordKind{ui.KindUnit}, field: "facing", pad: []image.Point{{0, 0}, {0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}, supply: wordChoices("editor.unit.facing.random",
		"editor.unit.facing.1", "editor.unit.facing.2", "editor.unit.facing.3", "editor.unit.facing.4",
		"editor.unit.facing.5", "editor.unit.facing.6", "editor.unit.facing.7", "editor.unit.facing.8")},
	{field: "recipeitem", supply: recipeItemChoices},
	{kinds: []ui.RecordKind{ui.KindSack, ui.KindStock}, field: "recipe", prefix: true, supply: stockRecipeChoices},
	{field: "recipe", prefix: true, supply: recipeChoices},
	{field: "item", items: true, supply: catalogChoices("item", "")},
	{kinds: []ui.RecordKind{ui.KindSack, ui.KindStock}, field: "item", prefix: true, items: true, supply: stockItemChoices},
	{field: "item", prefix: true, items: true, supply: catalogChoices("item", "Remove this item")},
	{field: "additem", items: true, supply: catalogChoices("item", "")},
	{field: "addeffect", supply: catalogChoices("effect", "")},
	{field: "effect", prefix: true, supply: catalogChoices("effect", "Remove this effect")},
	{prefix: true, supply: keyCatalogChoices},
}

func (r fieldChoiceRow) serves(a fieldChoiceAsk) bool {
	if r.script && a.script == nil || r.scripted && !a.kind.Scripted() || len(r.kinds) != 0 && !slices.Contains(r.kinds, a.kind) {
		return false
	}
	if r.prefix {
		return strings.HasPrefix(a.key, r.field)
	}
	return a.key == r.field
}

func (s *mapInspectionEdits) fieldChoiceOffer(a fieldChoiceAsk) ui.InspectionNewStep {
	for _, r := range fieldChoiceRows {
		if r.serves(a) {
			offer := ui.InspectionNewStep{Choices: r.supply(s, a), ChoicePad: r.pad}
			if r.items {
				offer.Groups, offer.Pictures = s.inspector.itemGroups, s.itemPictures
			}
			return offer
		}
	}
	return ui.InspectionNewStep{}
}

func (s *mapInspectionEdits) fieldChoices(a fieldChoiceAsk) []ui.InspectionChoice {
	return s.fieldChoiceOffer(a).Choices
}

func (s *mapInspectionEdits) RecordChoices(kind ui.RecordKind, index int, key string) []ui.InspectionChoice {
	return s.fieldChoices(fieldChoiceAsk{kind: kind, index: index, key: key})
}

func noChoices(*mapInspectionEdits, fieldChoiceAsk) []ui.InspectionChoice { return nil }

type fixedChoice struct {
	value int64
	text  string
}

func fixedChoices(rows ...fixedChoice) func(*mapInspectionEdits, fieldChoiceAsk) []ui.InspectionChoice {
	return func(s *mapInspectionEdits, _ fieldChoiceAsk) []ui.InspectionChoice {
		out := make([]ui.InspectionChoice, len(rows))
		for i, r := range rows {
			out[i] = s.inspector.textChoice(r.value, r.text)
		}
		return out
	}
}

func enumerationChoices(names []string) func(*mapInspectionEdits, fieldChoiceAsk) []ui.InspectionChoice {
	return func(s *mapInspectionEdits, _ fieldChoiceAsk) []ui.InspectionChoice {
		var out []ui.InspectionChoice
		for i, name := range names {
			out = append(out, s.inspector.textChoice(int64(i), name))
		}
		return out
	}
}

func wordChoices(words ...string) func(*mapInspectionEdits, fieldChoiceAsk) []ui.InspectionChoice {
	return func(s *mapInspectionEdits, _ fieldChoiceAsk) []ui.InspectionChoice {
		return s.inspector.wordChoices(words...)
	}
}

func catalogChoices(category, remove string) func(*mapInspectionEdits, fieldChoiceAsk) []ui.InspectionChoice {
	return func(s *mapInspectionEdits, _ fieldChoiceAsk) []ui.InspectionChoice {
		rows := s.inspector.recordCatalog(category)
		if remove != "" {
			rows = append([]ui.InspectionChoice{s.inspector.textChoice(0, remove)}, rows...)
		}
		return rows
	}
}

func keyCatalogChoices(s *mapInspectionEdits, a fieldChoiceAsk) []ui.InspectionChoice {
	return s.inspector.recordCatalog(a.key)
}

// castSpellChoices are the spells a type-9 record takes: the one event its
// field table holds it at, or the catalog. The game's cell move is named a
// teleport, and joins a catalog without it when a cell's record takes it.
func castSpellChoices(s *mapInspectionEdits, a fieldChoiceAsk) []ui.InspectionChoice {
	fields := s.model.SpellTemplateFields(mapedit.SpellConstructor(0))
	if a.index >= 0 {
		fields, _ = s.model.Fields(mapedit.KindEnchantment, a.index)
	}
	move := int64(cellMoveOf(s.model))
	teleport := s.inspector.wordChoice(move, "editor.second.action.25.teleport")
	for _, f := range fields {
		if f.Key != "spell" {
			continue
		}
		if f.Min == f.Max {
			if f.Min != move {
				teleport.Value, teleport.Label = f.Min, fmt.Sprintf("%d", f.Min)
			}
			return []ui.InspectionChoice{teleport}
		}
		out := keyCatalogChoices(s, a)
		recipe := slices.ContainsFunc(fields, func(f mapedit.Field) bool { return f.Key == "head" })
		if move != 0 && !recipe && move >= f.Min && move <= f.Max && !slices.ContainsFunc(out, func(c ui.InspectionChoice) bool { return c.Value == move }) {
			out = append(out, teleport)
		}
		return s.itemSpellChoices(a.index, out)
	}
	return keyCatalogChoices(s, a)
}

func scriptOperationChoices(s *mapInspectionEdits, a fieldChoiceAsk) []ui.InspectionChoice {
	var out []ui.InspectionChoice
	for _, row := range mapload.ScriptOperations(a.kind == ui.KindCondition) {
		out = append(out, s.inspector.textChoice(int64(row.Opcode), row.Name))
	}
	return out
}

func scriptLinkChoices(s *mapInspectionEdits, a fieldChoiceAsk) []ui.InspectionChoice {
	out := []ui.InspectionChoice{s.inspector.textChoice(0, "Empty")}
	action := strings.HasPrefix(a.key, "action")
	nodes := a.script.Conditions
	if action {
		nodes = a.script.Actions
	}
	counts := map[uint32]int{}
	for _, n := range nodes {
		counts[n.ID]++
	}
	for _, n := range nodes {
		if n.ID > 0 && counts[n.ID] == 1 && !(action && n.Opcode >= 0x10000) {
			out = append(out, s.inspector.textChoice(int64(n.ID), fmt.Sprintf("%d: %s", n.ID, n.Label)))
		}
	}
	return out
}

func castKindChoices(s *mapInspectionEdits, _ fieldChoiceAsk) []ui.InspectionChoice {
	var out []ui.InspectionChoice
	for i := 0; i < 4; i++ {
		out = append(out, s.inspector.wordChoice(int64(i), castWords.Mode[i]))
	}
	return out
}

func ownerChoices(s *mapInspectionEdits, _ fieldChoiceAsk) []ui.InspectionChoice {
	m, err := s.model.View()
	if err != nil {
		return nil
	}
	var out []ui.InspectionChoice
	for i, p := range m.Groups {
		out = append(out, s.inspector.playerChoice(i+1, s.model.TextField(alm.PlayerNameText).Decode([]byte(p.Name))))
	}
	return out
}

func faceChoices(s *mapInspectionEdits, a fieldChoiceAsk) []ui.InspectionChoice {
	out := []ui.InspectionChoice{s.inspector.wordChoice(0, "editor.unit.look.inherit")}
	m, err := s.model.View()
	if err != nil || a.index < 0 || a.index >= len(m.Units) {
		return out
	}
	u := m.Units[a.index]
	dir, _, ok := mapload.PlacedFigure(u, s.inspector.table)
	if !ok {
		return out
	}
	faces, _ := s.figureFaces(dir)
	out = append(out, faces...)
	if _, face, stored := mapload.AuthoredFace(u, s.inspector.table); stored && !hasFace(faces, int64(face)) {
		out = append(out, s.inspector.textChoice(int64(face), fmt.Sprintf(s.inspector.word("editor.unit.look.nodoll"), face)))
	}
	return out
}

func (x *MapInspector) figureFaceChoices(dir data.FigureDir) []ui.InspectionChoice {
	cache := fmt.Sprintf("face:%s", dir)
	if x.recordOptions == nil {
		x.recordOptions = map[string][]ui.InspectionChoice{}
	}
	if choices, ok := x.recordOptions[cache]; ok {
		return choices
	}
	var choices []ui.InspectionChoice
	pictures := map[int64]*image.RGBA{}
	for face := int64(1); face <= 127; face++ {
		if figure := x.gameFigure(dir, int(face)); figure != nil {
			choices = append(choices, x.textChoice(face, fmt.Sprintf("%d", face)))
			pictures[face] = figure
		}
	}
	x.recordOptions[cache] = choices
	if x.recordPictures == nil {
		x.recordPictures = map[string]map[int64]*image.RGBA{}
	}
	x.recordPictures[cache] = pictures
	return choices
}

func recipeItemChoices(s *mapInspectionEdits, a fieldChoiceAsk) []ui.InspectionChoice {
	m, err := s.model.View()
	if err != nil {
		return nil
	}
	loot, err := m.Loot()
	if err != nil || a.index < 0 || a.index >= len(loot.Records) {
		return nil
	}
	var out []ui.InspectionChoice
	for i, item := range loot.Records[a.index].Elements {
		name := s.inspector.fontUTF8(mapload.ItemDisplayName(s.inspector.table, mapload.ItemSubject{Code: mapload.LootCode(item, s.inspector.table), Form: mapload.ItemNameEditorList}))
		place := fmt.Sprintf(s.inspector.word("editor.plain.item"), i+1)
		out = append(out, encodedChoice(int64(i+1), place+": "+name))
	}
	return out
}

// ItemLook is an item code's name, the editor list's form of the item-name
// builder, and the icon the inventory shows for it. An item of an own material
// the table lacks looks as the item of its base.
func (s *mapInspectionEdits) ItemLook(code int64) (string, *image.RGBA) {
	x := s.inspector
	if x == nil || code <= 0 || code > math.MaxUint32 {
		return "", nil
	}
	item := mapload.LootCode(alm.LootElement{Code: uint32(code)}, x.table)
	subject := editorItemSubject(x.table, item)
	name := x.fontUTF8(mapload.ItemDisplayName(x.table, subject))
	var src entrySource
	if art := x.archives.artSource(); art != nil {
		src = art
	}
	if x.recordPictures == nil {
		x.recordPictures = map[string]map[int64]*image.RGBA{}
	}
	if x.recordPictures["item"] == nil {
		x.recordPictures["item"] = map[int64]*image.RGBA{}
	}
	if x.recordPictures["item.icons"] == nil {
		x.recordPictures["item.icons"] = map[int64]*image.RGBA{}
	}
	var icon *image.RGBA
	if m, ok := s.itemSpriteRow(code); ok {
		icon = s.itemsPictureBy(m.Sprite, 0, itemPicture)
	} else {
		icon, _ = itemIcon(src, x.table, item, x.recordPictures["item.icons"])
	}
	x.recordPictures["item"][code] = icon
	return name, icon
}

var _ ui.InspectionItemLook = (*mapInspectionEdits)(nil)

func recipeChoices(s *mapInspectionEdits, _ fieldChoiceAsk) []ui.InspectionChoice {
	m, err := s.model.View()
	if err != nil {
		return nil
	}
	x := s.inspector
	out := []ui.InspectionChoice{x.wordChoice(0, "editor.inventory.norecipe")}
	spells := x.recordCatalog("spell")
	for i, recipe := range m.Enchantments {
		if recipe.X == 0 && recipe.Y == 0 {
			cast, struck := shopstock.CastSpell(shopstock.OperandLow(recipe.SpellRaw))
			id := int64(cast)
			spell := fmt.Sprintf(x.word("editor.inventory.spellnumber"), id)
			for _, c := range spells {
				if c.Value == id {
					spell = strings.TrimPrefix(c.Label, fmt.Sprintf("%d: ", id))
					break
				}
			}
			if struck {
				spell += " (" + x.word("editor.cast.weapon.struck") + ")"
			}
			out = append(out, encodedChoice(int64(i+1), fmt.Sprintf(x.word("editor.inventory.recipe"), i+1, spell, len(recipe.Elements))))
		}
	}
	return out
}

// stockRecipeChoices are a sack item's recipe choices: none, a new recipe
// of the item's own, a copy of each recipe for the item alone, and each
// recipe shared as it stands, under its own label, which the row shows for
// the item's current link. The unit's own recipe rows ask "recipe" and
// take recipeChoices.
func stockRecipeChoices(s *mapInspectionEdits, a fieldChoiceAsk) []ui.InspectionChoice {
	shared := recipeChoices(s, a)
	if a.key == "recipe" || len(shared) == 0 {
		return shared
	}
	x := s.inspector
	out := []ui.InspectionChoice{shared[0], x.wordChoice(-1, "editor.equipment.newrecipe")}
	for _, c := range shared[1:] {
		out = append(out, encodedChoice(-c.Value-1, fmt.Sprintf(x.word("editor.inventory.recipecopy"), c.Label)))
	}
	return append(out, shared[1:]...)
}

// stockItemChoices are a sack item's choices: remove it, any extra choice
// the row offers (not for a unit's worn item, whose slot holds one), or
// another item.
func stockItemChoices(s *mapInspectionEdits, a fieldChoiceAsk) []ui.InspectionChoice {
	rows := catalogChoices("item", "Remove this item")(s, a)
	element, part, ok := stockItemField(a.key)
	if !ok || part != "" || len(rows) == 0 {
		return rows
	}
	var cur data.ItemCode
	worn := false
	if m, err := s.model.View(); err == nil {
		if loot, err := m.Loot(); err == nil && a.index >= 0 && a.index < len(loot.Records) && element <= len(loot.Records[a.index].Elements) {
			cur = mapload.LootCode(loot.Records[a.index].Elements[element-1], s.inspector.table)
			worn = loot.Records[a.index].Owner != 0 && loot.Records[a.index].Elements[element-1].Field04 != 0
		}
	}
	rows = s.withSecondItemChoice(rows, cur)
	if worn {
		return rows
	}
	extra := s.row().stockChoices
	out := make([]ui.InspectionChoice, 0, len(rows)+len(extra))
	out = append(out, rows[0])
	for _, c := range extra {
		out = append(out, s.inspector.wordChoice(c.value, c.word))
	}
	return append(out, rows[1:]...)
}

// withSecondItemChoice adds the Data.bin row name for a second-game sack item
// code that the shipped item-name table does not list (R2-ENGINE-1513,
// R2-ASSET-319).
func (s *mapInspectionEdits) withSecondItemChoice(rows []ui.InspectionChoice, code data.ItemCode) []ui.InspectionChoice {
	x := s.inspector
	subject := editorItemSubject(x.table, code)
	if code == 0 || subject.Rows == nil {
		return rows
	}
	for _, c := range rows {
		if c.Value == int64(code) {
			return rows
		}
	}
	name := x.fontUTF8(mapload.ItemDisplayName(x.table, subject))
	return append(rows, x.textChoice(int64(code), fmt.Sprintf("%d: %s", code, name)))
}

// editorItemSubject is the item the editor names for code: a code the game's
// rows resolve in the table is named by those rows, any other by the editor
// list's form.
func editorItemSubject(t *mapload.Table, code data.ItemCode) mapload.ItemSubject {
	s := mapload.ItemSubject{Code: code, Form: mapload.ItemNameEditorList}
	if rows := itemRowsOf(t, code.Word()); rows.Resolves(t) {
		s.Rows, s.Form = rows, mapload.ItemNamePlayer
	}
	return s
}

type choiceCatalog struct {
	cache     string
	zeroLabel string // the word id of the choice 0
	dedup     bool
	// text is how the page writes the row of a value by its table's name; nil
	// writes the name itself.
	text       func(x *MapInspector, value int64, name string) string
	built      func(x *MapInspector, rows []ui.InspectionChoice)
	rows       func(x *MapInspector, emit func(value int64, name string))
	currentRow func(s *mapInspectionEdits, a fieldChoiceAsk) (ui.InspectionChoice, bool)
}

type editorChoiceCatalogs struct {
	unitDefinitions []unitDefinitionRow
	structures      structureTableRow
}

// structureTableRow is where a game names its structure kinds: whether the
// table is loaded and the entry of a kind's low byte. structureKindCatalog
// builds every game's kind catalog from it.
type structureTableRow struct {
	present func(x *MapInspector) bool
	entry   func(x *MapInspector, kind uint32) structureEntry
	// kindMin is the least kind the format accepts; the second game's only
	// bound is the table lookup.
	kindMin int64
	// extended offers a placed kind above one byte as it stands, named by the
	// entry of its low byte.
	extended bool
}

// structureKindCatalog is the kind catalog over a game's structure table:
// every one-byte kind whose entry is present, and an extended kind placed on
// the asked structure when the row admits them.
func structureKindCatalog(t structureTableRow) choiceCatalog {
	cat := choiceCatalog{
		cache: "kind",
		dedup: true,
		text:  func(x *MapInspector, kind int64, name string) string { return x.buildingText(uint32(kind), name) },
		rows: func(x *MapInspector, emit func(int64, string)) {
			for kind := 1; kind <= math.MaxUint8; kind++ {
				if e := t.entry(x, uint32(kind)); e.present {
					emit(int64(kind), e.name)
				}
			}
		},
	}
	if t.extended {
		cat.currentRow = func(s *mapInspectionEdits, a fieldChoiceAsk) (ui.InspectionChoice, bool) {
			return extendedKindChoice(t, s, a)
		}
	}
	return cat
}

func serverIDCatalog(cache, zeroLabel string, pick func(*mapload.Table) data.Collection, serverID func([]int32) (int32, bool), skipUnnamed, encode bool) choiceCatalog {
	return choiceCatalog{
		cache:     cache,
		zeroLabel: zeroLabel,
		dedup:     true,
		text:      unitRowText,
		rows: func(x *MapInspector, emit func(int64, string)) {
			if x.table == nil {
				return
			}
			c := pick(x.table)
			for i := 1; c != nil && i < c.Len(); i++ {
				name := x.fontUTF8(c.EntryName(i))
				if skipUnnamed && name == "" {
					continue
				}
				sid, ok := serverID(c.EntryParams(i))
				if !ok {
					continue
				}
				emit(int64(uint32(sid)), name)
			}
		},
	}
}

var (
	firstDefinitionCatalog = serverIDCatalog("definition", "editor.unit.byclass", func(t *mapload.Table) data.Collection { return t.Humans }, data.HumanServerID, false, false)
	secondUnitDefCatalog   = serverIDCatalog("second-def-units", "", func(t *mapload.Table) data.Collection { return t.Units }, data.UnitServerID, true, true)
	secondHumanDefCatalog  = serverIDCatalog("second-def-humans", "", func(t *mapload.Table) data.Collection { return t.Humans }, data.HumanServerID, true, true)
)

var firstChoiceCatalogs = editorChoiceCatalogs{
	unitDefinitions: []unitDefinitionRow{{catalog: firstDefinitionCatalog}},
	structures: structureTableRow{
		present: func(x *MapInspector) bool { return x.structures != nil },
		entry: func(x *MapInspector, kind uint32) structureEntry {
			id := int(byte(kind))
			if x.structures != nil && id > 0 && x.structures.Classes[id] != nil {
				return structureEntry{id, x.structures.Classes[id].Name, true}
			}
			return structureEntry{}
		},
		kindMin: 1,
	},
}

var secondChoiceCatalogs = editorChoiceCatalogs{
	unitDefinitions: []unitDefinitionRow{
		{flags: alm.SecondUnitFlagHuman, catalog: secondHumanDefCatalog},
		{catalog: secondUnitDefCatalog},
	},
	structures: structureTableRow{
		present: func(x *MapInspector) bool { return x.table != nil },
		entry: func(x *MapInspector, kind uint32) structureEntry {
			row, name, ok := mapload.BuildingName(x.table, kind)
			return structureEntry{row, name, ok}
		},
		kindMin:  math.MinInt64,
		extended: true,
	},
}

// unitDefinitionRow is the catalog of the units that meet flags; no flags
// meets every unit.
type unitDefinitionRow struct {
	flags   uint32
	catalog choiceCatalog
}

// unitDefinitionCatalog is the catalog of the first row the asked unit meets.
func unitDefinitionCatalog(rows []unitDefinitionRow, s *mapInspectionEdits, a fieldChoiceAsk) (choiceCatalog, bool) {
	for _, r := range rows {
		if r.flags == 0 {
			return r.catalog, true
		}
		m, err := s.model.View()
		if err != nil || a.index < 0 || a.index >= len(m.Units) {
			return choiceCatalog{}, false
		}
		if m.Units[a.index].Flags&r.flags != 0 {
			return r.catalog, true
		}
	}
	return choiceCatalog{}, false
}

// extendedKindChoice is the asked structure's placed kind when it stands
// above one byte and t names the entry of its low byte.
func extendedKindChoice(t structureTableRow, s *mapInspectionEdits, a fieldChoiceAsk) (ui.InspectionChoice, bool) {
	if a.index < 0 {
		return ui.InspectionChoice{}, false
	}
	m, err := s.model.View()
	if err != nil || a.index >= len(m.Objects) {
		return ui.InspectionChoice{}, false
	}
	raw := m.Objects[a.index].Kind
	if raw == uint32(uint8(raw)) {
		return ui.InspectionChoice{}, false
	}
	if e := t.entry(s.inspector, raw); e.present {
		x := s.inspector
		return x.namedChoice(int64(raw), fmt.Sprintf("%d: %s", e.row, x.buildingText(raw, e.name)), fmt.Sprintf("%d: %s", e.row, e.name)), true
	}
	return ui.InspectionChoice{}, false
}

// choiceCatalogs are the catalogs of the game whose table the editor reads.
func (x *MapInspector) choiceCatalogs() editorChoiceCatalogs {
	if x.table != nil {
		return tableFiles(x.table).choiceCatalogs
	}
	return filesOf(x.installGame()).choiceCatalogs
}

func (x *MapInspector) buildChoiceList(cat choiceCatalog) []ui.InspectionChoice {
	if x.recordOptions == nil {
		x.recordOptions = make(map[string][]ui.InspectionChoice)
	}
	if rows, ok := x.recordOptions[cat.cache]; ok {
		return slices.Clone(rows)
	}
	var rows []ui.InspectionChoice
	seen := map[int64]bool{}
	add := func(value int64, name string) {
		if cat.dedup && seen[value] {
			return
		}
		seen[value] = true
		if name == "" {
			name = fmt.Sprintf("raw %s %d", cat.cache, value)
		}
		text := name
		if cat.text != nil {
			text = cat.text(x, value, name)
		}
		rows = append(rows, x.namedChoice(value, fmt.Sprintf("%d: %s", value, text), fmt.Sprintf("%d: %s", value, name)))
	}
	if cat.zeroLabel != "" {
		add(0, x.word(cat.zeroLabel))
	}
	if cat.rows != nil {
		cat.rows(x, add)
	}
	slices.SortFunc(rows, func(a, b ui.InspectionChoice) int {
		if a.Value < b.Value {
			return -1
		}
		if a.Value > b.Value {
			return 1
		}
		return 0
	})
	x.recordOptions[cat.cache] = slices.Clone(rows)
	if cat.built != nil {
		cat.built(x, rows)
	}
	return rows
}

func (s *mapInspectionEdits) choiceList(cat choiceCatalog, a fieldChoiceAsk) []ui.InspectionChoice {
	rows := s.inspector.buildChoiceList(cat)
	if cat.currentRow != nil {
		if extra, ok := cat.currentRow(s, a); ok {
			rows = append(rows, extra)
		}
	}
	return rows
}

func unitDefinitionChoices(s *mapInspectionEdits, a fieldChoiceAsk) []ui.InspectionChoice {
	cat, ok := unitDefinitionCatalog(s.inspector.choiceCatalogs().unitDefinitions, s, a)
	if !ok {
		return nil
	}
	return s.choiceList(cat, a)
}

func structureKindChoices(s *mapInspectionEdits, a fieldChoiceAsk) []ui.InspectionChoice {
	return s.choiceList(structureKindCatalog(s.inspector.choiceCatalogs().structures), a)
}

// recordCatalog is the choice list of the record catalog named category: a row
// of recordCatalogRows or the game's structure kind row.
func (x *MapInspector) recordCatalog(category string) []ui.InspectionChoice {
	cats := append([]choiceCatalog{structureKindCatalog(x.choiceCatalogs().structures)}, recordCatalogRows...)
	i := slices.IndexFunc(cats, func(c choiceCatalog) bool { return c.cache == category })
	if i < 0 {
		return nil
	}
	return x.buildChoiceList(cats[i])
}

// recordCatalogRows are the editor's record catalogs, duplicates kept.
var recordCatalogRows = []choiceCatalog{
	{cache: "class", text: unitRowText, rows: func(x *MapInspector, emit func(int64, string)) {
		if x.units == nil {
			return
		}
		for id, c := range x.units.Classes {
			if id >= math.MinInt16 && id <= math.MaxInt16 && c != nil {
				if _, err := x.secondaryKey(int16(id)); err == nil {
					emit(int64(id), c.Name)
				}
			}
		}
	}},
	{cache: "item", rows: func(x *MapInspector, emit func(int64, string)) {
		if x.table == nil {
			return
		}
		for _, code := range mapload.ShippedItemCodes(x.table) {
			if code != 0 && !x.table.HeldPairMissing(code) {
				emit(int64(code), x.fontUTF8(mapload.ItemDisplayName(x.table, mapload.ItemSubject{Code: code, Form: mapload.ItemNameEditorList})))
			}
		}
		for _, code := range x.modPairCodes() {
			if x.table.HeldPairMissing(code) {
				continue
			}
			emit(int64(code), data.ComposedItemName(code, x.table.Shapes, x.table.Materials, x.table.Weapons, x.table.Shields, x.table.Armors))
		}
	}, built: func(x *MapInspector, rows []ui.InspectionChoice) { x.itemGroups = x.itemChoiceGroups(rows) }},
	{cache: "spell", rows: func(x *MapInspector, emit func(int64, string)) {
		emit(0, x.word("editor.param.nospell"))
		var names *TextTable
		if x.archives != nil {
			names = LoadTextTable(x.archives.Containers, SpellNamesTextPath, InstallTextCode(x.archives.Containers, x.archives.Game().Edition()))
		}
		if x.table == nil || x.table.Spells == nil {
			return
		}
		for i := 1; i < x.table.Spells.Len() && i <= math.MaxInt16; i++ {
			name := x.table.Spells.EntryName(i)
			if own := x.table.BroughtSpellName(i); own != "" {
				emit(int64(i), own)
				continue
			}
			if x.archives != nil {
				var ok bool
				name, ok = names.At(i - 1)
				if !ok {
					continue
				}
			}
			emit(int64(i), x.fontUTF8(name))
		}
	}},
	magicCatalog("effect", false),
	magicCatalog("head", true),
}

// magicCatalog lists the magic table as effects, or as head kinds.
func magicCatalog(cache string, head bool) choiceCatalog {
	return choiceCatalog{cache: cache, rows: func(x *MapInspector, emit func(int64, string)) {
		if head {
			emit(0, "Raw head A 0")
		}
		if x.table == nil || x.table.Magic == nil {
			return
		}
		for i := 1; i < x.table.Magic.Len() && i <= math.MaxUint8; i++ {
			id, nameID := i, i
			if head {
				if i <= 43 {
					continue
				}
				id = i - 43
			} else if i == 41 {
				nameID = 49
			}
			if nameID < x.table.Magic.Len() {
				emit(int64(id), x.fontUTF8(x.table.Magic.EntryName(nameID)))
			}
		}
	}}
}

// editorCatalogRow is how the editor's palettes list an install's data.bin
// rows: the identities alone a placement can be keyed to, or every named
// row; and the label of a unit whose keys reach no row.
type editorCatalogRow struct {
	// keyedOnly lists only the identities a placement can be keyed to.
	keyedOnly bool
	// unlisted is the palette of a structure row no palette lists.
	unlisted ui.Palette
	// unkeyedKey is the placement key the label of a unit whose keys reach
	// no row prints, in that key's word, with its unit and its cell.
	unkeyedKey placementKey
}

// placementKey names the key of a placement a label prints.
type placementKey uint8

const (
	classKey placementKey = iota
	serverKey
)

// unkeyedUnitWords are the labels of a unit whose keys reach no row, by the
// key they print.
var unkeyedUnitWords = [...]string{classKey: "editor.unit.label.none", serverKey: "editor.unit.label.norow"}

// of is u's key k as a number.
func (k placementKey) of(u alm.Unit) int64 {
	return [...]int64{classKey: int64(u.ClassID), serverKey: int64(u.ServerID)}[k]
}

// firstEditorCatalog lists the identities a placement can be keyed to and
// names an unkeyed unit by its class key; secondEditorCatalog lists every
// row and names it by its server id.
var (
	firstEditorCatalog  = editorCatalogRow{keyedOnly: true, unlisted: ui.PaletteNone, unkeyedKey: classKey}
	secondEditorCatalog = editorCatalogRow{keyedOnly: false, unlisted: ui.PaletteOwn, unkeyedKey: serverKey}
)

// editorCatalog is the install's row of the editor's catalog lists.
func (x *MapInspector) editorCatalog() editorCatalogRow {
	return filesOf(x.installGame()).editorCatalog
}
