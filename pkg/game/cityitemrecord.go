package game

import (
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// cityItemWeight is the weight an item without an explicit one is written
// with: the base Item constructor's 1 for a plain Item (ITEM-CLASS-001) and
// its own current word for an equipment Item.
func cityItemWeight(item sim.ItemInstance) sim.ItemInstance {
	if item.Code == 0 || item.WeightPresent {
		return item
	}
	if item.SourceEquipment.Class == 0 {
		item.Weight = 1
	}
	item.WeightPresent = true
	return item
}

// cityItemRecord is the Item record step of the town save and the mission
// city save. mint allocates the Item's token, then each Effect's and the
// owned Spell's, as the save's own allocator gives them. A plain Item keeps
// its definition row; an equipment Item takes its row, and without a native
// record its shape, material and F48 from the installed constructor, zero
// when that constructor has no complete operands.
func cityItemRecord(value sim.ItemStack, table *mapload.Table, mint func() (sim.SavedObjectID, sim.SavedObjectToken, error)) (sim.SavedItemObject, []sim.SavedEffectObject, *sim.SavedSpellObject, error) {
	value = sim.StackItem(cityItemWeight(value.Instance()), value.Count)
	row, effects, spell, err := sim.ConstructSavedItem(value, mint)
	if err != nil {
		return row, nil, nil, err
	}
	if value.SourceEquipment.Class != 0 {
		row.Token.T0C = equipmentDefinitionRow(value.Code, value.SourceEquipment.DefinitionRow)
		if value.NativeRecord == nil {
			if c, err := nativeCityItemConstructionFor(mapload.CodeOf(value.ItemInstance), table); err == nil {
				row.F45, row.F46, row.F48 = c.Shape, c.Material, c.F48
			}
		}
	}
	return row, effects, spell, nil
}

// savedItemClassName is the SAV class of an Item record.
func savedItemClassName(class uint8) string {
	switch class {
	case sim.SourceWeapon:
		return "Weapon"
	case sim.SourceArmor:
		return "Armor"
	case sim.SourceShield:
		return "Shield"
	}
	return "Item"
}
