package game

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

const bagRecipe = "recipe"

func (b *bagCodec) key(element int, part string) string {
	key := b.prefix + part
	if element > 0 {
		key += strconv.Itoa(element)
	}
	return key
}

// wornKeys are the worn marks the bag's lines show and set.
func (b *bagCodec) wornKeys() []string {
	if b.maxWorn == 0 {
		return nil
	}
	return b.wornFields
}

func (b *bagCodec) parseKey(key string) (int, string, bool) {
	if b == nil {
		return 0, "", false
	}
	if key == b.key(0, "add") {
		return 0, "add", true
	}
	for _, part := range slices.Concat(b.recipeFields, b.wornKeys()) {
		if text, ok := strings.CutPrefix(key, b.key(0, part)); ok {
			i, err := strconv.Atoi(text)
			if err == nil && i > 0 {
				return i, part, true
			}
		}
	}
	if text, ok := strings.CutPrefix(key, b.key(0, "")); ok {
		i, err := strconv.Atoi(text)
		if err == nil && i > 0 {
			return i, "", true
		}
	}
	return 0, "", false
}

// stockItemField parses a sack field that names one item: item# (part ""),
// use#, recipe# and field04_#.
func stockItemField(key string) (int, string, bool) {
	for _, part := range []string{"item", "use", "recipe", "field04_"} {
		if text, ok := strings.CutPrefix(key, part); ok {
			i, err := strconv.Atoi(text)
			if err == nil && i > 0 {
				return i, strings.TrimSuffix(strings.TrimPrefix(part, "item"), "_"), true
			}
		}
	}
	return 0, "", false
}

// orderItemFields orders one edit's item fields, which item parses, so that
// no write moves the item a later write names: items from the last, an
// item's recipe before its duplicate and its recipe's fields after both; a
// removed item drops its other fields. A unit's worn slots follow its
// carried items.
func orderItemFields(values []ui.InspectionFieldValue, item func(string) (int, string, bool)) []ui.InspectionFieldValue {
	removed := map[int]bool{}
	removedSlot := map[string]bool{}
	for _, value := range values {
		if element, part, ok := item(value.Key); ok && part == "" && value.Value == 0 {
			removed[element] = true
		}
		if slot, part := equipmentField(value.Key); slot > 0 && part == "" && value.Value <= 0 {
			for _, prefix := range []string{"wearrecipe", "wearmaterial", "weartier"} {
				removedSlot[fmt.Sprintf("%s%d", prefix, slot)] = true
			}
		}
	}
	filtered := values[:0]
	for _, value := range values {
		base, _, _ := strings.Cut(value.Key, ".")
		if element, part, ok := item(base); ok && part != "" && removed[element] || removedSlot[base] {
			continue
		}
		filtered = append(filtered, value)
	}
	values = filtered
	rank := func(v ui.InspectionFieldValue) int {
		base, _, _ := strings.Cut(v.Key, ".")
		if _, _, ok := item(base); ok {
			return 1
		}
		if slot, _ := equipmentField(base); slot > 0 {
			return 2
		}
		return 0
	}
	sort.SliceStable(values, func(i, j int) bool {
		ik, _, ic := strings.Cut(values[i].Key, ".")
		jk, _, jc := strings.Cut(values[j].Key, ".")
		a, b := rank(values[i]), rank(values[j])
		if a != b {
			return a < b
		}
		if a == 1 {
			x, xp, _ := item(ik)
			y, yp, _ := item(jk)
			if x != y {
				return x > y
			}
			priority := func(part string, v int64) int {
				if part == "recipe" {
					return 1
				}
				if part == "" && v == -1 {
					return 2
				}
				return 0
			}
			ap, bp := priority(xp, values[i].Value), priority(yp, values[j].Value)
			if ic {
				ap = 3
			}
			if jc {
				bp = 3
			}
			return ap < bp
		}
		if a == 2 {
			x, xp := equipmentField(ik)
			y, yp := equipmentField(jk)
			if x != y {
				return x < y
			}
			priority := map[string]int{"": 0, "material": 1, "tier": 2, "recipe": 3}
			ap, bp := priority[xp], priority[yp]
			if ic {
				ap = 4
			}
			if jc {
				bp = 4
			}
			return ap < bp
		}
		return false
	})
	return values
}

// An inline recipe edit requires the unit template that owns its fields.
func (s *mapInspectionEdits) bagStock(m *mapedit.Editor, index int, inlineRecipe bool) (int, error) {
	refusals := s.row().bag.stockRefusals
	if inlineRecipe {
		refusals = humanStockRefusals
	}
	if len(refusals) > 0 {
		template := s.unitTemplate(mapedit.KindUnit, index, m)
		if word := refusals[template.stockPlacement()]; word != "" {
			return -1, wordErr(word)
		}
	}
	return m.UnitStock(index)
}

type bagItemLine struct {
	record alm.LootElement
	recipe *alm.Enchantment
}

func (b *bagCodec) readLine(view *alm.Map, loot alm.Loot, stock, element int) (bagItemLine, bool) {
	if stock < 0 || stock >= len(loot.Records) || element < 1 || element > len(loot.Records[stock].Elements) {
		return bagItemLine{}, false
	}
	line := bagItemLine{record: loot.Records[stock].Elements[element-1]}
	if line.record.Field04 > b.maxWorn {
		return line, false
	}
	if link := line.record.TileMarkerIndex; link > 0 && link <= uint32(len(view.Enchantments)) {
		line.recipe = &view.Enchantments[link-1]
	}
	return line, true
}

func (s *mapInspectionEdits) inventoryFields(index int) []ui.InspectionField {
	stock, err := s.bagStock(s.model, index, false)
	if err != nil {
		return nil
	}
	x := s.inspector
	view, err := s.model.Map()
	if err != nil {
		return nil
	}
	loot, err := view.Loot()
	if err != nil {
		return nil
	}
	bag := s.row().bag
	out := []ui.InspectionField{{Key: bag.key(0, "add"), Section: "inventory", Label: x.word("editor.inventory.add"),
		Choices: append([]ui.InspectionChoice{x.wordChoice(0, "editor.inventory.choose")}, x.recordCatalog("item")...), Groups: x.itemGroups, Pictures: s.itemPictures}}
	if stock >= 0 {
		ordinal := 0
		for i := range loot.Records[stock].Elements {
			element := i + 1
			line, ok := bag.readLine(view, loot, stock, element)
			if !ok {
				continue
			}
			ordinal++
			choices := []ui.InspectionChoice{x.wordChoice(0, "editor.inventory.remove")}
			for _, c := range s.row().stockChoices {
				choices = append(choices, x.wordChoice(c.value, c.word))
			}
			choices = append(choices, x.recordCatalog("item")...)
			label := fmt.Sprintf(x.word("editor.inventory.item"), ordinal)
			key := bag.key(element, "")
			out = append(out, ui.InspectionField{Key: key, Section: "inventory", Label: label, Group: x.word("editor.inventory.added"),
				Value: int64(line.record.ItemCode()), Choices: choices, Groups: x.itemGroups, Pictures: s.itemPictures})
			for _, worn := range bag.wornKeys() {
				out = append(out, ui.InspectionField{Key: bag.key(element, worn), Section: "inventory", Label: label + " / " + x.word("editor.inventory.worn"), Group: x.word("editor.inventory.added"),
					Value: int64(min(line.record.Field04, 1)), Meaning: x.word("editor.inventory.worn.note"),
					Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.inventory.worn.no"), x.wordChoice(1, "editor.inventory.worn.yes")}})
			}
			for _, recipeField := range bag.recipeFields {
				recipe := bag.key(element, recipeField)
				out = append(out, ui.InspectionField{Key: recipe, Section: "inventory", Label: label + " / " + x.word("editor.equipment.magic"), Group: x.word("editor.inventory.added"),
					Parent: key, Value: int64(line.record.TileMarkerIndex), Choices: append([]ui.InspectionChoice{x.wordChoice(-1, "editor.equipment.newrecipe")}, s.RecordChoices(ui.KindStock, stock, recipeField)...)})
				if line.recipe != nil {
					out = append(out, s.linkedRecipeFields(recipe, key, "inventory", line.record.TileMarkerIndex)...)
				}
			}
		}
	}
	return out
}

func (s *mapInspectionEdits) setStockRecipe(m *mapedit.Editor, stock, element int, value int64) (bool, error) {
	view, err := m.Map()
	if err != nil {
		return false, err
	}
	loot, err := view.Loot()
	if err != nil {
		return false, err
	}
	if stock < 0 || stock >= len(loot.Records) || element < 1 || element > len(loot.Records[stock].Elements) {
		return false, wordErr("editor.err.recipefirst")
	}
	if value == int64(loot.Records[stock].Elements[element-1].TileMarkerIndex) {
		return false, nil
	}
	if value == 0 {
		return s.setField(m, ui.KindStock, mapedit.KindLoot, stock, fmt.Sprintf("recipe%d", element), value, false)
	}
	return s.copyStockRecipe(m, stock, element, value)
}

// copyStockRecipe links element of stock to a recipe of its own: a blank
// one for -1, a copy of recipe value (from 1) otherwise.
func (s *mapInspectionEdits) copyStockRecipe(m *mapedit.Editor, stock, element int, value int64) (bool, error) {
	view, err := m.Map()
	if err != nil {
		return false, err
	}
	if value < -1 || value == 0 || value > int64(len(view.Enchantments)) {
		return false, wordErr("editor.err.reciperecord")
	}
	template := -1
	if value > 0 {
		template = int(value - 1)
	}
	_, err = m.AddItemRecipe(stock, element, template)
	return err == nil, err
}

// duplicateStockItem appends a copy of element of stock as one edit; a
// copied recipe link becomes a recipe of the copy's own, copied from the
// original's. A unit's worn item is not copied: its slot holds one.
func (s *mapInspectionEdits) duplicateStockItem(m *mapedit.Editor, stock, element int) (bool, error) {
	view, err := m.Map()
	if err != nil {
		return false, err
	}
	loot, err := view.Loot()
	if err != nil {
		return false, err
	}
	if stock < 0 || stock >= len(loot.Records) || element < 1 || element > len(loot.Records[stock].Elements) {
		return false, wordErr("editor.err.dupselect")
	}
	item := loot.Records[stock].Elements[element-1]
	if loot.Records[stock].Owner != 0 && item.Field04 != 0 {
		return false, wordErr("editor.err.dupworn")
	}
	mark := m.Mark()
	if err := m.SetField(mapedit.KindLoot, stock, fmt.Sprintf("duplicate%d", element), 1); err != nil {
		return false, err
	}
	if link := item.TileMarkerIndex; link != 0 {
		if _, err := m.AddItemRecipe(stock, len(loot.Records[stock].Elements)+1, int(link-1)); err != nil {
			return false, err
		}
	}
	m.Squash(mark)
	return true, nil
}

// stockDuplicate is the item choice that duplicates the item.
const stockDuplicate = -1

// setStockItem writes the sack field key that names one item through the
// writers the unit's carried items use: Duplicate, a recipe of the item's
// own (blank, or a copy of recipe N chosen as -(N+1)) and a field of the
// item's recipe, copied first when another item links it. It reports
// false for a field the plain field writer writes.
func (s *mapInspectionEdits) setStockItem(m *mapedit.Editor, stock int, key string, value int64) (bool, bool, error) {
	base, field, sub := strings.Cut(key, ".")
	element, part, ok := stockItemField(base)
	switch {
	case !ok:
		return false, false, nil
	case sub && part == "recipe":
		changed, err := s.setItemRecipeField(m, stock, element, field, value)
		return true, changed, err
	case sub:
		return true, false, fmt.Errorf("unknown item recipe field")
	case part == "" && value == stockDuplicate:
		changed, err := s.duplicateStockItem(m, stock, element)
		return true, changed, err
	case part == "recipe" && value == -1:
		changed, err := s.copyStockRecipe(m, stock, element, -1)
		return true, changed, err
	case part == "recipe" && value < -1:
		template := -value - 1
		if refs, link, err := recipeRefs(m, stock, element); err != nil {
			return true, false, err
		} else if int64(link) == template && refs == 1 {
			return true, false, nil
		}
		changed, err := s.copyStockRecipe(m, stock, element, template)
		return true, changed, err
	}
	return false, false, nil
}

func (b *bagCodec) writeLine(s *mapInspectionEdits, m *mapedit.Editor, index, element int, part string, field *string, value int64) (bool, error) {
	stock, err := s.bagStock(m, index, field != nil)
	if err != nil {
		return false, err
	}
	if part == "add" && value == 0 {
		return false, nil
	}
	mark := m.Mark()
	if part == "add" && stock < 0 {
		stock, err = m.AddUnitStock(index)
		if err != nil {
			return false, err
		}
	}
	view, err := m.Map()
	if err != nil {
		return false, err
	}
	loot, err := view.Loot()
	if err != nil {
		return false, err
	}
	if part != "add" {
		line, ok := b.readLine(view, loot, stock, element)
		switch {
		case field != nil && (!ok || line.recipe == nil):
			return false, wordErr("editor.err.recipefirst")
		case !ok:
			return false, wordErr("editor.err.carriedselect")
		case field != nil:
			return s.setItemRecipeField(m, stock, element, *field, value)
		case part == bagRecipe:
			return s.setStockRecipe(m, stock, element, value)
		case slices.Contains(b.wornKeys(), part):
			if value != 0 && value != 1 {
				return false, wordErr("editor.err.carriedselect")
			}
			if value == int64(min(line.record.Field04, 1)) {
				return false, nil
			}
			err := m.SetField(mapedit.KindLoot, stock, fmt.Sprintf("%s%d", part, element), value)
			return err == nil, err
		case value == stockDuplicate && s.row().hasStockChoice(value):
			return s.duplicateStockItem(m, stock, element)
		case value > 0 && value == int64(line.record.ItemCode()):
			return false, nil
		}
	}
	if value < 0 || value > 65535 {
		return false, wordErr("editor.err.carriedcode")
	}
	if value > 0 {
		if err := s.inspector.checkItem(value); err != nil {
			return false, err
		}
	}
	if part == "add" {
		err = s.writeStockItem(m, stock, mapload.ItemInstanceFromCode(uint16(value), s.inspector.table), 0, false)
	} else {
		err = m.SetField(mapedit.KindLoot, stock, fmt.Sprintf("item%d", element), value)
	}
	if err != nil {
		return false, err
	}
	m.Squash(mark)
	return true, nil
}
