package mapedit

import (
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/scriptprofile"
)

const enchantmentHead = 26

// SpellPowerMax is the highest power a trap, a unit's own spell, a casting
// structure or an item recipe takes, on every route of both games.
const SpellPowerMax = math.MaxUint8

// enchantmentSection is the type-9 row of a format whose records take the
// field table fields.
func enchantmentSection(fields func(*Editor, []byte) []Field) *section {
	return &section{name: "enchantment", typeID: alm.TypeTileMarkers, layout: enchantmentLayout, x: 4, y: 8, cellShift: 8,
		length: enchantmentLength, omitted: enchantmentOmitted, cellless: notCellSpell, checkCell: checkSpellCell, fields: fields,
		deleteParts: enchantmentDeleteParts,
	}
}

// enchantmentOmitted is how many leading bytes of a record the map's type-9
// section leaves out. The editor's records are always the whole head: walk
// widens what it reads and narrows what it writes.
func enchantmentOmitted(e *Editor, sp span) int {
	if sp.payloadSize < 4 {
		return 0
	}
	return alm.EnchantmentOmitted(e.u32(alm.FileFormatVersion), e.u32(sp.payloadOff), e.data[sp.payloadOff+4:sp.payloadOff+sp.payloadSize])
}

// untagged reports a map whose type-9 records hold no tag word.
func (e *Editor) untagged() bool {
	sp, ok := e.locate().at(alm.TypeTileMarkers)
	return ok && enchantmentOmitted(e, sp) > 0
}

func enchantmentDeleteParts(e *Editor, recipes walk, index int) ([]part, error) {
	rec := recipes.record(e, index)
	spatial := !spellCellless(rec)
	if spatial && !spellRecordKnown(rec) {
		return nil, fmt.Errorf("mapedit: unknown spell record kind is read-only")
	}
	if !e.locate().carries(alm.TypeLoot) {
		return nil, nil
	}
	loot, err := e.walkSection(KindLoot, "check item links before deleting a recipe")
	if err != nil {
		return nil, err
	}
	var out []part
	last := map[uint32]int{}
	for i := 0; i < loot.n(); i++ {
		at, size := loot.at(i)
		for p := at + e.lootHead() + 6; p < at+size; p += alm.LootElementSize {
			link := e.u32(p)
			if link == uint32(index)+1 && !spatial {
				return nil, fmt.Errorf("mapedit: recipe %d is still linked by loot record %d; clear its item recipe link first", index+1, i)
			}
			if link > uint32(index)+1 && (!spatial || link <= uint32(recipes.n())) {
				var b [4]byte
				binary.LittleEndian.PutUint32(b[:], link-1)
				change := replace(p, e.data[p:p+4], b[:])
				if previous, ok := last[link]; spatial && ok {
					out[previous] = change
				} else {
					last[link] = len(out)
					out = append(out, change)
				}
			}
		}
	}
	return out, nil
}

// recipeRemovalParts removes the item recipes only the loot records gone link
// and renumbers the links that stay. The game can read a recipe left without
// its item as a unit's spell (ALM-T9CONTROL-175).
func (e *Editor) recipeRemovalParts(loot walk, gone []int) []part {
	if !e.locate().carries(alm.TypeTileMarkers) {
		return nil
	}
	recipes, err := e.walkSection(KindEnchantment, "remove the recipes of a removed stock")
	if err != nil {
		return nil
	}
	links := func(i int, visit func(at int, link uint32)) {
		at, size := loot.at(i)
		for p := at + e.lootHead() + alm.LootElementMarker; p < at+size; p += alm.LootElementSize {
			if link := e.u32(p); link >= 1 && uint64(link) <= uint64(recipes.n()) {
				visit(p, link)
			}
		}
	}
	drop := map[int]bool{}
	for _, i := range gone {
		links(i, func(_ int, link uint32) {
			if spellCellless(recipes.record(e, int(link)-1)) {
				drop[int(link)-1] = true
			}
		})
	}
	var stay []int
	for i := range loot.n() {
		if !slices.Contains(gone, i) {
			stay = append(stay, i)
			links(i, func(_ int, link uint32) { delete(drop, int(link)-1) })
		}
	}
	if len(drop) == 0 {
		return nil
	}
	var out []part
	total := 0
	for _, i := range slices.Sorted(maps.Keys(drop)) {
		at, size := recipes.at(i)
		out = append(out, replace(at, e.data[at:at+size], nil))
		total += size
	}
	out = append(out, e.sizeWordPart(recipes.span, -total), e.wordPart(recipes.countAt, -len(drop)))
	for _, i := range stay {
		links(i, func(p int, link uint32) {
			if n := below(drop, int(link)-1); n > 0 {
				out = append(out, e.wordPart(p, -n))
			}
		})
	}
	return out
}

func enchantmentLength(_ *Editor, b []byte) int {
	return alm.EnchantmentRecordSize(b, 0)
}

func enchantmentLayout(e *Editor, sp span) (arrayLayout, error) {
	if sp.payloadSize < 4 {
		return arrayLayout{}, fmt.Errorf("type-9 payload has no count")
	}
	n := uint64(e.u32(sp.payloadOff))
	if n > uint64(sp.payloadSize-4)/uint64(enchantmentHead-enchantmentOmitted(e, sp)) {
		return arrayLayout{}, fmt.Errorf("type-9 record count exceeds its payload")
	}
	return arrayLayout{countAt: sp.payloadOff, first: 4, n: int(n)}, nil
}

// spellCellFields are the cell words of a trap: its own cell, then the source
// and the target its two elements hold.
var spellCellFields = []Field{
	{Cell: CellTriggerX, Key: CellTriggerX.Key(), Label: "editor.cast.x", Offset: 4, Width: 4, Min: 0, Max: 255},
	{Cell: CellTriggerY, Key: CellTriggerY.Key(), Label: "editor.cast.y", Offset: 8, Width: 4, Min: 0, Max: 255},
	{Cell: CellSourceX, Key: CellSourceX.Key(), Label: "editor.cast.sourcex", Offset: 26, Width: 2, Min: 0, Max: 255},
	{Cell: CellSourceY, Key: CellSourceY.Key(), Label: "editor.cast.sourcey", Offset: 28, Width: 2, Min: 0, Max: 255},
	{Cell: CellTargetX, Key: CellTargetX.Key(), Label: "editor.cast.targetx", Offset: 32, Width: 2, Min: 0, Max: 255},
	{Cell: CellTargetY, Key: CellTargetY.Key(), Label: "editor.cast.targety", Offset: 34, Width: 2, Min: 0, Max: 255},
}

func enchantmentFields(e *Editor, rec []byte) []Field {
	if spellCellless(rec) {
		return recipeFields(rec)
	}
	if !spellRecordKnown(rec) {
		return nil
	}
	// Power and scan range reach the game as their low bytes
	// (ALM-T9CAST-333), so both stop at 255 (DIV-4046). No unit takes the
	// power of its own spell's record (ALM-T9ACTOR-176).
	out := []Field{
		{Key: "spell", Label: "editor.cast.spell", Offset: 18, Width: 2, Min: 0, Max: 28},
		{Key: "power", Label: "editor.cast.power", Offset: 20, Width: 2, Min: 0, Max: SpellPowerMax, WholePower: binary.LittleEndian.Uint16(rec[12:]) != 8},
	}
	// The scan range is the tag word, which an untagged record does not hold.
	if binary.LittleEndian.Uint16(rec[12:]) == 4 && !e.untagged() {
		out = append(out, Field{Key: "range", Label: "editor.cast.range", Offset: 0, Width: 4, Min: 0, Max: math.MaxUint8})
	}
	if IsTrapKind(binary.LittleEndian.Uint16(rec[12:])) {
		cell := slices.Concat([]Field{{Key: "link", Label: "editor.cast.link", Offset: 14, Width: 4, Min: 0, Max: math.MaxUint32}},
			spellCellFields[:2], []Field{{Key: "castkind", Label: "editor.cast.kind", Offset: 12, Width: 2, Min: 0, Max: 3}}, spellCellFields[2:])
		if move := scriptprofile.VocabularyOf(e.Profile().Ops).CellMove; move != 0 && uint32(binary.LittleEndian.Uint16(rec[18:])) == move {
			cell = cellMoveFields(cell)
		}
		out = append(out, cell...)
	}
	return out
}

// recipeFields are the settable fields of an item's recipe, a type-9 record
// without a cell: the head effect, the spell and the counted effects, which
// both games put on the item that links it (ALM-T9CONTROL-175, R2-ENGINE-6127).
func recipeFields(rec []byte) []Field {
	out := []Field{
		{Key: "head", Label: "Head A (effect = low8(A+43))", Offset: 12, Width: 2, Min: 0, Max: math.MaxUint16},
		{Key: "base", Label: "Head B (low byte = base)", Offset: 14, Width: 2, Min: 0, Max: math.MaxUint16},
		{Key: "spread", Label: "Head C (low byte = spread)", Offset: 16, Width: 2, Min: 0, Max: math.MaxUint16},
		{Key: "spell", Label: "Spell id (0 = none)", Offset: 18, Width: 2, Min: 0, Max: math.MaxInt16},
		{Key: "power", Label: "Spell power (0..255)", Offset: 20, Width: 2, Signed: true, Min: 0, Max: SpellPowerMax},
	}
	n := (len(rec) - enchantmentHead) / 6
	for i := 0; i < n; i++ {
		p := enchantmentHead + 6*i
		out = append(out,
			Field{Key: fmt.Sprintf("effect%d", i+1), Label: fmt.Sprintf("Effect %d kind (0 removes)", i+1), Offset: p, Width: 2, Min: 0, Max: 255, Element: 6, Counter: 22},
			Field{Key: fmt.Sprintf("low%d", i+1), Label: fmt.Sprintf("Effect %d low word", i+1), Offset: p + 2, Width: 2, Min: 0, Max: math.MaxUint16},
			Field{Key: fmt.Sprintf("high%d", i+1), Label: fmt.Sprintf("Effect %d high word", i+1), Offset: p + 4, Width: 2, Min: 0, Max: math.MaxUint16})
	}
	return append(out, Field{Key: "addeffect", Label: "Add effect kind (1..255)", Offset: len(rec), Width: 2, Min: 1, Max: 255, Element: 6, Counter: 22})
}

func spellCellless(rec []byte) bool {
	return binary.LittleEndian.Uint32(rec[4:]) == 0 && binary.LittleEndian.Uint32(rec[8:]) == 0
}

func spellRecordKnown(rec []byte) bool {
	k := binary.LittleEndian.Uint16(rec[12:])
	return k == 4 || k == 8 || IsTrapKind(k) && len(rec) >= enchantmentHead+12
}

func notCellSpell(rec []byte) bool {
	return !spellRecordKnown(rec) || spellCellless(rec)
}

func checkSpellCell(x, y uint32) error {
	if x > 255 || y > 255 || x == 0 && y == 0 {
		return fmt.Errorf("mapedit: spell cell is outside the nonzero byte-coordinate map")
	}
	return nil
}

// SpellConstructor is the AddSpellFrom template that names kind's new
// record instead of a record of the map: every byte 0 but the kind, and a
// trap's two elements (ALM-EDITT9-328).
func SpellConstructor(kind uint16) int { return -int(kind) - 1 }

// spellTemplate is the record AddSpellFrom starts from and whether the
// constructor built it.
func (e *Editor) spellTemplate(template int) ([]byte, bool, error) {
	if template >= 0 {
		rec, err := e.Record(KindEnchantment, template)
		return rec, false, err
	}
	kind := -template - 1
	if kind != 4 && kind != 8 && !IsTrapKind(uint16(kind)) {
		return nil, false, fmt.Errorf("mapedit: no cell spell kind %d", kind)
	}
	rec := make([]byte, enchantmentHead)
	binary.LittleEndian.PutUint16(rec[12:], uint16(kind))
	if IsTrapKind(uint16(kind)) {
		rec = append(rec, make([]byte, 12)...)
		binary.LittleEndian.PutUint32(rec[22:], 2)
	}
	return rec, true, nil
}

// SpellTemplateFields describes the fields of a spell constructor or copy
// once the values sets names are written, as a new record's steps take them.
func (e *Editor) SpellTemplateFields(template int, sets ...FieldSet) []Field {
	rec, fresh, err := e.spellTemplate(template)
	if err != nil || !fresh && notCellSpell(rec) {
		return nil
	}
	if fresh {
		// Give the constructor a cell for the field table's spell check.
		rec[4] = 1
	}
	fields := e.rowOf(KindEnchantment).fields
	for _, set := range sets {
		if f, ok := fieldByKey(fields(e, rec), set.Key); ok && set.Value >= f.Min && set.Value <= f.Max && f.Element == 0 {
			rec = f.write(rec, set.Value)
		}
	}
	return fields(e, rec)
}

// AddSpellFrom adds a cell spell at x, y bound to link: a copy of record
// template, or a new record when template is a SpellConstructor. A new
// trap's source and target start at its cell; word 2 of each element is 0
// (DIV-4045), a copy keeps the template's.
func (e *Editor) AddSpellFrom(template int, x, y, link uint32) (int, error) {
	rec, fresh, err := e.spellTemplate(template)
	if err != nil {
		return -1, err
	}
	if !spellRecordKnown(rec) || !fresh && notCellSpell(rec) {
		return -1, fmt.Errorf("mapedit: select a known cell spell template")
	}
	view, err := e.Map()
	if err != nil {
		return -1, err
	}
	if err := checkSpellCell(x, y); err != nil {
		return -1, err
	}
	if x >= uint32(view.Width) || y >= uint32(view.Height) {
		return -1, fmt.Errorf("mapedit: spell cell is outside the nonzero byte-coordinate map")
	}
	if binary.LittleEndian.Uint16(rec[12:]) == 4 {
		for i, existing := range view.Enchantments {
			if existing.A == 4 && existing.X == x && existing.Y == y && uint32(existing.B)|uint32(existing.C)<<16 == link {
				return i, nil
			}
		}
	}
	binary.LittleEndian.PutUint32(rec[4:], x)
	binary.LittleEndian.PutUint32(rec[8:], y)
	if fresh && IsTrapKind(binary.LittleEndian.Uint16(rec[12:])) {
		for _, p := range []int{enchantmentHead, enchantmentHead + 6} {
			binary.LittleEndian.PutUint16(rec[p:], uint16(x))
			binary.LittleEndian.PutUint16(rec[p+2:], uint16(y))
		}
	}
	if IsTrapKind(binary.LittleEndian.Uint16(rec[12:])) {
		binary.LittleEndian.PutUint32(rec[14:], 0)
	} else {
		binary.LittleEndian.PutUint32(rec[14:], link)
	}
	mark := e.Mark()
	i, err := e.Place(KindEnchantment, rec)
	if err == nil && IsTrapKind(binary.LittleEndian.Uint16(rec[12:])) && link != 0 {
		err = e.SetField(KindEnchantment, i, "link", int64(link))
		e.Squash(mark)
	}
	return i, err
}

func (e *Editor) AddItemRecipe(lootIndex, element int, template ...int) (int, error) {
	if len(template) > 1 {
		return -1, fmt.Errorf("mapedit: item recipe has more than one template")
	}
	w, err := e.walkIndex(KindLoot, "enchant an item of", lootIndex)
	if err != nil {
		return -1, err
	}
	at, size := w.at(lootIndex)
	head := e.lootHead()
	if element < 1 || element > (size-head)/alm.LootElementSize {
		return -1, fmt.Errorf("mapedit: item number %d is outside 1..%d", element, (size-head)/alm.LootElementSize)
	}
	p := at + head + (element-1)*alm.LootElementSize + 6
	if old := e.u32(p); old != 0 && len(template) == 0 {
		return -1, fmt.Errorf("mapedit: item %d already links recipe %d; select Enchantment #%d and use E", element, old, old-1)
	}
	recipes, err := e.walkSection(KindEnchantment, "add an item recipe")
	if err != nil {
		return -1, err
	}
	record := make([]byte, enchantmentHead)
	if len(template) == 1 && template[0] >= 0 {
		record, err = e.Record(KindEnchantment, template[0])
		if err != nil {
			return -1, err
		}
		if binary.LittleEndian.Uint32(record[4:]) != 0 || binary.LittleEndian.Uint32(record[8:]) != 0 {
			return -1, fmt.Errorf("mapedit: item recipe template has cell coordinates")
		}
	}
	i, ed := e.appendRecordParts(recipes, record)
	var link [4]byte
	binary.LittleEndian.PutUint32(link[:], uint32(i+1))
	ed = append(ed, replace(p, e.data[p:p+4], link[:]))
	e.apply(ed)
	return i, nil
}
