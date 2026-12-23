package game

import (
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func (s *mapInspectionEdits) itemRecipeFields(prefix, parent, section string, stock, element int) []ui.InspectionField {
	view, err := s.model.Map()
	if err != nil {
		return nil
	}
	loot, err := view.Loot()
	if err != nil || stock < 0 || stock >= len(loot.Records) || element < 1 || element > len(loot.Records[stock].Elements) {
		return nil
	}
	link := loot.Records[stock].Elements[element-1].TileMarkerIndex
	if link == 0 || link > uint32(len(view.Enchantments)) {
		return nil
	}
	return s.linkedRecipeFields(prefix, parent, section, link)
}

func (s *mapInspectionEdits) linkedRecipeFields(prefix, parent, section string, link uint32) []ui.InspectionField {
	fields := s.Fields(ui.KindEnchantment, int(link-1))
	for i := range fields {
		fields[i].Key = prefix + "." + fields[i].Key
		fields[i].Parent, fields[i].Section = parent, section
		fields[i].Group = s.inspector.word("editor.equipment.magic")
	}
	return fields
}

// weaponSpellWords are the words after a spell's name in the choice of a
// weapon's recipe, for each use but the ordinary one.
var weaponSpellWords = map[sim.WeaponSpellUse]string{
	sim.WeaponSpellOnBlow:       "editor.cast.weapon.blow",
	sim.WeaponSpellOnKill:       "editor.cast.weapon.kill",
	sim.WeaponSpellForFoe:       "editor.cast.weapon.foe",
	sim.WeaponSpellCostsWielder: "editor.cast.weapon.wielder",
	sim.WeaponSpellIdle:         "editor.cast.weapon.idle",
}

// itemSpellChoices states in rows what each spell comes to on the items that
// link the recipe: a worn item other than a weapon casts none. Rows of a
// recipe no worn item links stay as they are.
func (s *mapInspectionEdits) itemSpellChoices(recipe int, rows []ui.InspectionChoice) []ui.InspectionChoice {
	table := s.inspector.table
	view, err := s.model.Map()
	if err != nil || recipe < 0 || table == nil {
		return rows
	}
	loot, err := view.Loot()
	if err != nil {
		return rows
	}
	weapon, worn := false, false
	for _, record := range loot.Records {
		for _, item := range record.Elements {
			if item.TileMarkerIndex != uint32(recipe)+1 {
				continue
			}
			slot, ok := mapload.EquipTarget(data.ItemCode(item.ItemCode()), table)
			weapon, worn = weapon || ok && slot == 1, worn || ok
		}
	}
	if !worn {
		return rows
	}
	words, alone := map[int64]string{}, map[int64]bool{}
	for _, rule := range mapload.SpellRules(table) {
		words[int64(rule.ID)] = weaponSpellWords[sim.WeaponSpellUseOf(rule)]
		alone[int64(rule.ID)] = sim.SpellStrikesAlone(rule)
	}
	rows = slices.Clone(rows)
	for i := len(rows) - 1; weapon && i >= 0; i-- {
		if spell := rows[i].Value; alone[spell] {
			// The same spell without its area, a row of its own.
			row := rows[i]
			row.Value = int64(shopstock.CastOnStruck(uint16(spell)))
			words[row.Value] = "editor.cast.weapon.struck"
			rows = slices.Insert(rows, i+1, row)
		}
	}
	for i := range rows {
		word := words[rows[i].Value]
		if !weapon {
			word = "editor.cast.weapon.none"
		}
		if rows[i].Value != 0 && word != "" {
			rows[i].Label += " (" + s.inspector.word(word) + ")"
		}
	}
	return rows
}

// stockRecipeFields are the fields of the recipe item element of a sack
// links, keyed recipe#.<field> under the item's number, in the sack's
// window beside the item's recipe row.
func (s *mapInspectionEdits) stockRecipeFields(stock, element int) []ui.InspectionField {
	fields := s.itemRecipeFields(fmt.Sprintf("recipe%d", element), fmt.Sprintf("item%d", element), "", stock, element)
	for i := range fields {
		fields[i].Group = ""
		fields[i].Label = fmt.Sprintf(s.inspector.word("editor.plain.item"), element) + " / " + fields[i].Label
	}
	return fields
}

func (s *mapInspectionEdits) setWornRecipeField(m *mapedit.Editor, index int, prefix, key string, value int64) (bool, error) {
	u := s.unitTemplate(mapedit.KindUnit, index, m)
	stock, err := u.stock()
	if err != nil {
		return false, err
	}
	loot, err := u.m.Loot()
	if err != nil || stock < 0 {
		return false, wordErr("editor.err.recipefirst")
	}
	slot, part := equipmentField(prefix)
	if slot == 0 || part != "recipe" {
		return false, fmt.Errorf("unknown item recipe field")
	}
	element := 0
	for i, item := range loot.Records[stock].Elements {
		if target, ok := mapload.EquipTarget(data.ItemCode(item.ItemCode()), s.inspector.table); ok && item.Field04 != 0 && target == slot {
			element = i + 1
		}
	}
	if element == 0 {
		return false, wordErr("editor.err.recipefirst")
	}
	return s.setItemRecipeField(m, stock, element, key, value)
}

// recipeRefs counts the items of every sack that link the recipe element
// of stock links, and names that link (from 1, 0 for none).
func recipeRefs(m *mapedit.Editor, stock, element int) (int, uint32, error) {
	view, err := m.Map()
	if err != nil {
		return 0, 0, err
	}
	loot, err := view.Loot()
	if err != nil {
		return 0, 0, err
	}
	if stock < 0 || stock >= len(loot.Records) || element < 1 || element > len(loot.Records[stock].Elements) {
		return 0, 0, wordErr("editor.err.recipefirst")
	}
	link := loot.Records[stock].Elements[element-1].TileMarkerIndex
	if link == 0 || link > uint32(len(view.Enchantments)) {
		return 0, link, nil
	}
	refs := 0
	for _, record := range loot.Records {
		for _, item := range record.Elements {
			if item.TileMarkerIndex == link {
				refs++
			}
		}
	}
	return refs, link, nil
}

// setItemRecipeField writes field key of the recipe element of stock links
// as one edit. A recipe more than one item links is copied for this item
// first, so the other items keep their effects.
func (s *mapInspectionEdits) setItemRecipeField(m *mapedit.Editor, stock, element int, key string, value int64) (bool, error) {
	refs, link, err := recipeRefs(m, stock, element)
	if err != nil {
		return false, err
	}
	if refs == 0 {
		return false, wordErr("editor.err.recipefirst")
	}
	mark := m.Mark()
	recipe := int(link - 1)
	if old, err := m.FieldValue(mapedit.KindEnchantment, recipe, key); err == nil && old == value {
		return false, nil
	}
	if refs > 1 {
		recipe, err = m.AddItemRecipe(stock, element, recipe)
		if err != nil {
			return false, err
		}
	}
	changed, err := s.setField(m, ui.KindEnchantment, mapedit.KindEnchantment, recipe, key, value, false)
	if err != nil {
		return false, err
	}
	m.Squash(mark)
	return changed || refs > 1, nil
}

func (b *bagCodec) unitRecipeField(key string) (string, string, bool) {
	prefix, field, ok := strings.Cut(key, ".")
	if !ok {
		return "", "", false
	}
	if strings.HasPrefix(prefix, "wearrecipe") {
		return prefix, field, true
	}
	if b != nil {
		for _, r := range b.recipeFields {
			if strings.HasPrefix(prefix, b.key(0, r)) {
				return prefix, field, true
			}
		}
	}
	return "", "", false
}
