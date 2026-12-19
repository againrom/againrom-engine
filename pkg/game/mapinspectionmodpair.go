package game

import (
	"againrom/pkg/data"
	"againrom/pkg/mapload"
)

// modItemPair says the open mod's item tables allow code as a pair of a shipped
// armour, shield or weapon row, or of an [[item]] row: the row's material mask
// at the code's tier holds the code's material. The tables are the ones the
// game reads after the mods (the table the open mod's context carries), so a
// pair a [[material]] forbids has no bit and is not allowed. With no mod open
// it answers false, unless modTable says the table is the loaded mods' (the
// mod load's map check): the install's own name table decides alone.
func (x *MapInspector) modItemPair(code data.ItemCode) bool {
	t := x.table
	if (x.mod == nil && !x.modTable) || t == nil {
		return false
	}
	return pairAllowed(t, code)
}

// pairAllowed is the mask test of modItemPair over table t.
func pairAllowed(t *mapload.Table, code data.ItemCode) bool {
	var rows data.Collection
	switch code.Family() {
	case data.ItemWeapon:
		rows = t.Weapons
	case data.ItemShield:
		rows = t.Shields
	case data.ItemArmour:
		rows = t.Armors
	default:
		return false
	}
	masks := maskTable(rows)
	row, shape, material := code.D(), code.C(), code.A()
	if masks == nil || row >= rows.Len() || shape >= data.ShopShapes || material >= data.ShopMaterials {
		return false
	}
	if code.Family() == data.ItemArmour && data.ArmorShopClass(rows.EntryParams(row)) != code.B() {
		return false
	}
	return data.ItemMasks(masks, row)[shape]&(1<<uint(material)) != 0
}

// modPairCodes are the codes the open mod's tables allow that the table's name
// list holds none of: the pairs a [[material]] adds to a shipped row.
func (x *MapInspector) modPairCodes() []data.ItemCode {
	t := x.table
	if (x.mod == nil && !x.modTable) || t == nil {
		return nil
	}
	named := map[data.ItemCode]bool{}
	for _, c := range mapload.ShippedItemCodes(t) {
		named[c] = true
	}
	var out []data.ItemCode
	for _, set := range []struct {
		rows  data.Collection
		class data.ShopClass
	}{{t.Weapons, data.WeaponShopClass}, {t.Shields, data.ShieldShopClass}, {t.Armors, data.ArmorShopClass}} {
		if set.rows == nil {
			continue
		}
		for row := 0; row < set.rows.Len() && row < 32; row++ {
			class := set.class(set.rows.EntryParams(row))
			for shape := 0; shape < data.ShopShapes; shape++ {
				for material := 0; material < data.ShopMaterials; material++ {
					code := data.ComposeItemCode(material, class, shape, row)
					if !named[code] && pairAllowed(t, code) {
						out = append(out, code)
					}
				}
			}
		}
	}
	return out
}
